-- A chat webhook would send bodies its receiver refuses.
DELETE FROM webhooks WHERE format <> 'json';
ALTER TABLE webhooks DROP COLUMN format;
