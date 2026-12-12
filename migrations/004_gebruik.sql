-- Bestaande tellingen blijven staan. Geen worker of poging reconstrueren
-- als die destijds niet in de gebruiksmeting is vastgelegd.
ALTER TABLE usage_events
  ADD COLUMN worker text,
  ADD COLUMN role text CHECK (role IN ('maker','audit','ci')),
  ADD COLUMN attempt smallint CHECK (attempt BETWEEN 1 AND 3),
  ADD COLUMN fence bigint CHECK (fence > 0),
  ADD COLUMN task_kind text,
  ADD COLUMN goal text,
  ADD COLUMN version text,
  ADD CONSTRAINT usage_request_count CHECK (requests > 0);
CREATE UNIQUE INDEX usage_per_lease ON usage_events(job,fence) WHERE fence IS NOT NULL;
CREATE INDEX usage_by_project ON usage_events(project,observed_at DESC);
CREATE TRIGGER usage_immutable BEFORE UPDATE OR DELETE ON usage_events
  FOR EACH ROW EXECUTE FUNCTION lds_immutable();
