-- research: the page's Shelley says this needs finding out, which is work for
-- the conversation that did the research, not for whoever keeps the page.
ALTER TABLE comments ADD COLUMN research BOOLEAN NOT NULL DEFAULT FALSE;
