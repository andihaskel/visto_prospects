-- Runs on every start, in production too. Statements must be idempotent and
-- additive. Sent as one query, so it is a single transaction.
SELECT pg_advisory_xact_lock(742014);
CREATE TABLE IF NOT EXISTS run_events(id bigserial PRIMARY KEY,run_id int NOT NULL,at timestamptz NOT NULL DEFAULT now(),message text NOT NULL,detail text NOT NULL DEFAULT '');
CREATE INDEX IF NOT EXISTS run_events_run ON run_events(run_id,id);
ALTER TABLE evidence ADD COLUMN IF NOT EXISTS status text NOT NULL DEFAULT 'yes';
-- Companies a person deleted from a campaign; discovery does not bring them back.
CREATE TABLE IF NOT EXISTS removed(campaign_id int NOT NULL,domain text NOT NULL,PRIMARY KEY(campaign_id,domain));
ALTER TABLE leads ADD COLUMN IF NOT EXISTS decision text NOT NULL DEFAULT '';
ALTER TABLE leads ADD COLUMN IF NOT EXISTS reason text NOT NULL DEFAULT '';
-- Read from the brand's home page. site_at NULL means it is still to be read.
ALTER TABLE companies ADD COLUMN IF NOT EXISTS photos jsonb NOT NULL DEFAULT '[]';
ALTER TABLE companies ADD COLUMN IF NOT EXISTS instagram text NOT NULL DEFAULT '';
ALTER TABLE companies ADD COLUMN IF NOT EXISTS email text NOT NULL DEFAULT '';
ALTER TABLE companies ADD COLUMN IF NOT EXISTS site_at timestamptz;
