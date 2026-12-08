## Test first

This project is built test-first. For every change of behaviour, in this order:

1. **Write the test.** It states the behaviour in the terms of whoever sees
   it: an agent running `spacecat …`, a client calling the API, a person in
   the viewer.
2. **Run it and watch it fail for the reason you expect.** A test you never
   saw fail proves nothing. A compile error counts only when the missing
   thing is the point.
3. **Write the least code that passes it.** Then refactor with the tests green.
4. **Commit test and code together.** Say in the message what the test
   pins down.

A bug is fixed the same way: first a test that shows it, then the fix.
Refactoring that changes no behaviour needs no new test, only green ones.
If a change cannot be tested, say why in the commit message; "it is UI" is
not a reason (see `web_test.go`).

Where each kind of test lives:

| What changes | Test it in | Through |
| --- | --- | --- |
| API, access rules, storage | `spacecat_test.go` | `w.call(user, …)` as that user's agent, `w.do(Viewer{…}, …)` as a person |
| The `spacecat` command, the client | `cli_test.go` | `s.ok(args…)` / `s.fails(args…)` against a service on a real Unix socket |
| What other programs import (`client/`) | `client/client_test.go` | a real service from `spacecattest.Start` |
| The daemon: flags, doors, identity | `cmd/spacecat/main_test.go` | `start(ctx, config{…})` |
| The viewer and the scripts put into pages (`web/`) | `web_test.go` | a real browser: `b.click`, `b.typeIn`, `b.inFrame(x, y)`, `b.sees(text)` |

Rules for the tests themselves:

- Test through the doors above, never by calling unexported helpers, so
  the tests survive refactoring.
- No sleeps. Wait for the thing itself: `b.sees`, `b.until`, the long-poll
  routes, a channel.
- Browser tests act with real pointer and key events and wait with
  `b.until`, never `chromedp.Poll`: Poll counts as a user gesture, which
  hides the rule that a page may save only after its reader acted.
- Browser tests need Chrome on PATH or in `$SPACECAT_BROWSER`. Without one
  they skip locally and fail in CI.
- `scripts/cover` runs everything and fails under the coverage floor written
  in it. CI runs it. Raise the floor when you raise coverage; never lower it.

## The rest

1. Never add sleeps to tests.
2. Brevity. One way of doing things; refactor as needed.
3. If something doesn't work, propagate the error. No fallbacks.
4. `API.md` is the contract with clients. A change an existing client would
   trip on needs a new `APIVersion`; read the rules there first. A test
   fails if a route is missing from it.
5. All SQL goes through sqlc: edit `schema/` and `query/`, then run
   `go tool github.com/sqlc-dev/sqlc/cmd/sqlc generate`.
5a. **No database upgrades between releases.** Until a release is tagged,
   nobody has data to keep, so a schema change is an edit to the one schema
   file in place: no `ALTER TABLE`, no new numbered file, no code that reads
   an older layout. Before the first release that file is
   `schema/001-init.sql` (`000-migrations.sql` only holds the table that
   records what was applied), and a test fails if a second one appears.
   A database made by an earlier unreleased build is thrown away, not
   upgraded. When a release is tagged its schema files freeze; the changes
   until the next release then all go into one new numbered file, edited in
   place in the same way, and the test is moved on to name it. The
   automatic `v0.N.…` tags CI puts on every push to main are builds, not
   releases: a release is one a person declares.
6. Never call the pool inside `store.tx`: there is one connection.
7. `client/` is all another program imports to talk to the service; it
   depends on the standard library only (a test checks) and holds every
   type that crosses the socket with a fixed shape. `spacecattest/` gives
   such programs a real service for their tests. Nothing else here is for
   import.
7a. Shared pages are untrusted. They run in a sandboxed frame with no origin
   and reach the service only through the viewer; keep it that way.
8. The viewer (`web/`) is vanilla JS, no build step. Never use alert(),
   confirm() or prompt().
9. `web/logo.png` and `web/cat.png` are made from `art/cat.png` by `scripts/logo.py` (needs pillow); change the art or the script, not the outputs.
10. Test with `scripts/cover` (or `go test ./...` while iterating). To look
    at it: `go run ./cmd/spacecat serve
    -dir /tmp/sc -socket /tmp/sc.sock -base-url http://localhost:8013 -dev
    127.0.0.1:8013=$USER`, then `SPACECAT_SOCKET=/tmp/sc.sock go run
    ./cmd/spacecat publish FILE`.
