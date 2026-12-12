CREATE FUNCTION lds_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'Historische gegevens zijn alleen-lezen';
END
$$;
CREATE TRIGGER evidence_immutable BEFORE UPDATE OR DELETE ON objects FOR EACH ROW EXECUTE FUNCTION lds_immutable();
CREATE TRIGGER audit_immutable BEFORE UPDATE OR DELETE ON events FOR EACH ROW EXECUTE FUNCTION lds_immutable();
CREATE TABLE deliveries (
  project text NOT NULL, delivery text NOT NULL, digest text NOT NULL,
  arrived_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(project,delivery)
);
CREATE TABLE usage_events (
  id text PRIMARY KEY, project text NOT NULL, job text NOT NULL, provider text NOT NULL,
  source text NOT NULL, confidence text NOT NULL, requests integer NOT NULL,
  cost_cents integer NOT NULL CHECK(cost_cents=0), observed_at timestamptz NOT NULL DEFAULT now()
);
