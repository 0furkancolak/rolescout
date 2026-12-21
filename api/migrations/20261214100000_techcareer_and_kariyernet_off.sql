-- techcareer.net: the public IT job list of a Turkish job site, read from the
-- list pages every visitor gets (robots.txt allows /jobs). See
-- docs/sources/techcareer.md.
INSERT INTO source_adapter_reviews (adapter, enabled, reviewed_at, note) VALUES
    ('techcareer', TRUE, NOW(), 'Public job list of techcareer.net (list data only, no posting pages); robots.txt allows /jobs; see docs/sources/techcareer.md')
ON CONFLICT (adapter) DO NOTHING;

INSERT INTO job_sources (key, name, base_url, enabled, adapter, config, sync_interval) VALUES
    ('techcareer', 'techcareer.net', 'https://www.techcareer.net/jobs', TRUE, 'techcareer', '{}', INTERVAL '12 hours')
ON CONFLICT (key) DO NOTHING;

-- kariyer.net answers every automated client with a PerimeterX captcha (403),
-- so its lists only produced failed runs every three hours. They stay
-- configured; `admin sources enable -key <key>` turns one back on.
UPDATE job_sources SET enabled = FALSE WHERE adapter = 'kariyernet';
