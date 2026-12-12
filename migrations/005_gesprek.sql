CREATE TABLE project_messages (
    sequence bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project text NOT NULL,
    id text UNIQUE NOT NULL,
    created_at timestamptz NOT NULL,
    content jsonb NOT NULL CHECK (pg_column_size(content) <= 32768)
);
CREATE INDEX message_order ON project_messages(project, sequence DESC);
CREATE TRIGGER project_message_immutable BEFORE UPDATE OR DELETE ON project_messages
  FOR EACH ROW EXECUTE FUNCTION lds_immutable();
