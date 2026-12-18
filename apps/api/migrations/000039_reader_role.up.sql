-- Service accounts (Slice 8.1, ADR-065): a role only service accounts hold,
-- which reveals secrets in the vaults it is granted and changes nothing.
-- On its own migration: a value added to an enum can't be used in the
-- transaction that adds it, and 000040 uses it.
ALTER TYPE workspace_role ADD VALUE IF NOT EXISTS 'reader';
