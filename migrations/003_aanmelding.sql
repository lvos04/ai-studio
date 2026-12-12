CREATE TABLE second_factor (
 account text PRIMARY KEY REFERENCES accounts(id),
 sealed bytea NOT NULL,
 last_step bigint NOT NULL,
 activated timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE challenge_limit (
 scope text PRIMARY KEY,
 failed integer NOT NULL,
 valid_until timestamptz NOT NULL
);
