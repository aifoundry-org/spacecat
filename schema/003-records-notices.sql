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
    kind TEXT NOT NULL, -- comment | reply | shared | record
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
