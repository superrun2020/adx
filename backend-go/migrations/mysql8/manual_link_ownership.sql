ALTER TABLE link_metadata ADD COLUMN channel_start_date DATE DEFAULT NULL;

-- Recover explicit link creations without relabelling imported GAM inventory.
UPDATE link_metadata m
SET m.channel_assigned=1
WHERE m.channel_assigned=0 AND m.channel_id IS NULL AND EXISTS (
  SELECT 1 FROM audit_logs a WHERE a.action='gam.link_create'
  AND a.target_id=CONCAT(m.network_code,':',m.domain)
);
