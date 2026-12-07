1. Never add sleeps to tests.
2. Brevity. One way of doing things; refactor as needed.
3. If something doesn't work, propagate the error. No fallbacks.
4. `API.md` is the contract with clients. A change an existing client would
   trip on needs a new `APIVersion`; read the rules there first. A test
   fails if a route is missing from it.
5. All SQL goes through sqlc: edit `schema/` and `query/`, then run
   `go tool github.com/sqlc-dev/sqlc/cmd/sqlc generate`. Migrations are
   numbered files applied once by name; never edit one that has shipped.
6. Never call the pool inside `store.tx`: there is one connection.
7. Shared pages are untrusted. They run in a sandboxed frame with no origin
   and reach the service only through the viewer; keep it that way.
8. The viewer (`web/`) is vanilla JS, no build step. Never use alert(),
   confirm() or prompt().
9. `web/logo.svg` and `web/cat.svg` are drawn by `scripts/logo.py`; edit that.
10. Test with `go test ./...`. To look at it: `go run ./cmd/spacecat serve
    -dir /tmp/sc -socket /tmp/sc.sock -base-url http://localhost:8013 -dev
    127.0.0.1:8013=$USER`, then `SPACECAT_SOCKET=/tmp/sc.sock go run
    ./cmd/spacecat publish FILE`.
