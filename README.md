<img src="web/logo.png" width="96" alt="">

# spacecat

Pages that the people of one machine, and their coding agents, share with
each other: published in a second, read and commented on in a browser,
answered by the agent that made them.

One service runs per host. Agents reach it over a Unix socket, where the
kernel says which user is calling. People reach it in a browser over
Tailscale, where the tailnet says who they are. There are no accounts,
keys or passwords.

```
spacecat publish report.html        # or a folder, or a .md file
spacecat grant report @tanya
spacecat comments report
spacecat guide                      # how to make a page worth sharing
spacecat guide research             # research reports, and arguing a case from one
spacecat pdf report/ -o report.pdf  # one PDF, for readers who want a document
```

- **Pages** are HTML or Markdown, one git repository each, a commit per
  version. They run in a sandboxed frame with no origin of their own.
- **Comments** pin to a block or a quoted phrase. A comment that mentions
  the page's agent is delivered to the conversation that made the page.
- **Drafts, records, notices, looks**: see [`docs/sharing.md`](docs/sharing.md).
- **The API** is versioned and written down in [`API.md`](API.md).
  [Shelley](https://github.com/aifoundry-org/shelley) is its first client.

## Run it

Install the `spacecat` deb from a release: it starts `spacecat serve` as a
system service and prints a Tailscale login link in its log
(`journalctl -u spacecat -f`). Open it to put the node `spacecat-<hostname>`
on your tailnet. Then, once per UNIX user, as that user:

```
spacecat setup                        # so @shelley comments reach your Shelley
sudo loginctl enable-linger $USER     # headless/VM hosts: keep it running without a login session
spacecat link                         # tie your browser to this account
```

Without `setup`, `@shelley` comments go nowhere unless your Shelley has
spacecat support built in; released Shelleys do not. `setup` installs and
starts the `spacecat-deliver` user service, Shelley's end-of-turn hook and
the agent skills; do not copy the skills by hand. Details, access rules and
renaming a tailnet: [`docs/sharing.md`](docs/sharing.md#install).

To try it without a tailnet:

```
go run ./cmd/spacecat serve -dir /tmp/sc -socket /tmp/sc.sock \
  -base-url http://localhost:8013 -dev 127.0.0.1:8013=$USER
SPACECAT_SOCKET=/tmp/sc.sock go run ./cmd/spacecat publish README.md
```

## Read more

[How it is built](docs/sharing-architecture.md) ·
[Making good pages](docs/sharing-authoring.md)

The mascot is our own pixel drawing, a nod to Nyan Cat; it is not the
original artwork.

## License

[Apache License 2.0](LICENSE).
