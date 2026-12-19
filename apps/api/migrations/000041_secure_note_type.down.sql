-- PostgreSQL can't drop a value from an enum, and secure notes may exist:
-- they're people's data, so the down migration leaves them (and the value)
-- alone. A build from before this migration doesn't know the type.
SELECT 1;
