CREATE TABLE lds_state (
  id smallint PRIMARY KEY CHECK (id = 1),
  revision bigint NOT NULL DEFAULT 0,
  body jsonb NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE accounts (
  id text PRIMARY KEY, login text UNIQUE NOT NULL, password_hash text NOT NULL,
  role text NOT NULL CHECK (role IN ('owner','viewer','reviewer')),
  project text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
  revoked boolean NOT NULL DEFAULT false
);
CREATE TABLE sessions (
  digest text PRIMARY KEY, account text NOT NULL REFERENCES accounts(id),
  csrf text NOT NULL, expires_at timestamptz NOT NULL
);
CREATE INDEX session_expiry ON sessions(expires_at);
CREATE TABLE bootstrap (
  id smallint PRIMARY KEY CHECK (id = 1), digest text NOT NULL, expires_at timestamptz NOT NULL
);
CREATE TABLE events (
  sequence bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  event_id text UNIQUE NOT NULL, schema_version smallint NOT NULL DEFAULT 1,
  project text NOT NULL, aggregate_id text NOT NULL, type text NOT NULL,
  occurred_at timestamptz NOT NULL DEFAULT now(), actor_ref text NOT NULL,
  correlation_id text NOT NULL, causation_id text NOT NULL,
  payload jsonb NOT NULL CHECK (pg_column_size(payload) < 8192)
);
CREATE INDEX scoped_events ON events(project,sequence);
CREATE TABLE outbox (
  event_id text PRIMARY KEY REFERENCES events(event_id),
  operation text NOT NULL, project text NOT NULL, job text NOT NULL,
  target text NOT NULL, sha text NOT NULL,
  attempts integer NOT NULL DEFAULT 0, available_at timestamptz NOT NULL DEFAULT now(),
  done_at timestamptz, last_error text
);
CREATE INDEX pending_operations ON outbox(available_at) WHERE done_at IS NULL;
CREATE TABLE objects (
  id text PRIMARY KEY, project text NOT NULL, job text NOT NULL, sha text NOT NULL,
  digest text NOT NULL CHECK(length(digest)=64), kind text NOT NULL,
  size bigint GENERATED ALWAYS AS (octet_length(content)) STORED,
  content bytea NOT NULL CHECK(octet_length(content)<=4194304),
  created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(project,job,kind)
);
CREATE TABLE replay (
  principal text NOT NULL, key text NOT NULL, input_hash text NOT NULL,
  response jsonb NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY(principal,key)
);
