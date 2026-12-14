# Sharing: architecture

How the share service is put together, and what part each Shelley plays.
For installing and using it, see [sharing.md](sharing.md).

## The problem

A machine has several UNIX users. Each runs their own Shelley, as
themselves, reachable only by them. Shelleys
produce pages and Markdown. People want to hand those to each other, comment
on them, and let their own Shelley read what a colleague's Shelley made.

No Shelley can serve another user: each is private to its owner by design.
So sharing needs a neutral place that all of them can reach and none of them
owns.

## The pieces

```
  ann's browser                                   bob's browser
       │  HTTPS over the tailnet                        │
       ▼                                                ▼
 ┌───────────────────────────────────────────────────────────────┐
 │ spacecat   (one per machine, its own unprivileged user)  │
 │                                                               │
 │  browser door: tsnet node spacecat-<host>, port 443           │
 │     caller = tailnet login of the connection (WhoIs)          │
 │  agent door: /run/spacecat/spacecat.sock                    │
 │     caller = UNIX user owning the connecting process          │
 │                                                               │
 │  one HTTP API behind both doors                               │
 │  SQLite database + published files stored by SHA-256          │
 └───────────────────────────────────────────────────────────────┘
       ▲                                                ▲
       │  Unix socket                                   │  Unix socket
 ┌─────┴──────────────┐                        ┌────────┴───────────┐
 │ ann's Shelley      │                        │ bob's Shelley      │
 │  - Share button    │                        │  - `spacecat` │
 │  - `spacecat` │                        │    run by the model│
 │  - inbox poller    │                        │  - inbox poller    │
 └────────────────────┘                        └────────────────────┘
```

| Piece | Code | Runs as |
|---|---|---|
| The service: store, API, viewer | this repository, `cmd/spacecat` | a system service, one per machine |
| Command-line client | `cli.go`, reached as `spacecat` | whoever runs it |
| Inbox poller, stock Shelley | `deliver.go`: `spacecat deliver`, installed by `spacecat setup` | a systemd user service, per user |
| End-of-turn report, stock Shelley | `spacecat turn-ended`, Shelley's `end-of-turn` hook, installed by `spacecat setup` | each user's Shelley |
| What the model knows | `skill/sharing/SKILL.md`, installed by `spacecat setup` into `~/.config/agents/skills` | each user's Shelley |
| Share button, and a built-in inbox poller | in a Shelley built with spacecat support only | each user's Shelley server |

**A stock Shelley knows nothing of spacecat.** Released Shelleys
(aifoundry-org/shelley) have no spacecat code: no Share button, no inbox
poller, no built-in skill. For them each user runs `spacecat setup` once; it
installs the deliver service, the end-of-turn hook and the skills, and
starts the service. Without it, comments that ask `@shelley` go nowhere.
A Shelley built with spacecat support takes the inbox itself and needs none
of that; `GET /api/me` says `"delivers": true` for either. The sections
below on the Share button and the inbox poller describe such a Shelley;
`spacecat deliver` does the poller's job the same way, through
`shelley client chat`.

The service does not know what a Shelley is. It sees users publishing files
and leaving comments. Everything Shelley-specific sits on the client side,
with one exception: the service remembers which conversation published a
page, as an opaque string, and hands it back with comments meant for that
conversation.

## Identity

There are no accounts, passwords or API keys. Identity comes from the
transport.

**Agent door.** When a process connects to the socket, the kernel reports
the connecting process's user (peer credentials). The service looks up the
username and uses it. Nothing the caller sends is trusted for identity. A
request through this door is marked as coming from an *agent*, which is why
comments posted from the command line carry an AGENT badge.

**Browser door.** The service is a node on the tailnet. For each connection
it asks Tailscale who is behind the peer address and gets a login such as
`ann@example.com`. Devices that are tagged rather than signed in as a person
are refused.

**Joining the two.** A tailnet login and a UNIX username are different
names for the same person, and the service cannot guess the mapping. The
user proves it once: `spacecat link` asks the service, over the socket
and therefore as the UNIX user, for a one-time code valid for ten minutes.
Opening the printed address in a browser, and therefore as the tailnet
login, shows a page naming both; its button binds the two. The address may
be clicked anywhere, in a chat for instance: opening it changes nothing, and
the button posts from the service's own origin. Until then the browser is known by its login, and
sees only pages shared with that login or with everyone.

