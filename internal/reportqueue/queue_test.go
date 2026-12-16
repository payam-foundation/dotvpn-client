// SPDX-License-Identifier: AGPL-3.0-only

package reportqueue

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestEnqueueFlushOK(t *testing.T) {
	dir := t.TempDir()
	q, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	blob := []byte("sealed-bytes")
	if err := q.Enqueue("ABCD2345", "report", blob); err != nil {
		t.Fatal(err)
	}
	if q.Pending() != 1 {
		t.Fatalf("pending %d", q.Pending())
	}
	var got atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/reports" || r.Method != http.MethodPost {
			t.Errorf("bad request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
			return
		}
		if r.Header.Get("Authorization") != "Bearer ak_x" {
			t.Errorf("auth %q", r.Header.Get("Authorization"))
		}
		raw, _ := io.ReadAll(r.Body)
		var body uploadBody
		if json.Unmarshal(raw, &body) != nil || body.ID != "ABCD2345" || body.Kind != "report" || body.Blob == "" {
			t.Errorf("body %s", raw)
			w.WriteHeader(400)
			return
		}
		got.Add(1)
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	sent, err := q.Flush(context.Background(), UploadPOST{
		BaseURL: srv.URL, AccountKey: "ak_x", Client: srv.Client(),
	})
	if err != nil || sent != 1 || got.Load() != 1 {
		t.Fatalf("sent=%d got=%d err=%v", sent, got.Load(), err)
	}
	if q.Pending() != 0 {
		t.Fatalf("still pending")
	}
}

func TestFlushConflictDeletes(t *testing.T) {
	dir := t.TempDir()
	q, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = q.Enqueue("CFNCT234", "netcheck", []byte("x"))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
	}))
	defer srv.Close()
	sent, err := q.Flush(context.Background(), UploadPOST{
		BaseURL: srv.URL, AccountKey: "ak", Client: srv.Client(),
	})
	if err != nil || sent != 1 || q.Pending() != 0 {
		t.Fatalf("sent=%d pending=%d err=%v", sent, q.Pending(), err)
	}
}

func TestFlushKeepsOn5xx(t *testing.T) {
	dir := t.TempDir()
	q, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = q.Enqueue("FA5XX234", "report", []byte("x"))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	sent, err := q.Flush(context.Background(), UploadPOST{
		BaseURL: srv.URL, AccountKey: "ak", Client: srv.Client(),
	})
	if sent != 0 || err == nil || q.Pending() != 1 {
		t.Fatalf("sent=%d pending=%d err=%v", sent, q.Pending(), err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, dirName, "FA5XX234.json"))
	var it Item
	_ = json.Unmarshal(raw, &it)
	if it.Tries < 1 {
		t.Fatalf("tries not bumped: %+v", it)
	}
}

func TestFlushKeepsOn400(t *testing.T) {
	dir := t.TempDir()
	q, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = q.Enqueue("FA4XX234", "report", []byte("x"))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()
	sent, err := q.Flush(context.Background(), UploadPOST{
		BaseURL: srv.URL, AccountKey: "ak", Client: srv.Client(),
	})
	if sent != 0 || err == nil || q.Pending() != 1 {
		t.Fatalf("sent=%d pending=%d err=%v", sent, q.Pending(), err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, dirName, "FA4XX234.json"))
	var it Item
	_ = json.Unmarshal(raw, &it)
	if it.Tries != 0 {
		t.Fatalf("400 should not burn tries: %+v", it)
	}
}

func TestEnqueueRejectsBadID(t *testing.T) {
	q, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := q.Enqueue("../x", "report", []byte("x")); err == nil {
		t.Fatal("expected bad id")
	}
}

func TestEnqueueRejectsHuge(t *testing.T) {
	q, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	big := make([]byte, maxBlob+1)
	if err := q.Enqueue("HUGE2345", "report", big); err == nil {
		t.Fatal("expected error")
	}
}
