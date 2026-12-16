// The join logic, exercised against a rendered /craft-index.json and a
// character projection shaped like the page's storage. Plain node asserts,
// no framework: a failure names the rule that broke.
//
//   node testing/craft_join.test.js <craft-index.json> <character.json>
//
// Scenarios: craftable, missing reagent, skill short, no recipes block,
// no KB match, ambiguous output, unknown reagent need. Every expectation
// is derived from the index/character on the command line, never from a
// baked copy of the fixture.
'use strict';

const assert = require('assert');
const fs = require('fs');
const craft = require('../site/render/src/character-craft.js');

const indexPath = process.argv[2];
const charPath = process.argv[3];
if (!indexPath || !charPath) {
  console.error('usage: craft_join.test.js <craft-index.json> <character.json>');
  process.exit(2);
}
const index = JSON.parse(fs.readFileSync(indexPath, 'utf8'));
const character = JSON.parse(fs.readFileSync(charPath, 'utf8'));

// The fixture character carries the profession name; the page resolves
// ids through /professions.json. The test builds that map from the
// character's own names so the fixture stays one file.
const professions = {};
(character.professions || []).forEach(function (prof) {
  if (prof.name) professions[String(prof.id)] = prof.name;
});

function rowFor(character) {
  const result = craft.compute(character, index, professions);
  assert.strictEqual(result.characterGaps.length, 0,
    'unexpected character gaps: ' + result.characterGaps.join('; '));
  assert.strictEqual(result.professions.length, 1, 'expected one profession row');
  return result.professions[0].recipes[0];
}

const base = JSON.parse(JSON.stringify(character));
base.professions[0].name = 'Cooking';
base.recipes.Cooking.name = 'Cooking';

// 1. craftable: all needs met, skill enough, output priced from KB and market.
let row = rowFor(base);
assert.strictEqual(row.matched, true, 'fixture recipe should match the KB by output id');
assert.strictEqual(row.ambiguous, false, 'fixture output should not be ambiguous');
assert.strictEqual(row.skillOk, true, 'fixture rank 300 should clear required skill');
assert.strictEqual(row.canMake, true, 'fixture reagents should be sufficient');
assert.deepStrictEqual(row.missing, [], 'fixture should have no missing reagent');
assert.strictEqual(row.output.value_copper, 12345, 'output vendor sell price should come from the KB');
assert.ok(row.output.market && row.output.market.listings === 2,
  'output market listings should come from the snapshot');
assert.strictEqual(row.output.market.lowest_ask, 9999,
  'output lowest ask should be the snapshot minimum');

// 2. missing reagent: one short, named, not craftable.
const short = JSON.parse(JSON.stringify(base));
short.recipes.Cooking.recipes[0].reagents[0].have = 1;
row = rowFor(short);
assert.strictEqual(row.canMake, false, 'a short reagent must make the recipe uncraftable');
assert.deepStrictEqual(row.missing, ['Example Item'],
  'the missing reagent should be named');

// 3. skill short: reagents are enough, but the rank is not.
const skill = JSON.parse(JSON.stringify(base));
skill.professions[0].rank = 50;
row = rowFor(skill);
assert.strictEqual(row.skillOk, false, 'rank 50 should be short of required 85');
assert.strictEqual(row.canMake, true, 'reagent sufficiency is independent of skill');
assert.ok(craft.renderHtml(craft.compute(skill, index, professions), skill, index)
  .indexOf('skill short') >= 0,
  'the rendered badge should name the skill shortage');

// 4. no recipes block: a named gap, not an empty list.
const noRecipes = JSON.parse(JSON.stringify(base));
noRecipes.recipes = null;
const noRecipesResult = craft.compute(noRecipes, index, professions);
assert.strictEqual(noRecipesResult.characterGaps.length, 1,
  'no recipes block should produce one gap');
assert.ok(/no recipes window section/.test(noRecipesResult.characterGaps[0]),
  'the gap should name the next step (open the window and capture again)');

// 5. no KB match: named gap, still priced from what the index knows.
const ghost = JSON.parse(JSON.stringify(base));
ghost.recipes.Cooking.recipes[0].itemId = 4242;
ghost.recipes.Cooking.recipes[0].name = 'Ghost Output';
row = rowFor(ghost);
assert.strictEqual(row.matched, false, 'an unknown output should not match a KB recipe');
assert.ok(row.gaps.some(function (gap) { return /KB has no recipe/.test(gap); }),
  'the gap should say the KB has no recipe for this output');

// 6. ambiguous output: refuse by name, never guess.
const ambiguousIndex = JSON.parse(JSON.stringify(index));
ambiguousIndex.recipes.push(Object.assign({}, ambiguousIndex.recipes[0], { spell_id: 99999 }));
const ambiguousResult = craft.compute(base, ambiguousIndex, professions);
const ambiguousRow = ambiguousResult.professions[0].recipes[0];
assert.strictEqual(ambiguousRow.ambiguous, true,
  'duplicate outputs should be refused as ambiguous');
assert.ok(ambiguousRow.gaps.some(function (gap) { return /ambiguous/.test(gap); }),
  'the ambiguity should be named');

// 7. unknown reagent need: null, never zero — and the KB figures ride
//    through so the page shows them as information, not a bare absence.
const unknownNeed = JSON.parse(JSON.stringify(base));
unknownNeed.recipes.Cooking.recipes[0].reagents[0].need = null;
unknownNeed.recipes.Cooking.recipes[0].reagents[0].have = null;
row = rowFor(unknownNeed);
assert.strictEqual(row.canMake, null,
  'an uncaptured need/have must not be read as sufficient');
assert.strictEqual(row.reagents[0].need, null, 'the dump need must stay null');
assert.strictEqual(row.reagents[0].kb_need, 2,
  'the KB need should ride through the reagent row');
assert.strictEqual(row.reagents[0].kb_have, 5,
  'the KB have should ride through the reagent row');
const unknownNeedHtml = craft.renderHtml(
  craft.compute(unknownNeed, index, professions), unknownNeed, index);
assert.ok(unknownNeedHtml.indexOf('need not captured (KB needs 2; you have 5)') >= 0,
  'the page should render the KB figures, not a bare “need not captured”');
assert.ok(unknownNeedHtml.indexOf('data-origin="visitor" data-field="reagent"') >= 0,
  'visitor reagent spans should carry data-origin="visitor"');

console.log('CRAFT_JOIN_TEST OK: craftable, missing, skill, no-recipes, no-match, ambiguous, unknown-need');