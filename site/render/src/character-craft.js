// What can I make? The visitor page's join: the addon's recipes window
// section (what the character knows and what the window showed it
// holding) against the build-time /craft-index.json (KB recipes, KB
// vendor sell prices, and the pinned commodity lowest asks).
//
// Pure logic in `compute` / `renderHtml`; the browser glue is `refresh`.
// No clock, no random, no network writes: the only fetches are GETs for
// the two static indexes, and every rendered number carries the source
// and age it came from.
(function (root, factory) {
  var api = factory();
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  if (root) root.NotthottCraft = api;
})(typeof globalThis !== 'undefined' ? globalThis : this, function () {
  'use strict';

  var INDEX_URL = '/craft-index.json';
  var PROFESSIONS_URL = '/professions.json';

  function norm(value) {
    return String(value === undefined || value === null ? '' : value)
      .trim().toLowerCase();
  }

  function money(copper) {
    if (copper === null || copper === undefined || !isFinite(copper)) return null;
    var sign = copper < 0 ? '-' : '';
    copper = Math.abs(copper);
    var g = Math.floor(copper / 10000);
    var s = Math.floor((copper % 10000) / 100);
    var c = copper % 100;
    return sign + g + 'g ' + s + 's ' + c + 'c';
  }

  function esc(value) {
    return String(value === undefined || value === null ? ''
      : value).replace(/&/g, '&amp;').replace(/</g, '&lt;')
      .replace(/>/g, '&gt;').replace(/"/g, '&quot;');
  }

  function isPresent(value) {
    return value !== null && value !== undefined && value !== 'unreadable';
  }

  // The index's item lookup: by id first, then by name (the dump's
  // classic recipes carry reagent names without ids). A name that maps
  // to more than one item is ambiguous, not a guess.
  function itemById(index, id) {
    if (id === null || id === undefined) return null;
    return index.items[String(id)] || null;
  }

  function itemByName(index, name) {
    var needle = norm(name);
    if (!needle) return null;
    var matches = [];
    Object.keys(index.items).forEach(function (key) {
      var item = index.items[key];
      if (norm(item.name) === needle) matches.push(item);
    });
    return matches.length === 1 ? matches[0] : (matches.length > 1 ? { ambiguous: matches } : null);
  }

  function lookupItem(index, id, name) {
    var byId = itemById(index, id);
    if (byId) return byId;
    return itemByName(index, name);
  }

  function valueOf(item, count) {
    if (!item || item.ambiguous) return null;
    if (item.sell_price_copper === null || item.sell_price_copper === undefined) return null;
    if (count === null || count === undefined) return null;
    return item.sell_price_copper * count;
  }

  function marketOf(item, count) {
    if (!item || item.ambiguous || !item.market) return null;
    if (count === null || count === undefined) return null;
    return {
      listings: item.market.listings,
      lowest_ask: item.market.lowest_ask * count
    };
  }

  // The dump's reagent need/have are the window's own numbers; the KB
  // recipe's counts are the recipe's requirements. Prefer the dump when
  // it carries both, fall back to the KB count against the bags, and
  // never collapse "not captured" into zero.
  function bagCounts(character) {
    var byId = {};
    var bags = character.bags;
    if (!Array.isArray(bags)) return byId;
    bags.forEach(function (bag) {
      if (!bag || !Array.isArray(bag.items)) return;
      bag.items.forEach(function (item) {
        if (!item || item.id === null || item.id === undefined) return;
        var count = item.count === null || item.count === undefined ? 1 : item.count;
        byId[item.id] = (byId[item.id] || 0) + count;
      });
    });
    return byId;
  }

  function reagentState(dumpReagent, kbReagent, bags) {
    var need = dumpReagent && isPresent(dumpReagent.need) ? dumpReagent.need : null;
    var have = dumpReagent && isPresent(dumpReagent.have) ? dumpReagent.have : null;
    var source = 'visitor';
    var kbNeed = null;
    var kbHave = null;
    if (need === null || have === null) {
      // The window did not capture both numbers. Do not substitute the KB
      // requirement and call the recipe craftable: the character's own
      // capture is what answers "can I make this". The KB figures stay on
      // the page as information, never as the verdict.
      if (kbReagent && kbReagent.count !== null && kbReagent.count !== undefined) {
        kbNeed = kbReagent.count;
        var id = dumpReagent && dumpReagent.id !== null && dumpReagent.id !== undefined
          ? dumpReagent.id : (kbReagent && kbReagent.item_id);
        kbHave = id === null || id === undefined ? null : (bags[id] || 0);
      }
      return { need: null, have: null, short: null, source: source, missing: null,
        kb_need: kbNeed, kb_have: kbHave };
    }
    return {
      need: need,
      have: have,
      short: have < need,
      source: source,
      missing: have < need ? need - have : 0
    };
  }

  function finalize(base) {
        base.missing = base.reagents
          .filter(function (reagent) { return reagent.short === true; })
          .map(function (reagent) { return reagent.name; });
        if (base.reagents.some(function (reagent) {
          return reagent.need === null || reagent.have === null;
        })) {
          base.canMake = base.missing.length > 0 ? false : null;
        } else {
          base.canMake = base.missing.length === 0;
        }
        return base;
      }

      function matchRecipe(index, dumpRecipe, professionName) {
    var outId = dumpRecipe.itemId !== undefined && dumpRecipe.itemId !== null
      ? dumpRecipe.itemId : null;
    var outName = norm(dumpRecipe.name);
    var profNorm = norm(professionName);
    var byId = [];
    var byName = [];
    index.recipes.forEach(function (recipe) {
      if (norm(recipe.profession) !== profNorm) return;
      if (outId !== null && recipe.output_item_id === outId) byId.push(recipe);
      else if (outId === null && norm(recipe.name) === outName) byName.push(recipe);
    });
    if (byId.length > 1) return { matches: byId, ambiguity: 'id' };
    if (byId.length === 1) return { matches: byId, ambiguity: null };
    if (byName.length > 1) return { matches: byName, ambiguity: 'name' };
    if (byName.length === 1) return { matches: byName, ambiguity: null };
    return { matches: [], ambiguity: null };
  }

  function compute(character, index, professions) {
    var gaps = [];
    if (!index || index.schema !== 1) {
      return { character: character && character.header ? character.header.name : null,
        professions: [], characterGaps: ['the recipe index is missing or unreadable'] };
    }
    var recipes = character ? character.recipes : undefined;
    if (recipes === undefined || recipes === null) {
      return {
        character: character && character.header ? character.header.name : null,
        professions: [],
        characterGaps: ['your export holds no recipes window section — ' +
          'open each profession window once and capture again, then re-import']
      };
    }
    if (recipes === 'unreadable') {
      return {
        character: character && character.header ? character.header.name : null,
        professions: [],
        characterGaps: ['the recipes block is captured in a shape this page does not read']
      };
    }
    var bags = bagCounts(character || {});
    var professionRows = [];
    var professionList = (character && character.professions) || [];
    professionList.forEach(function (prof) {
      var profId = prof.id;
      var profName = professions && professions[String(profId)];
      var row = {
        id: profId,
        name: profName || null,
        rank: prof.rank === undefined ? null : prof.rank,
        maxRank: prof.maxRank === undefined ? null : prof.maxRank,
        recipes: [],
        gaps: []
      };
      if (!profName) {
        row.gaps.push('the KB has no profession name for skill id ' + profId);
        professionRows.push(row);
        return;
      }
      var dumpProf = recipes[profName];
      if (!dumpProf) {
        row.gaps.push('the recipes window section holds no “' + profName +
          '” entry — open that profession window and capture again');
        professionRows.push(row);
        return;
      }
      if (dumpProf.recipes === 'unreadable' || !Array.isArray(dumpProf.recipes)) {
        row.gaps.push('the “' + profName + '” recipe list is captured in a shape this page does not read');
        professionRows.push(row);
        return;
      }
      dumpProf.recipes.forEach(function (dumpRecipe) {
        if (!dumpRecipe || typeof dumpRecipe !== 'object') {
          row.gaps.push('a recipe entry in “' + profName + '” is unreadable');
          return;
        }
        var matched = matchRecipe(index, dumpRecipe, profName);
        var base = {
          name: dumpRecipe.name,
          outputId: dumpRecipe.itemId,
          outputName: dumpRecipe.name,
          matched: false,
          ambiguous: false,
          skill: null,
          skillOk: null,
          output: null,
          reagents: [],
          canMake: null,
          missing: [],
          gaps: []
        };
        if (matched.ambiguity) {
          base.ambiguous = true;
          base.gaps.push('ambiguous: ' + matched.ambiguity +
            ' matches in the KB for this output — the export needs an id-based capture to pick one');
          row.recipes.push(base);
          return;
        }
        if (matched.matches.length === 0) {
          base.gaps.push('the KB has no recipe with this output in “' + profName + '”');
          // Still price what the dump names, if the index knows the items.
          base.output = priceOutput(index, dumpRecipe, 1);
          (dumpRecipe.reagents || []).forEach(function (reagent) {
            base.reagents.push(priceReagent(index, reagent, null, bags));
          });
          finalize(base);
          row.recipes.push(base);
          return;
        }
        var kb = matched.matches[0];
        base.matched = true;
        base.skill = kb.required_skill;
        base.skillOk = kb.required_skill === null || kb.required_skill === undefined
          ? null : (row.rank === null ? null : row.rank >= kb.required_skill);
        base.output = priceOutput(index, dumpRecipe, kb.output_count);
        var dumpReagents = Array.isArray(dumpRecipe.reagents) ? dumpRecipe.reagents : [];
        var kbReagents = Array.isArray(kb.reagents) ? kb.reagents : [];
        if (!dumpReagents.length && kbReagents.length) {
          // The window did not record per-reagent need/have; use the KB
          // requirements against the bags.
          kbReagents.forEach(function (kbReagent) {
            base.reagents.push(priceReagent(index, {
              id: kbReagent.item_id, name: kbReagent.name,
              need: null, have: null
            }, kbReagent, bags));
          });
        } else {
          dumpReagents.forEach(function (dumpReagent) {
            var kbReagent = kbReagents.filter(function (candidate) {
              if (dumpReagent.id !== null && dumpReagent.id !== undefined) {
                return candidate.item_id === dumpReagent.id;
              }
              return norm(candidate.name) === norm(dumpReagent.name);
            })[0] || null;
            base.reagents.push(priceReagent(index, dumpReagent, kbReagent, bags));
          });
        }
        finalize(base);
        if (base.skillOk === false) {
          base.gaps.push('skill short: rank ' + row.rank + ' < required ' + kb.required_skill);
        }
        if (base.reagents.some(function (reagent) { return reagent.need === null; })) {
          base.gaps.push('a reagent’s need/have is not captured');
        }
        row.recipes.push(base);
      });
      professionRows.push(row);
    });
    return {
      character: character && character.header ? character.header.name : null,
      dumpedAt: character ? character.dumpedAt : null,
      professions: professionRows,
      characterGaps: gaps
    };
  }

  function priceOutput(index, dumpRecipe, outputCount) {
    var count = outputCount === null || outputCount === undefined ? 1 : outputCount;
    var item = lookupItem(index, dumpRecipe.itemId, dumpRecipe.name);
    var value = valueOf(item, count);
    var market = marketOf(item, count);
    return {
      name: item && !item.ambiguous
      ? (item.name || dumpRecipe.name || item.name_absence)
      : dumpRecipe.name,
      id: dumpRecipe.itemId,
      count: count,
      value_copper: value,
      market: market,
      known: value !== null || market !== null
    };
  }

  function priceReagent(index, dumpReagent, kbReagent, bags) {
    var state = reagentState(dumpReagent, kbReagent, bags);
    var item = lookupItem(index, dumpReagent.id, dumpReagent.name);
    return {
      name: dumpReagent.name
        || (item && (item.name || item.name_absence))
        || (dumpReagent.id !== null && dumpReagent.id !== undefined ? 'item ' + dumpReagent.id : null),
      id: dumpReagent.id,
      need: state.need,
      have: state.have,
      short: state.short,
      missing: state.missing,
      source: state.source,
      kb_need: state.kb_need,
      kb_have: state.kb_have,
      value_copper: valueOf(item, state.need),
      market: marketOf(item, state.need),
      known: state.need !== null && (valueOf(item, state.need) !== null || marketOf(item, state.need) !== null)
    };
  }

  function badge(row) {
    if (row.ambiguous) return 'ambiguous';
    if (row.skillOk === false) return 'skill short';
    if (row.canMake === false) return 'missing reagents';
    if (row.canMake === true) return 'craftable now';
    return 'unknown';
  }

  function renderHtml(result, character, index) {
    var name = result.character || 'this character';
    var out = '<h2 id="what-can-i-make">What can I make?</h2>';
    if (result.characterGaps && result.characterGaps.length > 0) {
      out += '<p class="absent-note">' + esc(result.characterGaps.join(' ')) + '</p>';
      return out;
    }
    if (!result.professions.length) {
      out += '<p class="absent-note">This character has no learned professions in the export.</p>';
      return out;
    }
    if (!index || index.market === null) {
      out += '<p class="warn">The build carries no pinned commodity snapshot, so ' +
        'market asks are not shown; vendor prices still name their source.</p>';
    }
    result.professions.forEach(function (prof) {
      out += '<h3>' + esc(prof.name || 'profession ' + prof.id) + '</h3>';
      out += '<p class="origin-note" data-origin="visitor" data-captured-at="' +
        esc(character && character.dumpedAt ? new Date(character.dumpedAt * 1000).toISOString() : '') + '">rank ' +
        (prof.rank === null ? 'not captured' : prof.rank) +
        (prof.maxRank === null ? '' : ' / ' + prof.maxRank) + '</p>';
      if (prof.gaps.length > 0) {
        out += '<ul class="gaps">' + prof.gaps.map(function (gap) {
          return '<li class="absent">' + esc(gap) + '</li>';
        }).join('') + '</ul>';
      }
      if (!prof.recipes.length) {
        if (prof.gaps.length === 0) {
          out += '<p class="absent">No recipes captured for this profession.</p>';
        }
        return;
      }
      out += '<table><thead><tr><th scope="col">Recipe</th><th scope="col">Skill</th>' +
        '<th scope="col">Status</th><th scope="col">Reagents</th>' +
        '<th scope="col">Output</th><th scope="col">Vendor sell</th>' +
        '<th scope="col">Commodity lowest ask</th></tr></thead><tbody>';
      prof.recipes.forEach(function (row) {
        out += '<tr>';
        out += '<th scope="row">' + esc(row.name || 'unnamed recipe') + '</th>';
        var skillText;
        if (row.skill === null) {
          skillText = 'not captured';
        } else if (row.skillOk === null) {
          skillText = 'rank ' + (prof.rank === null ? 'unknown' : prof.rank) +
            ' / required ' + row.skill;
        } else if (row.skillOk) {
          skillText = 'rank ' + prof.rank + ' ≥ required ' + row.skill;
        } else {
          skillText = 'rank ' + prof.rank + ' < required ' + row.skill;
        }
        out += '<td>' + esc(skillText) + '</td>';
        out += '<td><span class="badge badge--' + esc(badge(row)) + '">' +
          esc(badge(row)) + '</span></td>';
        out += '<td>' + reagentCells(row) + '</td>';
        out += '<td>' + outputCell(row) + '</td>';
        out += '<td>' + valueCell(row.output ? row.output.value_copper : null,
          row.output && row.output.market ? row.output.market : null,
          'KB sell price', index.build) + '</td>';
        out += '<td>' + marketCell(row.output ? row.output.market : null, index) + '</td>';
        if (row.gaps.length > 0) {
          out += '</tr><tr><td colspan="7" class="gaps">' + row.gaps.map(esc).join(' ') + '</td></tr>';
        } else {
          out += '</tr>';
        }
      });
      out += '</tbody></table>';
    });
    return out;
  }

  function reagentCells(row) {
    if (!row.reagents.length) return '<span class="absent">no reagent rows captured</span>';
    return row.reagents.map(function (reagent) {
      var state = reagent.need === null ? 'need not captured'
        : (reagent.have === null ? 'have not captured'
          : (reagent.short ? 'short ' + reagent.missing + '/' + reagent.need
            : reagent.have + '/' + reagent.need));
      if (reagent.need === null && reagent.kb_need !== null && reagent.kb_need !== undefined) {
        state = 'need not captured (KB needs ' + reagent.kb_need + '; you have ' +
          (reagent.kb_have === null || reagent.kb_have === undefined
            ? 'not captured' : reagent.kb_have) + ')';
      }
      var mark = reagent.short ? ' class="short"' : '';
      return '<span' + mark + ' data-origin="visitor" data-field="reagent" ' +
        'data-item="' + esc(reagent.id) + '">' +
        esc(reagent.name || ('item ' + reagent.id)) + ': ' + esc(state) + '</span>';
    }).join('<br>');
  }

  function outputCell(row) {
    if (!row.output) return '<span class="absent">output not captured</span>';
    var count = row.output.count === null ? '' : ' ×' + row.output.count;
    return esc(row.output.name || ('item ' + row.output.id)) + count;
  }

  function valueCell(copper, market, source, builtAt) {
    var parts = [];
    if (copper === null || copper === undefined) {
      parts.push('<span class="absent">no vendor sell price in the KB</span>');
    } else {
      parts.push('<span data-source="kb" data-built-at="' + esc(builtAt) +
        '" data-tier="kb">' + esc(money(copper)) + '</span>');
    }
    return parts.join('<br>');
  }

  function marketCell(market, index) {
    if (!market) return '<span class="absent">not in the pinned commodity snapshot</span>';
    var asOf = index.market && index.market.fetched_at ? index.market.fetched_at : 'unknown';
    return '<span data-source="api" data-built-at="' + esc(asOf) +
      '" data-tier="api">' + esc(money(market.lowest_ask)) + ' across ' +
      market.listings + (market.listings === 1 ? ' listing' : ' listings') +
      ' (as of ' + esc(asOf) + ')</span>';
  }

  var indexPromise = null;
  var professionsPromise = null;

  function getJSON(url) {
    return fetch(url, { method: 'GET' }).then(function (response) {
      if (!response.ok) throw new Error('status ' + response.status);
      return response.json();
    });
  }

  function loadIndex() {
    if (!indexPromise) {
      indexPromise = getJSON(INDEX_URL).catch(function (error) {
        indexPromise = null;
        throw error;
      });
    }
    return indexPromise;
  }

  function loadProfessions() {
    if (!professionsPromise) {
      professionsPromise = getJSON(PROFESSIONS_URL).catch(function () {
        professionsPromise = {};
        return {};
      });
    }
    return professionsPromise;
  }

  function refresh() {
    var box = document.getElementById('ntt-crafts');
    if (!box) return;
    var characterApi = window.NotthottCharacter;
    var state = characterApi && characterApi.state ? characterApi.state() : null;
    if (!state || !state.characters || Object.keys(state.characters).length === 0) {
      box.innerHTML = '<p class="absent-note">No character state stored. ' +
        'Import your addon dump above and this section fills in.</p>';
      return;
    }
    var character = state.characters[state.selected];
    box.setAttribute('data-character', state.selected);
    box.innerHTML = '<p class="origin-note">Loading the recipe index…</p>';
    Promise.all([loadIndex(), loadProfessions()]).then(function (pair) {
      var result = compute(character, pair[0], pair[1] || {});
      box.innerHTML = renderHtml(result, character, pair[0]);
    }).catch(function (error) {
      box.innerHTML = '<p class="absent-note">The recipe index did not load (' +
        esc(error && error.message ? error.message : String(error)) +
        '), so “what can I make” cannot be answered from this page.</p>';
    });
  }

  return {
    compute: compute,
    renderHtml: renderHtml,
    refresh: refresh,
    loadIndex: loadIndex,
    money: money,
    INDEX_URL: INDEX_URL
  };
});