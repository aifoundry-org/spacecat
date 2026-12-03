-- A saved look: a short Markdown note of colours, fonts and tone that agents
-- read before building a page. Every user of the service can read them all.
CREATE TABLE looks (
    owner TEXT NOT NULL,
    name TEXT NOT NULL,
    body TEXT NOT NULL,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (owner, name)
);
