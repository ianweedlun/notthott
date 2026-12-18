#!/usr/bin/env node
/* render_batch.js — many busts out of one process, grouped so each model is
 * parsed once.
 *
 *   node render_batch.js --manifest jobs.json
 *   jobs: [{"m2": path, "skin": path, "surfaces": {...}, "geosets": [...],
 *           "out": path, "size": 640, "yaw": -14, "pitch": 5, "camera": whole}, ...]
 *   prints {"rendered": n, "failed": [...], "drawn": {...}, "receipts": {...}}
 *
 * The receipts carry each job's camera, triangle count, bound surface count and
 * the texture slots it sampled with nothing bound; a caller that must not ship
 * an untextured object (the asset-render bake) reads `untextured` and refuses.
 *
 * The caller (avatar_look.py) owns extraction and cache; this file turns a job
 * into PNG bytes and never invents a destination. One node process is what
 * keeps a two-character run near the spike's 4.6 s cold: the 30 MB M2 and the
 * renderer are paid for once per model, not once per bust.
 */
'use strict';

const fs = require('fs');
const { loadModel, draw } = require('./render_bust.js');

const manifestAt = process.argv.indexOf('--manifest');
if (manifestAt < 0) {
  console.error('--manifest is required');
  process.exit(2);
}
const jobs = JSON.parse(fs.readFileSync(process.argv[manifestAt + 1], 'utf8'));

let model = null, modelKey = null;
let rendered = 0;
const failures = [];
const drawn = {};
const receipts = {};

for (const job of jobs) {
  try {
    const key = `${job.m2}\u0000${job.skin}`;
    if (key !== modelKey) {
      model = loadModel(job.m2, job.skin);
      modelKey = key;
    }
    const out = draw(job, model);
    fs.writeFileSync(job.out, out.png);
    drawn[job.out] = out.drawn;
    receipts[job.out] = {
      camera: out.camera, tris: out.tris, surfaces: out.surfaces,
      untextured: out.untextured,
    };
    rendered += 1;
  } catch (err) {
    failures.push({ out: job.out, error: String((err && err.message) || err) });
  }
}

console.log(JSON.stringify({ rendered, failed: failures, drawn, receipts }));
if (failures.length) process.exitCode = 1;
