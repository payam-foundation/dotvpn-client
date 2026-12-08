# dotvpn-client

Client library and CLI. Module `github.com/payam-foundation/dotvpn-client`, binary `dotvpn`. Depends on `dotvpn-wire` only.

Contents: engine, fallback ladder, SOCKS5/HTTP proxy, TUN, fakedns, router, leak guards (Linux, macOS, Windows), helper daemon (`internal/daemon`, `internal/helper`), IPC (`internal/ipc`), service install (`internal/service`), desktop GUI (`desktop/`, own module).

## Commands

```sh
go build ./... && go vet ./...
go test -race -count=1 ./...
cd desktop/frontend && pnpm install && pnpm build && pnpm test && pnpm e2e
cd desktop && CGO_ENABLED=1 GOWORK=off go build ./... && GOWORK=off go test ./...
```

`desktop/` is a nested module because it needs CGO. It imports only `internal/ipc` types and never engine code, so the `dotvpn` binary stays CGO-free.

`go.mod` pins an exact `dotvpn-wire` tag and has no `replace`. For side-by-side work use an untracked `go.work` in the parent directory (see CONTRIBUTING.md). CI tests the pinned wire tag and wire `main`.

## Invariants

- Kill switch defaults to deny, blackholes IPv6, drops non-DNS UDP (STUN/WebRTC leaks). Changes to `internal/leak` and `internal/tun` need per-OS reasoning in the PR.
- Client sockets are pinned to the physical interface (`SO_MARK`/bind) so the tunnel cannot capture itself.
- Local proxies bind loopback only (`loopback.Check`).
- TLS pins use `VerifyConnection`. No new `InsecureSkipVerify` unless pinned or loopback-only.
- `dotvpn -unblock` must always be able to remove the firewall rules after a crash. The helper also runs it on start when no session is active.
- The GUI is unprivileged and never receives tokens or account keys. IPC is restricted to the installing user.
- UI follows `../design`: lime `#C6F432` only for the connected state, never on buttons or toggles.

## Shared rules

- Static builds: `CGO_ENABLED=0`, `-trimpath`. Docker base images pinned by digest, distroless, non-root.
- Secrets never go in the repo, unit files, env files or CI. Keys are written 0600/0640.
- Go style: stdlib first, no new dependency for what a few lines do, no placeholder code. Mark deliberate shortcuts with a `ponytail:` comment naming the ceiling and the upgrade path.
- Each repo is its own git repo and Go module. Sibling repos live next to this one; do not import across core, relay and client. Anything two of them must agree on goes in `dotvpn-wire`.

## Docs

Design notes (GUI, helper, netstack): README.

## CI

- pull_request: test (pinned, main), security, cross, `pr-title`, `dco`. tag `v*` or `workflow_dispatch`: desktop packaging and release. schedule: weekly.
- Required checks (exact names; renaming one needs a ruleset edit): `test (main)`, `test (pinned)`, `security`, `cross (linux/amd64)`, `cross (linux/arm64)`, `cross (darwin/amd64)`, `cross (darwin/arm64)`, `cross (windows/amd64)`, `cross (windows/arm64)`, `pr-title`, `dco`.
- `main` is not re-tested on push; strict up-to-date merges make the PR run authoritative.
- Lab: see CONTRIBUTING.md before dispatching.

## Flow

Pull requests only, never push to `main`. PR title is a Conventional Commit, commits are signed off (`git commit -s`), merges are squash-only. Releases come from release-please. See `CONTRIBUTING.md`.

## Release notes

PRs include a `## Release notes` section (or `none`). Before merging a release-please PR, curate `CHANGELOG.md` into Added/Changed/Fixed and Upgrade notes. Never hand-tag. See CONTRIBUTING for cross-repo release order.
