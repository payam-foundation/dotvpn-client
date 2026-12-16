// SPDX-License-Identifier: AGPL-3.0-only

// Package reportqueue persists sealed reports and uploads them to the hub when
// the control plane is reachable. Duplicate IDs (409) are treated as delivered.
package reportqueue

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	dirName = "report-queue"
	// maxBlob is raw sealed bytes. Base64 (~4/3) plus JSON must stay under the
	// hub 1 MiB body cap and 900 KiB blob field.
	maxBlob     = 650 << 10
	maxAttempts = 12
)

var idRE = regexp.MustCompile(`^[2-9A-HJ-NP-Z]{8}$`)

// Item is one queued sealed report.
type Item struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	BlobB64 string `json:"blob"`
	Created int64  `json:"created"` // unix seconds
	Tries   int    `json:"tries"`
}

// Queue stores sealed blobs under dataDir/report-queue.
type Queue struct {
	dir string
	mu  sync.Mutex
}

// Open prepares the queue directory under dataDir.
func Open(dataDir string) (*Queue, error) {
	if dataDir == "" {
		return nil, errors.New("reportqueue: empty dataDir")
	}
	dir := filepath.Join(dataDir, dirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Queue{dir: dir}, nil
}

// Enqueue writes a sealed blob. id must match hub ID_RE; kind must be non-empty.
func (q *Queue) Enqueue(id, kind string, blob []byte) error {
	if q == nil {
		return errors.New("reportqueue: nil queue")
	}
	id = strings.TrimSpace(id)
	kind = strings.TrimSpace(kind)
	if !idRE.MatchString(id) {
		return errors.New("reportqueue: bad id")
	}
	if kind == "" {
		return errors.New("reportqueue: kind required")
	}
	if len(blob) == 0 {
		return errors.New("reportqueue: empty blob")
	}
	if len(blob) > maxBlob {
		return fmt.Errorf("reportqueue: blob too large (%d)", len(blob))
	}
	it := Item{
		ID: id, Kind: kind,
		BlobB64: base64.StdEncoding.EncodeToString(blob),
		Created: time.Now().Unix(),
	}
	raw, err := json.Marshal(it)
	if err != nil {
		return err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	path := q.path(id)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (q *Queue) path(id string) string {
	return filepath.Join(q.dir, id+".json")
}

// Has reports whether id is still queued.
func (q *Queue) Has(id string) bool {
	if q == nil || !idRE.MatchString(id) {
		return false
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	_, err := os.Stat(q.path(id))
	return err == nil
}

// List returns queued items (oldest first).
func (q *Queue) List() ([]Item, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	ents, err := os.ReadDir(q.dir)
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(q.dir, e.Name()))
		if err != nil {
			continue
		}
		var it Item
		if json.Unmarshal(raw, &it) != nil || it.ID == "" {
			continue
		}
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Created == out[j].Created {
			return out[i].ID < out[j].ID
		}
		return out[i].Created < out[j].Created
	})
	return out, nil
}

// Pending returns how many items are waiting.
func (q *Queue) Pending() int {
	items, err := q.List()
	if err != nil {
		return 0
	}
	return len(items)
}

// UploadPOST posts one item to baseURL/v1/reports.
type UploadPOST struct {
	BaseURL    string
	AccountKey string
	DeviceID   string
	Client     *http.Client
}

type uploadBody struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Blob string `json:"blob"`
}

// Flush uploads every queued item. 2xx and 409 delete the local file.
// Permanent 4xx (except 409) keep the file but do not burn maxAttempts.
func (q *Queue) Flush(ctx context.Context, u UploadPOST) (sent int, err error) {
	if u.BaseURL == "" || u.AccountKey == "" {
		return 0, errors.New("reportqueue: control credentials required")
	}
	hc := u.Client
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	items, err := q.List()
	if err != nil {
		return 0, err
	}
	var last error
	for _, it := range items {
		if ctx.Err() != nil {
			return sent, ctx.Err()
		}
		if err := q.flushOne(ctx, hc, u, it); err != nil {
			last = err
			continue
		}
		sent++
	}
	return sent, last
}

func (q *Queue) flushOne(ctx context.Context, hc *http.Client, u UploadPOST, it Item) error {
	body, err := json.Marshal(uploadBody{ID: it.ID, Kind: it.Kind, Blob: it.BlobB64})
	if err != nil {
		return err
	}
	url := strings.TrimRight(u.BaseURL, "/") + "/v1/reports"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+u.AccountKey)
	if u.DeviceID != "" {
		req.Header.Set("X-Device-Id", u.DeviceID)
	}
	resp, err := hc.Do(req)
	if err != nil {
		_ = q.bumpTries(it, true)
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return q.remove(it.ID)
	case resp.StatusCode == http.StatusConflict: // already have this id
		return q.remove(it.ID)
	case resp.StatusCode >= 400 && resp.StatusCode < 500:
		// Permanent client error: keep the file for manual email; do not delete.
		return fmt.Errorf("reportqueue: upload %s: http %d", it.ID, resp.StatusCode)
	default:
		_ = q.bumpTries(it, true)
		return fmt.Errorf("reportqueue: upload %s: http %d", it.ID, resp.StatusCode)
	}
}

func (q *Queue) remove(id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	return os.Remove(q.path(id))
}

func (q *Queue) bumpTries(it Item, dropAtMax bool) error {
	it.Tries++
	if dropAtMax && it.Tries >= maxAttempts {
		return q.remove(it.ID)
	}
	raw, err := json.Marshal(it)
	if err != nil {
		return err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	return os.WriteFile(q.path(it.ID), raw, 0o600)
}
