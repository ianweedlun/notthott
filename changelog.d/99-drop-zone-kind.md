### Added

- **Drop and vendor zones print with their kind (card t_e6b15daf, the zone
  half of #99's flip reader).** `item_sources.zone` is a raw string, and the
  word Zone drew a raid ("Molten Core") exactly as it drew an outdoor area
  ("Silithus"). `wow-site/search.py` now carries a producer-side resolver:
  each drop and vendor row's zone is classified against the client's own
  tables — `db2_maps.instance_type` first, `r_zones` second — and attached to
  the document as `zone_kind` before any renderer sees it. A group holding an
  instanced zone carries a Zone kind column (the way a quest group carries its
  Category column), a one-row vendor sentence marks the kind inline, a
  continent zone keeps its bare cell under Zone, and a zone neither table
  names stays unclassified rather than guessed. The flip goldens byte-identical
  is the proof the label draws nothing where the data said continent; the
  gate's `drop-zone-kind` case plants one continent and one raid zone in a
  throwaway fixture copy, and `--self-test`'s `drop-zone-kind canary` blinds
  the resolver and requires the case red.
