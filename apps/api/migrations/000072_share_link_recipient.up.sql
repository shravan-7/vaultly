-- Who a share link was made for, in its maker's words: a list of links to the
-- same secret can be told apart. Never shown to whoever opens the link.
ALTER TABLE share_links
    ADD COLUMN recipient VARCHAR(100) NOT NULL DEFAULT '';
