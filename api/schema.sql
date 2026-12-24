CREATE TABLE IF NOT EXISTS businesses(id serial PRIMARY KEY, name text UNIQUE NOT NULL);
INSERT INTO businesses(name) VALUES('Visto') ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS campaigns(id serial PRIMARY KEY, business_id int NOT NULL REFERENCES businesses, config jsonb NOT NULL);
INSERT INTO campaigns(business_id,config)
SELECT id,'{"name":"Visto México","market":"México","icp":"Marcas de moda, belleza, skincare, activewear, calzado, joyería y accesorios con ecommerce propio","signals":"Inversión en marketing digital, colaboraciones con creadoras y programas de afiliación","value":"Campañas con creadoras basadas en ventas verificadas e incentivos por resultados","criteria":[{"name":"Ecommerce propio","weight":40},{"name":"Colaboración con creadoras","weight":25},{"name":"Programa de afiliación","weight":20},{"name":"Inversión en marketing digital","weight":15}]}'
FROM businesses WHERE name='Visto' AND NOT EXISTS(SELECT FROM campaigns);
CREATE TABLE IF NOT EXISTS runs(id serial PRIMARY KEY,campaign_id int NOT NULL REFERENCES campaigns,status text NOT NULL DEFAULT 'queued',discovered boolean NOT NULL DEFAULT false,attempts int NOT NULL DEFAULT 0, available_at timestamptz NOT NULL DEFAULT now(),error text NOT NULL DEFAULT '', created_at timestamptz DEFAULT now());
CREATE UNIQUE INDEX IF NOT EXISTS active_run ON runs(campaign_id) WHERE status IN ('queued','running');
CREATE TABLE IF NOT EXISTS companies(id serial PRIMARY KEY,domain text UNIQUE NOT NULL,name text NOT NULL);
CREATE TABLE IF NOT EXISTS tasks(run_id int REFERENCES runs,company_id int REFERENCES companies,source_url text NOT NULL,done boolean NOT NULL DEFAULT false,PRIMARY KEY(run_id,company_id));
CREATE TABLE IF NOT EXISTS leads(id serial PRIMARY KEY,campaign_id int NOT NULL REFERENCES campaigns,company_id int NOT NULL REFERENCES companies,score int NOT NULL,fit boolean NOT NULL,run_id int REFERENCES runs, UNIQUE(campaign_id,company_id));
CREATE TABLE IF NOT EXISTS evidence(id serial PRIMARY KEY,lead_id int NOT NULL REFERENCES leads,criterion text NOT NULL,fact text NOT NULL,url text NOT NULL,UNIQUE(lead_id,criterion,fact,url));
CREATE TABLE IF NOT EXISTS contacts(id serial PRIMARY KEY,company_id int NOT NULL REFERENCES companies,name text NOT NULL,role text NOT NULL,email text NOT NULL,url text NOT NULL,UNIQUE(company_id,name,role,email));
CREATE TABLE IF NOT EXISTS outreach(id serial PRIMARY KEY,lead_id int UNIQUE NOT NULL REFERENCES leads,evidence_id int NOT NULL REFERENCES evidence,body text NOT NULL,status text NOT NULL DEFAULT 'pending',followup date);
ALTER TABLE contacts ADD COLUMN IF NOT EXISTS quote text NOT NULL DEFAULT '';

-- Older runs have no reliable spending history. A NULL cap blocks further charges.
ALTER TABLE runs ADD COLUMN IF NOT EXISTS budget_cents integer CHECK (budget_cents > 0);
ALTER TABLE runs ADD COLUMN IF NOT EXISTS reserved_cents integer NOT NULL DEFAULT 0 CHECK (reserved_cents >= 0);

-- Step-by-step trace of each run. Production needs this applied by hand.
CREATE TABLE IF NOT EXISTS run_events(id bigserial PRIMARY KEY,run_id int NOT NULL,at timestamptz NOT NULL DEFAULT now(),message text NOT NULL,detail text NOT NULL DEFAULT '');
CREATE INDEX IF NOT EXISTS run_events_run ON run_events(run_id,id);
