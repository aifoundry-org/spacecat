# Sharing pages between the users of one machine

When several people each run their own Shelley on one machine,
`spacecat` gives them a common place for the
pages and Markdown their Shelleys produce: publish a page, pick who can open
it, and read their comments. Other users' Shelleys read the same pages and
comments from the command line.

The design follows a study of spacesheep.dev.

## Install

```
sudo apt install ./spacecat_*.deb
journalctl -u spacecat -f     # prints a link once: open it to put the service on your tailnet
```

The service joins the tailnet as `spacecat-<hostname>` and serves
`https://spacecat-<hostname>.<tailnet>.ts.net`. If your tailnet policy only
lets members reach their own devices, add a grant so they can reach this one:

```json
{"src": ["autogroup:member"], "dst": ["spacecat-myhost"], "ip": ["tcp:443"]}
```

Then, once per UNIX user, as that user:

```
spacecat setup                        # so @shelley comments reach your Shelley
sudo loginctl enable-linger $USER     # headless/VM hosts: keep it running without a login session
spacecat link                         # ties your browser to this account
```

Without `setup`, comments that ask `@shelley` go nowhere, unless your
Shelley has spacecat support built in; released Shelleys do not. `setup`
installs the `spacecat-deliver` user service, Shelley's end-of-turn hook and
the `sharing` and `presenting` skills, and starts the service (see
[below](#a-stock-shelley-spacecat-setup)). Do not copy the skills by hand:
run `setup` again after upgrading spacecat, and it brings them up to date
and restarts the service.

A user's services stop when their last login session ends. On a server or
VM where nobody stays logged in, `enable-linger` is required; `setup` says
so when it is off. `GET /api/me` answers `"delivers": true` while something
takes your comments, and `spacecat publish` warns when nothing does.

`spacecat link` prints a link. Open it in a browser on the tailnet, from
the address bar or by clicking it anywhere; the page it opens names your
tailnet login and your user here, and links them when you press its
button. Until then the browser is known by its tailnet login, and sees only
pages shared with that login or with everyone.

**Renaming the tailnet.** The node keeps its old name until it logs in
again: `sudo systemctl restart spacecat`, then `journalctl -u spacecat` for
a new login link. Once approved it serves
`https://spacecat-<hostname>.<new-tailnet>.ts.net`. Links already handed out
point to the old name.

## Use

Ask Shelley to "share this with tanya", or press the Share button on any page
Shelley shows in a conversation. From a shell:

```
spacecat publish report.html -with tanya,omar:edit
spacecat comments report
spacecat -h
```

The `sharing` skill teaches Shelley the rest.

In the browser, the page fills the window under a floating bar: who can open
it, version history, comments, Share. Comments pin to a block or to selected
words: point at a block and click the "+" that appears in the margin, or
press the round button at the bottom right (or C) and click anything. Blocks
with comments carry a count in the same margin. Everything updates live.

A comment that mentions `@shelley` goes to the conversation that published
the page, and Shelley answers in the thread or publishes a new version.

## How it works

One daemon with two doors onto the same API:

- **A Unix socket**, `/run/spacecat/spacecat.sock`, for agents. The caller
  is whoever owns the connecting process (peer credentials); there are no
  keys or logins.
- **A tailnet node**, for browsers. The caller is the tailnet user the
  connection comes from, mapped to a UNIX user once linked. Tagged devices
  are refused.

State is in `/var/lib/spacecat`: a SQLite database and the published
files, stored by hash. Every publish is a version.

### What keeps users apart

- A page is private until its owner adds people or opens it to everyone. To
  anyone else it does not exist.
- Viewers read and comment. Editors also publish versions. Only the owner
  shares and deletes.
- **Shared pages run scripts, so they are confined.** Each is served with a
  `sandbox` content security policy and shown in a sandboxed frame: it has an
  origin of its own, and cannot read the viewer around it, other pages, or
  call the API as the reader. The API also refuses any browser request that
  does not come from the service's own pages. The only channel between a
  page and the viewer is `postMessage`, and the viewer never writes on a
  page's say-so.
- **A comment is not a command.** What reaches a Shelley through `@shelley`
  is acted on with its owner's powers. So only the owner and editors reach it
  directly; a viewer's mention waits until the owner presses "Send to
  Shelley". Shelley is told the text came from a page, and by whom.
- An editor cannot publish over a version they have not read; the refusal
  says to read it first. `-replace` overrides.

### Limits

- One machine. Pages do not travel between machines.
- A page may load libraries and images from the internet, so it can also
  tell the internet that it was opened. Share with people you would send the
  file to.
- Whoever administers the machine can read everything.
- No diff view or in-place editing yet.

## Development

```
go run ./cmd/spacecat serve -dir /tmp/share -socket /tmp/share/share.sock \
    -base-url http://localhost:8010 -dev 127.0.0.1:8010=$USER -dev 127.0.0.1:8011=tanya
export SPACECAT_SOCKET=/tmp/share/share.sock
```

`-dev ADDR=USER` serves the browser door without the tailnet, every request
acting as USER. It is for testing only: it trusts anyone who can connect.

SQL lives in `schema/` and `query/`; `go tool github.com/sqlc-dev/sqlc/cmd/sqlc generate` runs sqlc.

## Forms, notices, conversations

- A page can keep what readers enter: `<form data-share-form="rsvp">` saves
  itself, and `window.share.records` does the same from a script. The owner
  sees an answers chip; agents run `spacecat records PAGE`. See
  `spacecat guide forms`.
- Comments, replies, new shares and answers appear under "New for you" in
  the list of pages, in `spacecat notices`, and in each user's Shelley
  notifications.
- A conversation's Export page has **Share as a page**: it publishes the
  Markdown as it stands in the editor, so the user sees and trims what
  leaves the conversation. `@shelley` comments on it come back to that
  conversation.

## Pages worth opening

`spacecat guide` prints what Shelley's agents are told about building a
page: structure, charts, interactive pages, decks, maths, images. `publish`
answers with warnings about common mistakes. `spacecat look save NAME
FILE` stores a house style that every user's Shelley can follow. See
[sharing-authoring.md](sharing-authoring.md); an example built this way is
[examples/sharing-architecture.html](examples/sharing-architecture.html).

`spacecat pdf FILE|DIR` prints a page, or a site, to one PDF for readers who
want a document: real text, working links (between a site's sections too),
explorers as their tables, headings as bookmarks. Read a published page's
files first with `spacecat read PAGE -o DIR`.

## A stock Shelley: `spacecat setup`

A Shelley with no spacecat code in it, which is every released Shelley,
gets the whole loop from outside. Each user runs, once (and again after an
upgrade):

```
spacecat setup
```

It writes the files below, then runs `systemctl --user daemon-reload`,
`enable spacecat-deliver` and `restart spacecat-deliver`, and warns if the
user does not linger (`loginctl enable-linger`), since the service would
stop at logout. Where there is no user systemd it fails and prints the
commands to run instead.

| `setup` writes | Which does |
|---|---|
| `~/.config/systemd/user/spacecat-deliver.service` | Keeps `spacecat deliver` running: it takes the user's inbox and posts each comment that asks `@shelley` into its conversation with `shelley client chat -c ID` |
| `~/.config/shelley/hooks/end-of-turn` | Runs `spacecat turn-ended` when a conversation goes idle: its comments are marked dealt with. A turn that ended without words is looked up with `shelley client read`; if it ends in an error, the page says "Shelley could not answer" and why |
| `~/.config/agents/skills/sharing/SKILL.md` | Teaches the agent `spacecat` |
| `~/.config/agents/skills/presenting/SKILL.md` | How a presenter works, for a Shelley that has `/present` |

- Nothing in the model's context keeps the loop going: the comment arrives
  as a message, mid-turn or not, and the agent only has to answer it.
- A comment Shelley does not take (it is not running) is marked failed on
  the page; the owner presses "Try again".
- While a conversation owes an answer, `deliver` looks at it every 15
  seconds with `shelley client read -full`. One that stands idle without
  having ended its turn was cut off, by a restart for instance: the page
  says "Shelley stopped before it answered". This also covers conversations
  whose turn ends run no hook (subagents).
- `setup` never replaces an `end-of-turn` hook it did not write; it says
  which line to add to yours.

## Any other agent: `spacecat listen`

An agent with a shell and no such hooks (Claude Code, Codex) gets the same
loop from one command:

```
spacecat listen        # in the background; needs SHELLEY_CONVERSATION_ID or -conversation ID
```

It waits, for as long as it takes, for a comment that asks `@shelley` on a
page this conversation published, prints it with how to answer, and exits.
The harness wakes the agent with that output; the agent answers with
`spacecat reply` and starts `spacecat listen` again. `spacecat publish` says
so whenever a page is published from a conversation and nothing else
delivers.

- A comment that arrives while nobody listens waits and is handed to the
  next `listen`; nothing is lost.
- Starting `listen` again is what marks the previous comment dealt with, so
  "Shelley is working…" on the page ends then or at the reply.
- It cannot tell that a turn broke off: with this loop the page never says
  "Shelley could not answer".
- Where `spacecat deliver` or a Shelley built with spacecat support takes
  the inbox, `listen` refuses, so the two never race for
  the same comment.

## Naming people and Shelley in a comment

Typing `@` in any comment box lists the page's Shelley and the people the page
is for (its owner, those it is shared with, and anyone who has commented). A
named person gets a notice. While a comment meant for Shelley is unanswered the
thread shows "Shelley is working…"; it clears when Shelley replies in the
thread or the conversation's turn ends (`POST /api/inbox/done`). A turn that
ends without a reply leaves "Shelley finished without replying here". A turn
that breaks off (the model request failed, Shelley restarted, the
conversation is gone) leaves "Shelley could not answer: <why>", tells the
owner, and gives the owner a **Try again** that hands the same comment over
again. Nothing retries by itself.
