-- Secure notes (Slice 9.2, ADR-069): text to keep safe, with nothing else
-- to it. Custom fields need no schema change: they live inside each
-- version's encrypted blob.
ALTER TYPE secret_type ADD VALUE IF NOT EXISTS 'secure_note';
