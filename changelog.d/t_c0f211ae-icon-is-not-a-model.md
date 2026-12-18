# An icon is a texture, not a model — the absence rule no longer flags icon-only pages

The 18:15 deploy tick refused on item 38: the page carried a client-tier icon fdid 135009 and the old "The client records no model" sentence, and `render-absence-client-lie` treated the icon as model evidence. The bake report says the opposite and is right: display 6048 carries no ModelResourcesID_0, so item 38 has no world model. The icon is a texture; the sentence is honest.

`render-absence-client-lie` now fires only on real model/appearance evidence — a World DB "Display ids" row, a stamped appearance/display id, or a ModelResourcesID_0 row/attribute — not on a bare icon fdid. The rule's docstring and the helper name say so.

Self-tests: a ModelResourcesID_0 row plus the client sentence still refuses by name; an icon-only page with the same sentence stays green (the false positive); the #694 npc "Display ids" plant still refuses. `page_gate.py --self-test` is green at 109 plants.