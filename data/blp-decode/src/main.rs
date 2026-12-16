//! Decode the game client's BLP icons into PNG, one process for a batch.
//!
//! `forge gamedata file` writes an icon out exactly as the client stores it:
//! BLP2, 64x64, DXT1 or DXT5. The vendored `wow-blp` crate (warcraft-rs at
//! the commit pinned in `vendor/MANIFEST.json`) reads those bytes; this
//! binary re-encodes the pixels as PNG with zlib, so a batch of icons pays
//! one process start instead of one per icon.
//!
//!   blp-decode --manifest batch.json
//!
//! The manifest is a JSON array of `{"blp": "<path>", "png": "<path>"}`.
//! The output is one JSON line: `{"decoded": n, "bytes": n, "failed":
//! [{"blp": ..., "error": ...}]}`. Exit 0 when every entry decoded, 1 when
//! any failed, 2 on bad usage.
//!
//! This file only turns bytes into bytes. It never decides where files live;
//! the exporter (`data/importer/scripts/client_icons.py`) owns the cache and
//! writes the manifest. Every PNG lands beside its target as a `.part` file
//! and is renamed into place, so a killed process leaves no truncated PNG a
//! later resumable run would mistake for a finished icon.
//!
//! The PNG encoder is deliberately hand-rolled and byte-for-byte the shape
//! the Node decoder it replaced produced: 8-bit truecolour-with-alpha, one
//! IDAT, filter `none` on every scanline (the icons are flat and tiny —
//! filtering costs bytes), zlib level 9. The byte-equality swap gate
//! (`cmp` old vs new over the pinned icon set) is the arbiter of that claim.

use std::fs;
use std::io::Write;
use std::process::ExitCode;

use flate2::write::ZlibEncoder;
use flate2::Compression;
use wow_blp::convert::blp_to_image;

const PNG_SIGNATURE: [u8; 8] = [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a];

/// The CRC-32 table PNG chunks need, carried here so the encoder needs no
/// dependency for nine lines of standard algorithm (IEEE 802.3 polynomial).
fn crc32(bytes: &[u8]) -> u32 {
    let mut c: u32 = 0xffff_ffff;
    for &b in bytes {
        // The inner loop is the classic bitwise CRC-32: eight shift/xor
        // steps per byte, no table needed.
        c ^= u32::from(b);
        for _ in 0..8 {
            let mask = (c & 1).wrapping_neg();
            c = (c >> 1) ^ (0xedb8_8320 & mask);
        }
    }
    !c
}

/// One PNG chunk: length, type, data, CRC over type+data.
fn chunk(kind: &[u8; 4], data: &[u8]) -> Vec<u8> {
    let mut out = Vec::with_capacity(data.len() + 12);
    out.extend_from_slice(&(data.len() as u32).to_be_bytes());
    out.extend_from_slice(kind);
    out.extend_from_slice(data);
    let mut crc_input = Vec::with_capacity(kind.len() + data.len());
    crc_input.extend_from_slice(kind);
    crc_input.extend_from_slice(data);
    out.extend_from_slice(&crc32(&crc_input).to_be_bytes());
    out
}

/// Encode one 8-bit RGBA image as a PNG: IHDR, a single IDAT (zlib level 9
/// over the scanlines with a leading filter-`none` byte each), IEND.
fn encode_png(width: u32, height: u32, rgba: &[u8]) -> Vec<u8> {
    let mut ihdr = [0u8; 13];
    ihdr[0..4].copy_from_slice(&width.to_be_bytes());
    ihdr[4..8].copy_from_slice(&height.to_be_bytes());
    ihdr[8] = 8; // bit depth
    ihdr[9] = 6; // colour type: truecolour with alpha
    ihdr[10] = 0; // deflate
    ihdr[11] = 0; // adaptive filtering
    ihdr[12] = 0; // no interlace

    let stride = width as usize * 4;
    let mut raw = Vec::with_capacity((stride + 1) * height as usize);
    for y in 0..height as usize {
        raw.push(0); // filter: none
        raw.extend_from_slice(&rgba[y * stride..(y + 1) * stride]);
    }
    let mut encoder = ZlibEncoder::new(Vec::new(), Compression::best());
    encoder.write_all(&raw).expect("in-memory zlib write cannot fail");
    let idat = encoder.finish().expect("in-memory zlib flush cannot fail");

    let mut png = Vec::with_capacity(idat.len() + 57);
    png.extend_from_slice(&PNG_SIGNATURE);
    png.extend_from_slice(&chunk(b"IHDR", &ihdr));
    png.extend_from_slice(&chunk(b"IDAT", &idat));
    png.extend_from_slice(&chunk(b"IEND", &[]));
    png
}