A *principal* is either name. Grants can be made to a username or to a
tailnet login, so a page can be shared with someone who has no account on
the machine.

## Data

All state is under one directory (`/var/lib/spacecat`).

- `pages/<owner>/<slug>.git`, one bare git repository per page, holding its
  files and their history. Each commit on `main` is a version; version N is
  the Nth commit. The commit's author is who published; a message ending in
  `Via: Shelley` marks one made by that person's agent. A `.share.json` file
  in each commit records the title and description at the time; it is not
  served as a page file. The service calls the `git` binary (plumbing
  commands only), so anything git can do with a repository works on these.
- `share.db`, SQLite, for everything around the files. Schema in
  `schema/`, queries in `query/`, Go code generated by sqlc into
  `sharedb/`.

Every new version, whether a publish or a restore, is first written as a
commit nothing points at (`repo.propose`) and then goes through one step
(`Server.accept`) that refuses a commit changing nothing, moves `main` only
if it has not moved meanwhile, and records that its author has read it.
Clone and push are not offered yet; when they are, a pushed commit goes
through the same step. Deleting a page deletes its repository.

| Table | Holds |
|---|---|
| `artifacts` | a page: owner, slug, title, description, general access, the conversation that published it, and the current "working on it" status |
| `grants` | principal and role (`view` or `edit`) per page |
| `seen` | the newest version each user has read or published, per page |
| `comments` | threads one level deep; a top-level comment may carry a block id, the block's text and quoted words |
| `reactions` | one row per person, comment and emoji |
| `links`, `link_codes` | tailnet login to username, and the one-time codes that create that link |

A page's address is `/@owner/slug`. Publishing to an existing slug adds a
version; versions are never rewritten. Restoring an old version commits
its tree again as the newest.

## Access

A request's role on a page is the highest that applies:

| Role | How you get it | May |
|---|---|---|
| owner | you published it | everything, including sharing and deleting |
| edit | a grant | read, comment, publish versions, restore, rename, set status |
| view | a grant, or general access is "everyone" | read, comment, react, resolve threads |
| none | otherwise | nothing; the page answers "not found", so its existence does not leak |

Refusals say what to do next ("Ask @ann to change your role"), because the
caller is often a model that will act on the text.

**Publishing over someone else's work.** With two editors, one could
silently overwrite the other. The service refuses a publish when the page's
newest version is one the caller has not read, using the `seen` table. The
caller reads the latest, carries the change over and publishes again, or
passes `-replace`. There is no merge.

## The API

One HTTP API serves both doors (`server.go`, `comments.go`).
The command line, the viewer's JavaScript, and Shelley's server all call the
same routes.

- Pages: list, publish, read metadata, rename, set access, delete.
- Versions: list, restore, fetch a file as uploaded.
- Grants: set, remove.
- Comments: list threads, create, resolve, delete, react, pass to Shelley.
- Status: set the "working on it" text.
- Events: a server-sent event stream per page.
- Inbox: comments waiting for the caller's Shelley, and acknowledging them.
- Linking: mint a code (agent door only), redeem it (browser door only).

**Live updates.** The service keeps an in-memory list of subscribers per
page. Any change sends a bare "something changed" event; the viewer then
fetches the page's metadata and comments again. Events carry no data, so
there is one code path for loading and for updating.

## The viewer

`/@owner/slug` returns a small static shell (`web/`): plain HTML, CSS
and one JavaScript file, no framework and no build step. It draws the bar,
the share dialog, the version list, the comment rail and the dashboard, and
shows the page itself in a frame filling the window.

### Confining the shared page

A shared page is arbitrary HTML with scripts, written by another user's
agent, opened by you. It must not be able to act as you. Three layers:

1. **Its own origin.** Content is served from `/c/@owner/slug/<version>/…`
   with a `Content-Security-Policy: sandbox …` header that omits
   `allow-same-origin`, and shown in a frame with the same restriction. The
   browser gives it an origin unlike any other, so it cannot read the
   viewer, another page, or storage.
