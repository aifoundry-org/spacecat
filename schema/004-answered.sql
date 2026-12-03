-- answered: the Shelley a comment was meant for has replied in its thread,
-- or has finished the turn the comment started.
ALTER TABLE comments ADD COLUMN answered BOOLEAN NOT NULL DEFAULT FALSE;
UPDATE comments SET answered = TRUE WHERE delivered;