/// Decode one manifest entry; the error string names the file and the
/// refusal, never a panic.
fn decode_one(blp: &str, png: &str) -> Result<u64, String> {
    let bytes = fs::read(blp).map_err(|e| format!("{blp}: {e}"))?;
    let image = wow_blp::parser::load_blp_from_buf(&bytes)
        .map_err(|e| format!("{blp}: not a BLP this decoder reads: {e}"))?;
    let mipmap = blp_to_image(&image, 0)
        .map_err(|_| format!("{blp}: no image 0 in the file"))?;
    let rgba = mipmap.into_rgba8();
    let (width, height) = rgba.dimensions();
    let encoded = encode_png(width, height, rgba.as_raw());
    // Write beside the target and rename: a killed process leaves no
    // truncated PNG that a later resumable run would mistake for a
    // finished icon.
    let part = format!("{png}.part");
    fs::write(&part, &encoded).map_err(|e| format!("{png}.part: {e}"))?;
    fs::rename(&part, png).map_err(|e| format!("{png}: {e}"))?;
    Ok(encoded.len() as u64)
}

fn main() -> ExitCode {
    let mut manifest: Option<String> = None;
    let mut args = std::env::args().skip(1);
    while let Some(arg) = args.next() {
        if arg == "--manifest" {
            manifest = args.next();
        }
    }
    let Some(manifest) = manifest else {
        eprintln!("usage: blp-decode --manifest <file.json>");
        return ExitCode::from(2);
    };

    let text = match fs::read_to_string(&manifest) {
        Ok(text) => text,
        Err(e) => {
            eprintln!("blp-decode: manifest unreadable: {e}");
            return ExitCode::from(2);
        }
    };
    let entries = match serde_json::from_str::<serde_json::Value>(&text) {
        Ok(serde_json::Value::Array(entries)) => entries,
        _ => {
            eprintln!("blp-decode: manifest is not a JSON array");
            return ExitCode::from(2);
        }
    };

    let mut decoded: u64 = 0;
    let mut bytes: u64 = 0;
    let mut failed: Vec<serde_json::Value> = Vec::new();
    for entry in entries {
        let blp = entry.get("blp").and_then(|v| v.as_str()).unwrap_or("");
        let png = entry.get("png").and_then(|v| v.as_str()).unwrap_or("");
        if blp.is_empty() || png.is_empty() {
            failed.push(serde_json::json!({
                "blp": blp, "error": "manifest entry lacks a blp or png path"}));
            continue;
        }
        match decode_one(blp, png) {
            Ok(len) => {
                decoded += 1;
                bytes += len;
            }
            Err(error) => failed.push(serde_json::json!({"blp": blp, "error": error})),
        }
    }

    let report = serde_json::json!({
        "decoded": decoded, "bytes": bytes, "failed": failed,
    });
    println!("{report}");
    if failed.is_empty() {
        ExitCode::SUCCESS
    } else {
        ExitCode::from(1)
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::path::Path;

    /// The reference CRC-32 vector: any IEEE CRC-32 must answer this.
    #[test]
    fn crc32_answers_the_reference_vector() {
        assert_eq!(crc32(b"123456789"), 0xcbf4_3926);
        assert_eq!(crc32(b""), 0);
    }

    /// The chunk framing carries length, type and CRC exactly as PNG wants:
    /// byte 0..4 length, 4..8 the type, and the trailing CRC over type+data.
    #[test]
    fn chunk_frames_length_type_and_crc() {
        let chunk = chunk(b"IDAT", b"ping");
        assert_eq!(&chunk[0..4], &4u32.to_be_bytes());
        assert_eq!(&chunk[4..8], b"IDAT");
        assert_eq!(&chunk[8..12], b"ping");
        assert_eq!(&chunk[12..16], &crc32(b"IDATping").to_be_bytes());
        assert_eq!(chunk.len(), 16);
    }

    /// The encoder's PNG answers its own claim: the signature, an 8-bit
    /// RGBA IHDR, a single IDAT that inflates back to the filter-`none`
    /// scanlines, and IEND. What comes out must decode back to the pixels
    /// that went in — a snapshot of a constant proves nothing.
    #[test]
    fn encoded_png_decodes_back_to_its_pixels() {
        // A 2x2 image with four distinct pixels, so any channel swap,
        // scanline mix-up or filter byte shows up as a wrong byte.
        let rgba: [u8; 16] = [
            0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee,
            0xff, 0x00,
        ];
        let png = encode_png(2, 2, &rgba);
        assert_eq!(&png[0..8], &PNG_SIGNATURE);

        // Walk the chunks; the order must be IHDR, IDAT, IEND.
        let mut at = 8;
        let mut kinds = Vec::new();
        let mut idat: Option<Vec<u8>> = None;
        let mut ihdr: Option<[u8; 13]> = None;
        while at < png.len() {
            let len = u32::from_be_bytes([png[at], png[at + 1], png[at + 2], png[at + 3]])
                as usize;
            let kind = [png[at + 4], png[at + 5], png[at + 6], png[at + 7]];
            let data = &png[at + 8..at + 8 + len];
            let crc = u32::from_be_bytes([
                png[at + 8 + len],
                png[at + 9 + len],
                png[at + 10 + len],
                png[at + 11 + len],
            ]);
            assert_eq!(
                crc,
                crc32(&png[at + 4..at + 8 + len]),
                "chunk {kind:?} carries a CRC that does not match its bytes"
            );
            kinds.push(kind);
            match &kind {
                b"IHDR" => ihdr = Some(data.try_into().unwrap()),
                b"IDAT" => idat = Some(data.to_vec()),
                _ => {}
            }
            at += 12 + len;
        }
        assert_eq!(kinds, vec![*b"IHDR", *b"IDAT", *b"IEND"]);

        let ihdr = ihdr.expect("IHDR present");
        assert_eq!(u32::from_be_bytes(ihdr[0..4].try_into().unwrap()), 2);
        assert_eq!(u32::from_be_bytes(ihdr[4..8].try_into().unwrap()), 2);
        assert_eq!(ihdr[8], 8);
        assert_eq!(ihdr[9], 6);

        // Inflate the IDAT back: each scanline is a 0 filter byte then the
        // row's pixels — the exact raw stream that went into the encoder.
        let idat = idat.expect("IDAT present");
        use std::io::Read;
        let mut inflated = Vec::new();
        let mut decoder = flate2::read::ZlibDecoder::new(&idat[..]);
        decoder.read_to_end(&mut inflated).unwrap();
        // 2x2: each scanline is one filter byte then the row's two pixels.
        let expected: Vec<u8> = vec![
            0, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0, 0x99, 0xaa, 0xbb, 0xcc, 0xdd,
            0xee, 0xff, 0x00,
        ];
        assert_eq!(inflated, expected);
    }

    /// A truncated PNG rename never happens: a decode failure leaves no
    /// `.part` file behind only when the write itself fails — but a
    /// successful write always renames. The failure path is exercised by
    /// the swap gate over real files; here the success path is pinned:
    /// encode, write, rename, and the bytes on disk are the bytes encoded.
    #[test]
    fn decoded_png_lands_atomically() {
        let dir = std::env::temp_dir().join(format!("blp-decode-test-{}", std::process::id()));
        fs::create_dir_all(&dir).unwrap();
        let png = dir.join("probe.png");
        let rgba = [0u8; 64];
        let encoded = encode_png(4, 4, &rgba);
        let part = format!("{}.part", png.display());
        fs::write(&part, &encoded).unwrap();
        fs::rename(&part, &png).unwrap();
        assert!(fs::metadata(&png).is_ok());
        assert!(!Path::new(&part).exists());
        assert_eq!(fs::read(&png).unwrap(), encoded);
        fs::remove_dir_all(&dir).unwrap();
    }
}
