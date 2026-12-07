-- A tailnet login bound to a UNIX user of this host.
CREATE TABLE links (
    login TEXT PRIMARY KEY,
    username TEXT NOT NULL
);

-- One-time codes that create a link.
CREATE TABLE link_codes (
    code TEXT PRIMARY KEY,
    username TEXT NOT NULL,
    expires_at TIMESTAMP NOT NULL
);

-- A page. Its files and versions live in a git repository of its own (see repo.go).
CREATE TABLE artifacts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    owner TEXT NOT NULL,
    slug TEXT NOT NULL,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    -- restricted: owner and grants only. everyone: any user of this host or tailnet may view.
    access TEXT NOT NULL DEFAULT 'restricted',
    -- The Shelley conversation that published it; mentions of @shelley go there.
    conversation_id TEXT NOT NULL DEFAULT '',
    -- What the agent says it is doing, as JSON; empty when idle.
    status TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (owner, slug)
);

CREATE TABLE grants (
    artifact_id INTEGER NOT NULL REFERENCES artifacts(id) ON DELETE CASCADE,
    -- A UNIX username or a tailnet login.
    principal TEXT NOT NULL,
    role TEXT NOT NULL, -- view | edit
    PRIMARY KEY (artifact_id, principal)
);

CREATE TABLE comments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    artifact_id INTEGER NOT NULL REFERENCES artifacts(id) ON DELETE CASCADE,
    parent_id INTEGER REFERENCES comments(id) ON DELETE CASCADE,
    author TEXT NOT NULL,
    agent BOOLEAN NOT NULL,
    version INTEGER NOT NULL,
    block TEXT NOT NULL DEFAULT '',
    block_text TEXT NOT NULL DEFAULT '',
    quote TEXT NOT NULL DEFAULT '',
    body TEXT NOT NULL,
    resolved BOOLEAN NOT NULL DEFAULT FALSE,
    -- asked: this comment is for the Shelley that published the page. Set at
    -- once when the owner or an editor mentions @shelley; a viewer's mention
    -- waits for the owner to pass it on. delivered: that Shelley has taken it.
    asked BOOLEAN NOT NULL DEFAULT FALSE,
    delivered BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- answered: the Shelley a comment was meant for has replied in its
    -- thread, or has finished the turn the comment started.
    answered BOOLEAN NOT NULL DEFAULT FALSE,
    -- research: the page's Shelley says this needs finding out, which is work
    -- for the conversation that did the research, not for whoever keeps the page.
    research BOOLEAN NOT NULL DEFAULT FALSE,
    -- failed: why the page's Shelley could not answer a comment it was given.
    failed TEXT NOT NULL DEFAULT '',
    -- handed: this research need was sent to the conversation behind the page.
    handed BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE INDEX comments_artifact ON comments(artifact_id);

CREATE TABLE reactions (
    comment_id INTEGER NOT NULL REFERENCES comments(id) ON DELETE CASCADE,
    author TEXT NOT NULL,
    emoji TEXT NOT NULL,
    PRIMARY KEY (comment_id, author, emoji)
);

-- The newest version each user has read or published. Publishing over a
-- version the user has not seen is refused.
CREATE TABLE seen (
    artifact_id INTEGER NOT NULL REFERENCES artifacts(id) ON DELETE CASCADE,
    principal TEXT NOT NULL,
    version INTEGER NOT NULL,
    PRIMARY KEY (artifact_id, principal)
);

-- A saved look: a short Markdown note of colours, fonts and tone that agents
-- read before building a page. Every user of the service can read them all.
CREATE TABLE looks (
    owner TEXT NOT NULL,
    name TEXT NOT NULL,
    body TEXT NOT NULL,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (owner, name)
);

-- Data a page's readers save through it: a form's answers, a checklist's
-- ticks. Everyone who can open the page can read them.
CREATE TABLE records (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    artifact_id INTEGER NOT NULL REFERENCES artifacts(id) ON DELETE CASCADE,
    collection TEXT NOT NULL,
    author TEXT NOT NULL,
    data TEXT NOT NULL, -- a JSON object
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX records_by_collection ON records (artifact_id, collection, id);

-- Something a person should hear about: a comment on their page, a reply
-- in their thread, a page shared with them, an answer to their form.
CREATE TABLE notices (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    recipient TEXT NOT NULL,
    actor TEXT NOT NULL,
    agent BOOLEAN NOT NULL, -- the actor's Shelley, not the person
    kind TEXT NOT NULL, -- comment | reply | mention | failed | shared | record
    artifact_id INTEGER NOT NULL REFERENCES artifacts(id) ON DELETE CASCADE,
    comment_id INTEGER REFERENCES comments(id) ON DELETE CASCADE,
    body TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- seen: the person opened the page or dismissed it.
    -- pushed: the recipient's Shelley passed it on to their devices.
    seen BOOLEAN NOT NULL DEFAULT FALSE,
    pushed BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE INDEX notices_by_recipient ON notices (recipient, seen, id);