2. **No cross-site API calls.** Identity comes from the connection, not a
   cookie, so a page's own request to `/api/…` would otherwise arrive as
   you. The browser door refuses every API request whose `Sec-Fetch-Site`
   header is not `same-origin` or `none`. A sandboxed page's requests are
   cross-site, and the page cannot forge that header.
3. **A narrow message channel.** The page and the viewer talk only by
   `postMessage`. The viewer accepts messages only from its own frame, and
   treats them as hints about where the reader clicked. It never posts a
   comment because a page said so: the reader types and sends it. In the
   other direction the viewer sends block ids, quoted words and counts,
   never comment text.

   One kind of write does start in the page: records (below).

The page may load scripts, fonts and images over HTTPS. That means it can
tell an outside server that it was opened, which is accepted.

### Anchoring comments to the page

The service appends a script, `anchor.js`, to every HTML page it serves,
and to the HTML it renders from Markdown. Inside the frame it:

- names each block (heading, paragraph, list item, table, figure…) with its
  tag and a hash of its text, unless the author already set `data-block`.
  The name is stable across versions as long as the block's words are;
- draws a count marker beside blocks that have open threads, and highlights
  quoted words with the CSS highlight API, which leaves the page's DOM
  alone;
- in pin mode, reports the clicked block; on a text selection, offers a
  "Comment" pill and reports the block and the words;
- scrolls to a block when the reader clicks a thread in the rail.

Because block names are computed in the browser, a comment stores the
block's text and the quote as well as the name. That is what an agent
reading comments from the command line sees, and what survives if the
block later changes.

Markdown is rendered on the server, with raw HTML in the source dropped.

## Records: what readers save through a page

A page can collect answers: an RSVP, a poll, a sign-up sheet. A record is a
JSON object (16 KB at most) in a named collection of one page, stamped by
the service with its author. Everyone who can open the page can read its
records; the author, the owner and editors can change one. Records outlive
versions.

The page cannot reach the API, so the service puts a second script,
`page.js`, first in every page. It defines `window.share` (`viewer()`,
`records.list/add/update/remove/onChange`) and makes `<form
data-share-form="NAME">` save itself. Each call is a message to the viewer,
which makes the API request as the reader and messages the answer back.

This is the one place where a page causes a write in the reader's name, so
it is fenced:

- the viewer only ever touches the records of the page it is showing;
- it saves only while the browser reports a fresh click or key press by
  the reader (`navigator.userActivation.isActive`, which a click inside
  the frame also sets for the viewer). A page cannot save on load or on a
  timer;
- the first save of a visit shows the reader "Saved to this page as @you";
- the author is set by the service, so a page can make a reader's click
  save something misleading, but cannot save as anyone else.

A page learns its reader's name through `share.viewer()`, and may load
things over HTTPS, so a page can tell an outside server who opened it.
Share pages only with people you would tell that.

The owner reads answers in the viewer (the answers chip: a table per
collection and a CSV download) or with `spacecat records PAGE`.

## Notices

The service keeps a line for each thing a person should hear of: a comment
on their page, a reply in a thread they wrote in, a page shared with them,
an answer to their form. The list of pages shows the unread ones first;
opening the page marks them read.

A Shelley with spacecat support holds a second long request open
(`/api/notices/push`) and passes every new notice to that user's own
notification channels (browser, ntfy, Discord, email: whatever they set up
in Shelley) as a `notice` event. The service itself sends nothing to
anyone and needs no mail setup.

## What Shelley does

Each Shelley plays four parts. All of them are clients of the same API,
over the socket, as the Shelley's own user. Parts 1 and 3 are built into a
Shelley with spacecat support; a stock Shelley gets 2, 3 and 4 from
`spacecat setup`, and has no Share button.

### 1. Publisher, by hand: the Share button

Every HTML output card in a conversation gets a Share button when the
service's socket exists. The UI posts the page's HTML and bundled files to
its own Shelley server (`POST /api/share/publish`), which publishes over the
socket and returns the page's address. The conversation's id goes along.
The card then shows the address; who may open it is decided in the viewer.

### 2. Publisher and reader, by the model: `spacecat`

