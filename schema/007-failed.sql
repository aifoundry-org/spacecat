-- failed: why the page's Shelley could not answer a comment it was given.
-- handed: this research need has been sent to the conversation behind the page.
ALTER TABLE comments ADD COLUMN failed TEXT NOT NULL DEFAULT '';
ALTER TABLE comments ADD COLUMN handed BOOLEAN NOT NULL DEFAULT FALSE;
