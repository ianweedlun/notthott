-- Synthetic CI provenance fixture. 100% invented names/values/layers — zero game data.
-- Load order: schema.sql -> this fixture -> migrations/001_field_provenance_mat.sql.
-- entities rows are required by the API EntityExists gate; statements drive winners.

INSERT INTO public.entities (kind, id) VALUES
  ('item', '990001'),
  ('item', '990002'),
  ('zone', '990101'),
  ('zone', '990102')
ON CONFLICT (kind, id) DO NOTHING;

-- Every group that has >1 statement uses distinct layers per statement so
-- all_statements layer-token membership is unambiguous.
INSERT INTO public.statements
  (guid, kind, entity_id, property, value_json, rank, layer, source, source_commit, target_build, retrieved_at)
VALUES
  -- item 990001: preferred beats normal on name
  ('item:990001:name:p1', 'item', '990001', 'name', '"Synthetic CI Preferred Sword"'::jsonb, 'preferred', 'synthetic:ci_preferred', 'synthetic:ci_fixture', 'ci0001', '0.0.0-ci-synthetic', '2026-12-28T00:00:00Z'),
  ('item:990001:name:n1', 'item', '990001', 'name', '"Synthetic CI Normal Sword"'::jsonb, 'normal', 'synthetic:ci_normal', 'synthetic:ci_fixture', 'ci0001', '0.0.0-ci-synthetic', '2026-12-28T00:00:00Z'),
  ('item:990001:item_level:n1', 'item', '990001', 'item_level', '77'::jsonb, 'normal', 'synthetic:ci_client', 'synthetic:ci_fixture', 'ci0001', '0.0.0-ci-synthetic', '2026-12-28T00:00:00Z'),
  ('item:990001:required_level:n1', 'item', '990001', 'required_level', '12'::jsonb, 'normal', 'synthetic:ci_client', 'synthetic:ci_fixture', 'ci0001', '0.0.0-ci-synthetic', '2026-12-28T00:00:00Z'),
  ('item:990001:sell_price:n1', 'item', '990001', 'sell_price', '345'::jsonb, 'normal', 'synthetic:ci_client', 'synthetic:ci_fixture', 'ci0001', '0.0.0-ci-synthetic', '2026-12-28T00:00:00Z'),

  -- item 990002: same-rank tie broken by guid ASC (tie-a < tie-b)
  ('item:990002:name:tie-a', 'item', '990002', 'name', '"Synthetic CI Tie Alpha"'::jsonb, 'normal', 'synthetic:ci_tie_alpha', 'synthetic:ci_fixture', 'ci0001', '0.0.0-ci-synthetic', '2026-12-28T00:00:00Z'),
  ('item:990002:name:tie-b', 'item', '990002', 'name', '"Synthetic CI Tie Beta"'::jsonb, 'normal', 'synthetic:ci_tie_beta', 'synthetic:ci_fixture', 'ci0001', '0.0.0-ci-synthetic', '2026-12-28T00:00:00Z'),
  ('item:990002:item_level:n1', 'item', '990002', 'item_level', '88'::jsonb, 'normal', 'synthetic:ci_client', 'synthetic:ci_fixture', 'ci0001', '0.0.0-ci-synthetic', '2026-12-28T00:00:00Z'),
  ('item:990002:sell_price:n1', 'item', '990002', 'sell_price', '456'::jsonb, 'normal', 'synthetic:ci_client', 'synthetic:ci_fixture', 'ci0001', '0.0.0-ci-synthetic', '2026-12-28T00:00:00Z'),

  -- zone 990101: deprecated loses to normal on name
  ('zone:990101:name:dep1', 'zone', '990101', 'name', '"Synthetic CI Deprecated Vale"'::jsonb, 'deprecated', 'synthetic:ci_deprecated', 'synthetic:ci_fixture', 'ci0001', '0.0.0-ci-synthetic', '2026-12-28T00:00:00Z'),
  ('zone:990101:name:norm1', 'zone', '990101', 'name', '"Synthetic CI Normal Vale"'::jsonb, 'normal', 'synthetic:ci_zone_normal', 'synthetic:ci_fixture', 'ci0001', '0.0.0-ci-synthetic', '2026-12-28T00:00:00Z'),
  ('zone:990101:uimap_id:n1', 'zone', '990101', 'uimap_id', '900101'::jsonb, 'normal', 'synthetic:ci_zone_client', 'synthetic:ci_fixture', 'ci0001', '0.0.0-ci-synthetic', '2026-12-28T00:00:00Z'),
  ('zone:990101:uimap_name:n1', 'zone', '990101', 'uimap_name', '"Synthetic CI Vale Map"'::jsonb, 'normal', 'synthetic:ci_zone_client', 'synthetic:ci_fixture', 'ci0001', '0.0.0-ci-synthetic', '2026-12-28T00:00:00Z'),

  -- zone 990102: single-statement clean mapping fields
  ('zone:990102:name:n1', 'zone', '990102', 'name', '"Synthetic CI Second Vale"'::jsonb, 'normal', 'synthetic:ci_zone_extra', 'synthetic:ci_fixture', 'ci0001', '0.0.0-ci-synthetic', '2026-12-28T00:00:00Z'),
  ('zone:990102:uimap_id:n1', 'zone', '990102', 'uimap_id', '900102'::jsonb, 'normal', 'synthetic:ci_zone_client', 'synthetic:ci_fixture', 'ci0001', '0.0.0-ci-synthetic', '2026-12-28T00:00:00Z'),
  ('zone:990102:uimap_name:n1', 'zone', '990102', 'uimap_name', '"Synthetic CI Second Map"'::jsonb, 'normal', 'synthetic:ci_zone_client', 'synthetic:ci_fixture', 'ci0001', '0.0.0-ci-synthetic', '2026-12-28T00:00:00Z')
ON CONFLICT (guid) DO NOTHING;
