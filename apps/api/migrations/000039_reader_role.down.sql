-- PostgreSQL can't drop a value from an enum. 000040's down migration
-- removes every membership that used it; the value itself stays, unused.
SELECT 1;
