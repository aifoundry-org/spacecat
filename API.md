# The share service's API, version 1

This file is the contract between the share service and its clients: the
Shelleys of the host, the `spacecat` command, and anything else that
publishes or reads pages. The viewer in `web/` is served by the service
itself and is not bound by it. A test fails if a route is missing here.

## Reaching it, and who you are

| Door | Address | Who the caller is |
|---|---|---|
| Unix socket | `$SPACECAT_SOCKET`, default `/run/spacecat/spacecat.sock` | The UNIX user of the connecting process, acting as that user's **agent** |
| Browser | the service's base URL (tailnet or a `-dev` listener) | A **person**: the tailnet login, linked to a UNIX user with `POST /api/link` |

There are no keys or passwords yet. Browser requests to `/api/` and `/link` must carry
`Sec-Fetch-Site: same-origin` or `none`, so that a shared page cannot act as
its reader. The one exception is `GET /link` opened as a page
(`Sec-Fetch-Mode: navigate`, `Sec-Fetch-Dest: document`), so that the link
`spacecat link` prints works when clicked in a chat.

**HTTP Basic auth**, on any door, says who a program is: username `USER`, or
`USER@HOST` for the machine calling as them (`ann@shelley-1.example`), and
a token as the password. Such a caller is an **agent**; `HOST` is passed
along (`host` in `GET /api/me`, and the logs). A request with Basic auth and
no `Sec-Fetch-Site` is taken as a program, not a browser, and the rule above
does not apply to it. **For now the token is not checked**: the name is
believed only if it is the one the door itself tells (the socket's UNIX
user; the tailnet login, or the user it is linked to), and is otherwise
refused with `401` (code `unauthorized`) and a Basic challenge. That is the
first version of an identity check that will look at the token. The git
routes always ask for Basic auth: a request without it gets the challenge,
which is what makes git send the URL's user.

Three things differ by kind of caller: a person may publish a draft and may
retry a failed comment, an agent may not; only an agent reads the inbox; a
page's own agent never has its own comments handed back to it.

## Versions

- The service puts `Spacecat-Api: 1` on every answer and reports `api` in
  `GET /api/me`.
- A client sends `Spacecat-Api: N`, the version it was built for. The service
  answers versions from its oldest supported one up to its own. Anything else gets
  `426` with code `api_version` and a sentence saying which side to upgrade.
  A request with no header is taken as current.
- **The number changes only for a change an existing client would trip
  on**: a route or field removed or renamed, a field's meaning or type
  changed, a new required field, a stricter rule.
- **These do not change it**, and clients must put up with them: a new
  route, a new optional request field, a new field in an answer, a new
  error code, a new notice kind.
- When the number goes up, the service keeps answering the previous one for
  at least one release (`minAPIVersion` in `api.go`), so the service and its
  clients can be upgraded in either order.

## Conventions

- JSON in and out. Times are RFC 3339.
- A refusal is `{"code": "...", "error": "..."}` with a 4xx status. The
  `error` text is written to be read by a model and says what to do next.
  Codes: `bad_request` 400, `unauthorized` 401, `forbidden` 403, `not_found` 404 (also for pages
  the caller may not know exist), `api_version` 426, and for 409: `conflict`
  (publishing over a version the caller has not read), `unchanged`, `full`,
  `not_listening`, `not_failed`, `not_research`.
- A page is `{owner}/{slug}`. Roles, lowest first: `view`, `edit`, `owner`.
- `SHELLEY_CONVERSATION_ID` in the environment of `spacecat publish`
  becomes the page's `conversation_id`: the conversation that hears comments
  meant for the page's agent.

## Objects

**Page**: `owner`, `slug`, `title`, `description`, `access` (`restricted` |
`everyone`), `role` (the caller's), `version` (0: only a "working on it"
page), `url`, `updated_at`, `open_comments`, `records`, `shared`, `people`,
`listening` (a conversation is attached), `status` (`text`, `done`, `since`,
`by`; while an agent works on it). For `edit` and up: `draft` (`author`,
`agent`, `message`, `changed`, `created_at`) and `questions` (`id`, `body`,
`research`, `handed`: threads the page's agent opened that wait on a person).
For the owner: `conversation_id`, `grants`. On publish: `warnings`.

**Comment**: `id`, `parent_id`, `author`, `agent`, `version`, `block`,
`block_text`, `quote`, `body`, `resolved`, `created_at`, `reactions`
(`emoji`, `by`), `replies` (one level). For the page's agent: `asked` (meant
for it), `delivered` (it has it), `answered` (it replied, or its turn
ended), `failed` (why it could not answer), `research` (needs finding out by
the conversation behind the page), `handed` (and that conversation was asked).