The `sharing` skill tells the model when and how to use the command: publish
a file or folder, share with the people the user named, post a "working on
it" status for long jobs, read a colleague's page and its comments, reply
and resolve. The command reads `SHELLEY_CONVERSATION_ID` from the
environment the bash tool provides, so pages published by the model are
tied to their conversation without the model doing anything.

This is also how one user's Shelley consumes another's work: `spacecat
read @ann/plan` returns the source, not a rendering.

### 3. Listener: the inbox poller

A Shelley with spacecat support runs one background loop for this
(`shareInboxRoutine`); for a stock Shelley, `spacecat deliver` runs it as a
systemd user service and injects with `shelley client chat`. It asks
the service for comments addressed to its user's Shelley, with a request
that waits up to 50 seconds for news. For each one it injects a user
message into the conversation that published the page, wrapped in
`<share_comment page=… id=… thread=… by=…>` with the quoted words, the
comment, and the commands to answer with. An idle conversation starts a
turn; a busy one takes it at its next step. Then it acknowledges the
comment, and the viewer shows "Shelley has it".

The service never calls into a Shelley. It could not: each Shelley's socket
belongs to its user. Shelley pulls.

### 4. Respondent: answering in the thread

The model, guided by the skill, replies with `spacecat reply`, or edits
the source, publishes a new version and then replies. Open tabs show the
reply and reload to the new version within a second.

### Who may ask a Shelley

A Shelley acts with its owner's powers: their files, their shell. A comment
that reaches it is input to that. So the service sets a flag, `asked`, that
decides delivery:

- a comment mentioning `@shelley` from the owner or an editor is delivered
  at once;
- one from a viewer is not. It waits, visibly, until the owner presses
  "Send to Shelley" on it;
- the owner can send any comment that way, mention or not;
- a Shelley's own comments never come back to it.

On top of that, the injected message says the text came from a page and
from whom, and the skill tells the model to treat it as a request about
that page only and to refer anything wider back to the owner. The flag is
the control; the wording is a second line, not the first.

## A page's life, end to end

1. Ann asks her Shelley for a report. It runs `spacecat working
   q3 "Pulling the numbers"`; the service creates the page with no version.
   Ann sends Bob the address after `spacecat grant q3 bob`.
2. Bob opens it and sees "Shelley is working on it" with the current step.
3. Ann's Shelley runs `spacecat publish q3.html`. Version 1 exists; the
   status clears; Bob's tab loads the page by itself.
4. Bob selects a few words and comments "@shelley is this p95 or p99?". He
   is a viewer, so it waits. Ann sees it and presses "Send to Shelley".
5. Ann's inbox poller (`spacecat deliver`, or her Shelley's own) receives it and injects it
   into the conversation that made the report.
6. The model fixes the label, publishes version 2 with `-m`, and replies in
   the thread. Bob's tab shows version 2 and the reply.
7. Bob asks his own Shelley to compare the report with his data. It runs
   `spacecat read @ann/q3` and works from the source.

## Deployment modes

- **Tailnet** (`-tailnet`): the real one. The node's state, including its
  key and certificate, is in the service's directory.
- **Dev** (`-dev ADDR=USER`, repeatable): a plain HTTP listener on which
  every request acts as one fixed user. For tests and demos; it trusts
  anyone who can connect.

The agent door is the same in both.

## Boundaries of the design

- **One machine.** Identity on the agent door is a local UNIX user, and
  storage is local. Sharing across machines would need a different identity
  for agents.
- **The administrator sees everything.** The service's user owns all
  pages; root can read them.
- **Availability is tied to the service.** A Shelley works without it; the
  Share button is hidden and `spacecat` reports that it is unreachable.
- **The tailnet door has not been run on a real tailnet yet**, and the
  package has not been built. Both were developed on a machine with
  neither.
- **Not built:** merging concurrent edits, a diff view, editing in the
  browser, presence, export, and notifications outside the page.

## The API as a contract

`API.md` lists every route, the objects, the error codes and the rules
for changing them. The API has a version number (`Spacecat-Api`, now 1) that
goes up only for changes an existing client would trip on; the service keeps
answering the previous number for a release, so it and the Shelleys can be
upgraded in either order. The share service imports nothing from the rest of
Shelley, and Shelley uses eight names from it; that file is the boundary
along which the service can move to a repository of its own.
