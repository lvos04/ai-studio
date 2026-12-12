-- De planner kent het toegestane profiel op het moment van toewijzen.
-- Bestaande metingen en standaardrecepten hebben geen extern programma.
ALTER TABLE usage_events
  ADD COLUMN program text,
  ADD COLUMN program_version text,
  ADD COLUMN program_sha256 text,
  ADD CONSTRAINT usage_program_fields CHECK (
    (program IS NULL AND program_version IS NULL AND program_sha256 IS NULL)
    OR (program IS NOT NULL AND program IN ('opencode','openai')
        AND program_version IS NOT NULL AND length(program_version) BETWEEN 1 AND 20
        AND program_sha256 IS NOT NULL AND program_sha256 ~ '^[0-9a-f]{64}$')
  );