**Mention** (inbox): `id`, `thread_id`, `owner`, `slug`, `title`, `url`,
`conversation_id`, `author`, `agent`, `block`, `block_text`, `quote`, `body`.

**Notice**: `id`, `kind` (`comment` | `reply` | `mention` | `failed` |
`shared` | `record`), `actor`, `agent`, `owner`, `slug`, `title`, `body`,
`comment_id`, `url`, `created_at`.

**Version**: `number`, `commit`, `author`, `agent`, `message`, `files`, `created_at`.

**Record**: `id`, `collection`, `author`, `data` (any JSON object), `created_at`, `updated_at`.

## Routes

### Caller

| Route | Does |
|---|---|
| `GET /api/me` | `name`, `login`, `agent`, `host`, `base_url`, `git_base` (where programs on the service's machine reach the git routes: its first `-dev` door, else `base_url`), `api`, `delivers` (the caller's Shelley took its whole inbox in the last two minutes, so it brings comments to conversations itself) |
| `POST /api/link` | Agent only. `url` of a one-time link that ties the browser that opens it to this UNIX user |
| `GET /link` | The page that link opens (`?code=`): it names the tailnet login and the UNIX user, and links nothing. It may be followed from another site, as a top-level navigation only |
| `POST /link` | The button on that page (form field `code`): links them, once, and redirects to `/` |

### Pages

| Route | Needs | Does |
|---|---|---|
| `GET /api/artifacts` | | Pages of the caller and pages shared with them. `?conversation=ID,ID` keeps the caller's pages published by those conversations |
| `POST /api/artifacts` | owner or edit | Publish. `owner`, `slug`, `title`, `description`, `message`, `conversation_id`, `files` (path → base64 bytes; none opens a "working on it" page), `replace`, `draft`, `base`. Answers the page |
| `GET /api/a/{owner}/{slug}` | view | The page |
| `PATCH /api/a/{owner}/{slug}` | edit; owner for `access` | `title`, `description`, `access` |
| `DELETE /api/a/{owner}/{slug}` | owner | Delete it with its history |
| `GET /api/a/{owner}/{slug}/events` | view | Server-sent `change` events, one per change to the page or its comments |
| `POST /api/a/{owner}/{slug}/status` | edit | `text`: what the agent is doing now; `""` clears it |
| `POST /api/a/{owner}/{slug}/seen` | view | Marks the caller's notices about this page read |

### Versions, files, drafts

| Route | Needs | Does |
|---|---|---|
| `GET /api/a/{owner}/{slug}/versions` | view | Versions, newest first |
| `POST /api/a/{owner}/{slug}/restore` | edit | `version`: publish it again as the newest |
| `GET /api/a/{owner}/{slug}/files/{path...}` | view; edit for a draft | A source file as stored. `?version=N` or `draft`; reading it counts as having read that version |
| `POST /api/a/{owner}/{slug}/draft/publish` | edit, a person | Make the draft the newest version |
| `DELETE /api/a/{owner}/{slug}/draft` | edit | Discard the draft |
| `GET /c/{owner}/{slug}/{version}/{path...}` | view | The page as shown: sandboxed, Markdown rendered, scripts injected. For frames, not for reading source |

### Git (clone and fetch: view; push: edit)

A page's history over git's smart HTTP protocol: `git clone BASE/git/@owner/slug.git`
with `USER@` put in BASE, BASE being `git_base` (`client.GitURL` builds it
without the user; `spacecat clone PAGE` runs it with yours, and sets the
clone up to push). Callers must say who they are with Basic auth (above),
and are logged. In a URL the `@` of `USER@HOST` is written `%40`:
`http://ann%40shelley-1.example@BASEHOST/git/@ann/plan.git`.

The clone has one branch, `main`, one commit per version, oldest first:
author the publisher (`name@host`), committer `spacecat` (or the pusher),
the version's message, and a `Via: Shelley` trailer when the publisher's
Shelley made it. Each commit holds the page's files and `.share.json`
(`title`, `description`). Drafts are not served.

**Pushing publishes.** `git push origin HEAD:main` of one commit on top of
the newest version makes it the next version, as `POST /api/artifacts`
would: it needs edit access, and the commit

- has the newest version as its one parent (otherwise: pull with `--rebase`,
  or squash into one commit),
- has the pusher as its author name; an agent's message ends with the
  trailer `Via: Shelley`,
- holds `.share.json` with a `title`, which, with `description`, becomes the
  page's,
- holds plain files only, and changes something.

