-- InFlight measured flight durations sidecar (MIT licensed, layer world:inflight).
-- Applied by head/cmd/inflightload inside ONE transaction (or psql -1).
-- Pure idempotent DDL only: never touches statements, qualifiers, entities, or
-- field_provenance_mat, so ComputeReproHash is unchanged. Safe to run repeatedly.
CREATE TABLE IF NOT EXISTS public.flight_durations (
  from_node     INT NOT NULL,
  to_node       INT NOT NULL,
  from_name     TEXT NOT NULL,
  to_name       TEXT NOT NULL,
  seconds       INT NOT NULL CHECK (seconds > 0),
  estimated     BOOLEAN NOT NULL DEFAULT false,
  layer         TEXT NOT NULL,
  source_commit TEXT NOT NULL,
  source_sha256 TEXT NOT NULL,
  PRIMARY KEY (from_node, to_node)
);

CREATE INDEX IF NOT EXISTS idx_flight_durations_to_node
  ON public.flight_durations (to_node);

CREATE TABLE IF NOT EXISTS public.flight_duration_sources (
  layer             TEXT PRIMARY KEY,
  source_url        TEXT NOT NULL,
  source_commit     TEXT NOT NULL,
  license           TEXT NOT NULL,
  input_sha256      TEXT NOT NULL,
  pair_count        INT NOT NULL,
  target_build_note TEXT NOT NULL,
  loaded_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
