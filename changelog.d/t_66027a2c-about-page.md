### Added

- The `/about/` page: Douglas's bust alone on the left — a transparent PNG
  with a baked bottom fade and a lifted, softened school-photo grade — beside
  the prose from `content/about.toml` on the right (t_66027a2c). The portrait
  is a host-local asset (`content/assets/douglas-about-portrait.png`,
  gitignored); when it is absent the page renders a named placeholder rather
  than a broken image. The build copies the portrait and the content file into
  the output, and the page links `/content/about.toml`.
- The site renderer takes `--content <about.toml>` and `--portrait <png>` and
  parses the small TOML subset the file uses (tables, basic/literal strings,
  arrays of strings), refusing anything else by file and line instead of
  guessing.
- The About entry in the site nav, and an 8,000 B size budget for `about`
  pages (`testing/size_gate.py`).