Only `refs/heads/main` is taken. What is refused is said in git's report,
next to the ref; what is published, and lint's warnings, are `remote:`
lines. A push is taken as it is: no `-base` rewriting, and a folder of
sections is not packed into one page, as `spacecat publish` would do.

Cloning and fetching need view access, as reading the page does; to
anyone else the page does not exist. The routes are served on every door;
browsers' cross-site requests are refused as for `/api/`, so a shared page
reaches none of it. Errors on these routes are plain text, which git shows.

| Route | Does |
|---|---|
| `GET /git/{owner}/{repo}/info/refs` | `?service=git-upload-pack` (view) or `git-receive-pack` (edit): the refs. `{owner}` is `@owner`, `{repo}` is `slug.git` |
| `POST /git/{owner}/{repo}/git-upload-pack` | The pack for a clone or fetch: view |
| `POST /git/{owner}/{repo}/git-receive-pack` | A push: edit |

### Access

| Route | Needs | Does |
|---|---|---|
| `PUT /api/a/{owner}/{slug}/grants` | owner | `principal`, `role` (`view` | `edit`) |
| `DELETE /api/a/{owner}/{slug}/grants/{principal}` | owner | Take it away |

### Comments

| Route | Needs | Does |
|---|---|---|
| `GET /api/a/{owner}/{slug}/comments` | view | Threads, oldest first |
| `POST /api/a/{owner}/{slug}/comments` | view | `body`, and `parent_id` to reply, or `block`, `block_text`, `quote` to pin. `research`: the page's own agent only, on a new thread |
| `PATCH /api/a/{owner}/{slug}/comments/{id}` | view | `resolved` |
| `DELETE /api/a/{owner}/{slug}/comments/{id}` | author or owner | |
| `POST /api/a/{owner}/{slug}/comments/{id}/reactions` | view | `emoji`: toggles the caller's reaction |
| `POST /api/a/{owner}/{slug}/comments/{id}/ask` | owner | Pass a viewer's comment on to the page's agent |
| `POST /api/a/{owner}/{slug}/comments/{id}/retry` | owner, a person | Hand a failed comment to the agent again |
| `POST /api/a/{owner}/{slug}/comments/{id}/handed` | owner | A research need was sent to the conversation |

### An agent's inbox

What makes comments reach a conversation. One consumer per user: two
Shelleys of one user would both be handed each mention.

| Route | Does |
|---|---|
| `GET /api/inbox` | Agent only. Mentions asked and not yet delivered. `?wait=SECONDS` (up to 55) holds the request until one arrives. `?conversation=ID` keeps those for one conversation: what `spacecat listen` asks for |
| `GET /api/inbox/waiting` | Agent only. Ids of the caller's conversations that were handed a comment and have neither answered nor failed |
| `POST /api/inbox/ack` | `id`: delivered to its conversation |
| `POST /api/inbox/done` | `conversation_id`, `error`, `id`. A turn ended. No `error`: what it was given is answered. With `error`: it stays open, says why, and the owner is told; `id` narrows that to one comment. With `error` and no `conversation_id`: all of the caller's, as after a restart |

### Notices

| Route | Does |
|---|---|
| `GET /api/notices` | The caller's unread notices |
| `POST /api/notices/seen` | Marks them all read |
| `GET /api/notices/push` | Agent side: notices not yet passed to the user's channels; `?wait=` as the inbox |
| `POST /api/notices/pushed` | `id`: passed on |

### Records (answers saved through a page)

| Route | Needs | Does |
|---|---|---|
| `GET /api/a/{owner}/{slug}/records` | view | `?collection=` narrows |
| `POST /api/a/{owner}/{slug}/records` | view | `collection`, `data` (object, 16 KB at most) |
| `PATCH /api/a/{owner}/{slug}/records/{id}` | author, edit or owner | `data` |
| `DELETE /api/a/{owner}/{slug}/records/{id}` | author, edit or owner | |

### Looks (saved styles)

| Route | Does |
|---|---|
| `GET /api/looks` | Looks, the caller's and other users' |
| `GET /api/looks/{owner}/{name}` | One look. Any user of the service may read it |
| `PUT /api/looks/{name}` | `body` |
| `DELETE /api/looks/{name}` | |

## What Shelley uses

So that a change here can be checked against its one outside client:
`me`, `artifacts` (list by conversation, publish), `status`, the inbox
(three routes), notices push and pushed, `comments/{id}/handed`, and through
`spacecat` nearly everything else. From the Go package it takes
`Client`, `NewClient`, `Error`, `Mention`, `Notice`, `SlugFor`, `SocketPath`
and `RunCLI`.
