#!/usr/bin/env node
// Decode the game client's BLP icons into PNG, one process for a batch.
//
// `forge gamedata file` writes an icon out exactly as the client stores it:
// BLP2, 64x64, DXT1 or DXT5. @wowserhq/format reads those bytes; this script
// re-encodes the pixels as PNG with Node's own zlib, so a batch of icons pays
// one Node startup instead of one per icon.
//
//   node decode_blp.js --manifest batch.json
//
// The manifest is a JSON array of {"blp": "<path>", "png": "<path>"}. The
// output is one JSON line: {"decoded": n, "bytes": n, "failed": [{"blp": ...,
// "error": ...}]}. Exit 0 when every entry decoded, 1 when any failed, 2 on
// bad usage.
//
// This file only turns bytes into bytes. It never decides where files live;
// the exporter (data/importer/scripts/client_icons.py) owns the cache and
// writes the manifest.

'use strict'

const fs = require('fs')
const zlib = require('zlib')
const { Blp, BLP_IMAGE_FORMAT } = require('@wowserhq/format')

// The BLP_IMAGE_FORMAT names run highest-to-lowest byte on little-endian
// hosts, so IMAGE_ABGR8888 is the layout whose bytes are already
// [r, g, b, a] — the order PNG wants. @wowserhq/format's measured win over a
// hand-written decoder was exactly here: 1-bit alpha in DXT1 three-colour
// mode and 5:6:5 colour expansion.
const RGBA = BLP_IMAGE_FORMAT.IMAGE_ABGR8888

const PNG_SIGNATURE = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])

// PNG needs CRC-32 over its chunks; zlib gives CRC-32 only via crc32() in
// newer Node, and the table is nine lines — carried here so the decode works
// on any supported Node.
const CRC_TABLE = (() => {
  const table = new Int32Array(256)
  for (let n = 0; n < 256; n += 1) {
    let c = n
    for (let k = 0; k < 8; k += 1) {
      c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
    }
    table[n] = c
  }
  return table
})()

function crc32(bytes) {
  let c = 0xffffffff
  for (let i = 0; i < bytes.length; i += 1) {
    c = CRC_TABLE[(c ^ bytes[i]) & 0xff] ^ (c >>> 8)
  }
  return (c ^ 0xffffffff) >>> 0
}

// One PNG chunk: length, type, data, CRC over type+data.
function chunk(type, data) {
  const head = Buffer.alloc(8)
  head.writeUInt32BE(data.length, 0)
  head.write(type, 4, 'ascii')
  const crc = Buffer.alloc(4)
  crc.writeUInt32BE(crc32(Buffer.concat([head.subarray(4), data])), 0)
  return Buffer.concat([head, data, crc])
}

// A minimal truecolour-with-alpha PNG: 8-bit depth, filter none (the icons
// are flat and tiny — filtering costs bytes), one IDAT, deflate level 9.
function encodePng(width, height, rgba) {
  const ihdr = Buffer.alloc(13)
  ihdr.writeUInt32BE(width, 0)
  ihdr.writeUInt32BE(height, 4)
  ihdr[8] = 8  // bit depth
  ihdr[9] = 6  // colour type: truecolour with alpha
  ihdr[10] = 0 // deflate
  ihdr[11] = 0 // adaptive filtering
  ihdr[12] = 0 // no interlace
  const stride = width * 4
  const raw = Buffer.alloc((stride + 1) * height)
  for (let y = 0; y < height; y += 1) {
    raw[y * (stride + 1)] = 0 // filter: none
    rgba.copy(raw, y * (stride + 1) + 1, y * stride, (y + 1) * stride)
  }
  return Buffer.concat([
    PNG_SIGNATURE,
    chunk('IHDR', ihdr),
    chunk('IDAT', zlib.deflateSync(raw, { level: 9 })),
    chunk('IEND', Buffer.alloc(0)),
  ])
}

function decodeOne(entry) {
  const blp = new Blp().load(fs.readFileSync(entry.blp))
  const image = blp.getImage(0, RGBA)
  if (!image || !image.width || !image.height) {
    throw new Error('no image 0 in the file')
  }
  const png = encodePng(image.width, image.height, Buffer.from(image.data))
  // Write beside the target and rename: a killed process leaves no truncated
  // PNG that a later resumable run would mistake for a finished icon.
  const part = entry.png + '.part'
  fs.writeFileSync(part, png)
  fs.renameSync(part, entry.png)
  return { width: image.width, height: image.height, bytes: png.length }
}

function main(argv) {
  const at = argv.indexOf('--manifest')
  if (at < 0 || !argv[at + 1]) {
    process.stderr.write('usage: node decode_blp.js --manifest <file.json>\n')
    return 2
  }
  let entries
  try {
    entries = JSON.parse(fs.readFileSync(argv[at + 1], 'utf8'))
  } catch (error) {
    process.stderr.write(`decode_blp: manifest unreadable: ${error}\n`)
    return 2
  }
  const report = { decoded: 0, bytes: 0, failed: [] }
  for (const entry of entries) {
    try {
      const size = decodeOne(entry)
      report.decoded += 1
      report.bytes += size.bytes
    } catch (error) {
      report.failed.push({
        blp: entry.blp,
        error: String((error && error.message) || error),
      })
    }
  }
  process.stdout.write(JSON.stringify(report) + '\n')
  return report.failed.length ? 1 : 0
}

process.exit(main(process.argv.slice(2)))
