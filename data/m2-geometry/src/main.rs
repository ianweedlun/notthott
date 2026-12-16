//! Parse an avatar M2 + its SKIN into the geometry the bust renderer draws.
//!
//! `render_bust.js` needs a model's interleaved positions, normals, UVs and
//! the skin's lookup / triangle / section / batch tables so it can rasterise a
//! portrait. That parse used to be hand-rolled JavaScript (`m2parse.js`);
//! this binary routes it through the vendored warcraft-rs `wow-m2` crate.
//!
//! The crate reads both the `MD20` (legacy header) and `MD21` (chunked)
//! magics, but its `MD21` path is a stub — `parse_chunked` fills an empty
//! model and leaves a `TODO` where the chunk should be read. The avatar models
//! are `MD21` files whose first chunk carries the full legacy `MD20` structure,
//! header and all, with every offset relative to the chunk payload. So the
//! MD20 path is the crate's own legacy parsers: `M2Header::parse` for the
//! header, and `M2Vertex`/`M2Material`/`read_array` for the vertex, material
//! and combo arrays the renderer needs — reading only those sections, because
//! the crate's monolithic `parse_legacy` eagerly collects bone/particle
//! animation data that lives outside the chunk for these models. Nothing here
//! re-reads the file format by hand: this file only relabels the crate's
//! parsed structs into the JSON shape the renderer already consumed.
//!
//!   m2-geometry --m2 <model.m2> --skin <model00.skin>
//!
//! Writes one JSON object to stdout: the same `{count, pos, nrm, uv, lookup,
//! indices, sections, batches, slots, textureCount, txids, skinSlot, hairSlot,
//! eyeSlot}` the JavaScript loader returned, with `pos`/`nrm`/`uv` flattened
//! arrays. Exit 0 on success, 1 on a model this path cannot parse, 2 on bad
//! usage.
//!
//! The batch normalisation and shader filter below (substitute-simple,
//! substitute-specialized, simple-batch-shaders) is not part of the M2/SKIN
//! format — it is the render selection the former decoder applied on top of the
//! parse — so it lives here as ordinary code over the crate's parsed structs,
//! not as a second parser.

use std::io::Cursor;

use serde_json::json;
use wow_m2::chunks::material::M2Material;
use wow_m2::chunks::vertex::M2Vertex;
use wow_m2::common::read_array;
use wow_m2::header::M2Header;
use wow_m2::io_ext::ReadExt;
use wow_m2::skin::{SkinFile, SkinSubmesh, SkinBatch};

// ---------------------------------------------------------------- constants

// M2 material blend modes (the client's M2_MATERIAL_BLEND values), exactly as
// the renderer compares them.
const BLEND_OPAQUE: u16 = 0;
const BLEND_ALPHA_KEY: u16 = 1;
const BLEND_ALPHA: u16 = 2;
const BLEND_ADD: u16 = 4;
const BLEND_MOD2X: u16 = 6;

// Combiner / shader decode constants (the client's M2_TEXTURE_COMBINER and
// shader enum encodings, values not names matter).
const COMBINER_OPAQUE: u16 = 0;
const COMBINER_MOD: u16 = 1;
const COMBINER_DECAL: u16 = 2;
const COMBINER_ADD: u16 = 3;
const COMBINER_MOD2X: u16 = 4;
const COMBINER_FADE: u16 = 5;
const COMBINER_MOD2XNA: u16 = 6;
const COMBINER_ADDNA: u16 = 7;
const COMBINER_OP_MASK: u16 = 0x7;
const COMBINER_ENV_MAP: u16 = 0x8;
const COMBINER_STAGE_SHIFT: u16 = 0x4;

const COORD_ENV: u16 = 65535;
const COORD_T1: u16 = 0;
const COORD_T2: u16 = 1;

type Shader = i32;
// Vertex shaders
const VSHADER_T1: Shader = 0;
const VSHADER_T2: Shader = 1;
const VSHADER_ENV: Shader = 2;
const VSHADER_T1_T2: Shader = 3;
const VSHADER_T1_ENV: Shader = 4;
const VSHADER_ENV_T2: Shader = 5;
const VSHADER_ENV_ENV: Shader = 6;
const VSHADER_UNKNOWN: Shader = 7;
// Fragment shaders
const FSHADER_OPAQUE: Shader = 0;
const FSHADER_MOD: Shader = 1;
const FSHADER_DECAL: Shader = 2;
const FSHADER_ADD: Shader = 3;
const FSHADER_MOD2X: Shader = 4;
const FSHADER_FADE: Shader = 5;
const FSHADER_OPAQUE_OPAQUE: Shader = 6;
const FSHADER_OPAQUE_ADD: Shader = 7;
const FSHADER_OPAQUE_ADDALPHA: Shader = 8;
const FSHADER_OPAQUE_ADDALPHA_ALPHA: Shader = 9;
const FSHADER_OPAQUE_MOD2X: Shader = 10;
const FSHADER_OPAQUE_MOD2XNA: Shader = 11;
const FSHADER_OPAQUE_MOD2XNA_ALPHA: Shader = 12;
const FSHADER_OPAQUE_ADDNA: Shader = 13;
const FSHADER_OPAQUE_MOD: Shader = 14;
const FSHADER_MOD_OPAQUE: Shader = 15;
const FSHADER_MOD_MOD: Shader = 16;
const FSHADER_MOD_ADD: Shader = 17;
const FSHADER_MOD_MOD2X: Shader = 18;
const FSHADER_MOD_MOD2XNA: Shader = 19;
const FSHADER_MOD_ADDNA: Shader = 20;
const FSHADER_ADD_MOD: Shader = 21;
const FSHADER_MOD2X_MOD2X: Shader = 22;
const FSHADER_UNKNOWN: Shader = 23;

// ---------------------------------------------------------------- inputs

/// One material's render flags and blend, the two fields the shader filter and
/// the renderer read (the crate's `M2Material.flags`/`.blend_mode`).
#[derive(Clone, Copy)]
struct Material {
    flags: u16,
    blend: u16,
}

/// The model fields the batch normalisation reads — nothing else in the
/// parsed model is touched.
struct Model {
    materials: Vec<Material>,
    texture_combos: Vec<u16>,          // "textureCombos" -> lookup into textures
    texture_coord_combos: Vec<u16>,    // "textureCoordCombos"
    texture_weight_combos: Vec<u16>,   // "textureWeightCombos"
    texture_transform_combos: Vec<u16>, // "textureTransformCombos"
}

impl Model {
    // Combo lookups mirror the JavaScript loader's array indexing, which
    // returns `undefined` (not a panic) when a batch index falls outside a
    // combo array — a character model's `textureCoordCombos` is empty, so its
    // batches carry `0xFFFF` indices that mean "no combo". `None` is that
    // `undefined`, and `Option` equality reproduces `undefined === undefined`
    // being true where the loader compares two out-of-bounds reads.
    fn coord(&self, idx: u16) -> Option<u16> {
        self.texture_coord_combos.get(idx as usize).copied()
    }
    fn weight(&self, idx: u16) -> Option<u16> {
        self.texture_weight_combos.get(idx as usize).copied()
    }
    fn texture_combo(&self, idx: usize) -> Option<u16> {
        self.texture_combos.get(idx).copied()
    }
    fn transform_combo(&self, idx: usize) -> Option<u16> {
        self.texture_transform_combos.get(idx).copied()
    }
}

/// One skin batch, with the two resolved index lists the specialised-pass fills
/// in. `shader_id` and `texture_count`/indices are mutated by the passes.
struct Batch {
    priority_plane: i8,
    shader_id: u16,
    skin_section_index: u16,
    material_index: u16,
    material_layer: u16,
    texture_count: u16,
    texture_combo_index: u16,
    texture_coord_combo_index: u16,
    texture_weight_combo_index: u16,
    texture_transform_combo_index: u16,
    texture_indices: Vec<Option<u16>>,
    texture_transform_indices: Vec<Option<u16>>,
}

fn make_batch(b: &SkinBatch) -> Batch {
    Batch {
        priority_plane: b.priority_plane,
        shader_id: b.shader_id,
        skin_section_index: b.skin_section_index,
        material_index: b.material_index,
        material_layer: b.material_layer,
        texture_count: b.texture_count,
        texture_combo_index: b.texture_combo_index,
        texture_coord_combo_index: b.texture_coord_combo_index,
        texture_weight_combo_index: b.texture_weight_combo_index,
        texture_transform_combo_index: b.texture_transform_combo_index,
        texture_indices: Vec::new(),
        texture_transform_indices: Vec::new(),
    }
}

// ---------------------------------------------------------------- shader filter

fn resolve_texture_combos(model: &Model, batches: &mut [Batch]) {
    for batch in batches.iter_mut() {
        for stage in 0..batch.texture_count as usize {
            batch
                .texture_indices
                .push(model.texture_combo(batch.texture_combo_index as usize + stage));
            batch.texture_transform_indices.push(
                model.transform_combo(batch.texture_transform_combo_index as usize + stage),
            );
        }
    }
}

fn substitute_simple_effect(model: &Model, batches: &mut [Batch]) {
    for batch in batches.iter_mut() {
        if batch.shader_id & 0x8000 != 0 {
            continue;
        }
        let material = model.materials[batch.material_index as usize];
        let mut shader_id: u16 = 0;
        let mut stage: u16 = 0;
        let texture_combiner = if material.blend == BLEND_OPAQUE { COMBINER_OPAQUE } else { COMBINER_MOD };
        stage |= texture_combiner;
        let texture_coord = model.coord(batch.texture_coord_combo_index);
        if texture_coord == Some(COORD_ENV) {
            stage |= COMBINER_ENV_MAP;
        }
        if texture_coord == Some(COORD_T2) {
            shader_id |= 0x4000;
        }
        batch.shader_id = shader_id | (stage << COMBINER_STAGE_SHIFT);
    }
}

#[allow(clippy::too_many_lines)]
fn substitute_specialized_effect(model: &Model, batches: &mut [Batch]) {
    resolve_texture_combos(model, batches);
    if !batches.iter().any(|b| b.material_layer > 0) {
        return;
    }

    let mut shared_materials = false;
    let mut previous_material_index: i32 = -1;
    let mut first_layer_batch: i32 = -1;
    let mut first_layer_material: i32 = -1;
    let mut substitutions = [0i32; 2];

    let mut i = 0usize;
    while i < batches.len() {
        let current_material_index = batches[i].material_index as i32;
        let current_material = model.materials[batches[i].material_index as usize];
        let current_texture_op_t2 = batches[i].shader_id & COMBINER_OP_MASK;

        if current_material_index == previous_material_index {
            shared_materials = true;
            i += 1;
            continue;
        }
        previous_material_index = current_material_index;

        if batches[i].material_layer == 0 {
            substitutions[0] = 0;
            substitutions[1] = 0;
            if batches[i].texture_count > 0 && current_material.blend == BLEND_OPAQUE {
                batches[i].shader_id &= 0xff8f;
            }
            first_layer_batch = i as i32;
            first_layer_material = batches[i].material_index as i32;
        }

        if substitutions[0] == 1 {
            let is_alpha_blend = current_material.blend == BLEND_ALPHA
                || current_material.blend == BLEND_ALPHA_KEY;
            let is_single_texture = batches[i].texture_count == 1;
            let is_shared_lighting =
                (current_material.flags ^ model.materials[first_layer_material as usize].flags) & 1
                    == 0;
            let is_shared_textures =
                batches[i].texture_combo_index == batches[first_layer_batch as usize].texture_combo_index;
            let is_shared_weights = model.weight(batches[i].texture_weight_combo_index)
                == model.weight(batches[first_layer_batch as usize].texture_weight_combo_index);
            if is_alpha_blend && is_single_texture && is_shared_lighting && is_shared_textures
                && is_shared_weights
            {
                batches[i].shader_id = 0x8000;
                batches[first_layer_batch as usize].shader_id = 0x8001;
                substitutions[0] = 3;
                i += 1;
                continue;
            }
            substitutions[0] = 0;
        }

        if substitutions[0] == 0 || substitutions[0] == 1 {
            let is_opaque_blend = current_material.blend == BLEND_OPAQUE;
            let is_dual_texture = batches[i].texture_count == 2;
            let is_texture_op_t2_mod2x =
                current_texture_op_t2 == COMBINER_MOD2X || current_texture_op_t2 == COMBINER_MOD2XNA;
            if is_opaque_blend && is_dual_texture && is_texture_op_t2_mod2x {
                let texture_coord_t1 = model.coord(batches[i].texture_coord_combo_index);
                let texture_coord_t2 = model
                    .texture_coord_combos
                    .get(batches[i].texture_coord_combo_index as usize + 1)
                    .copied();
                if texture_coord_t1 == Some(COORD_T1) && texture_coord_t2 == Some(COORD_ENV) {
                    substitutions[0] = 1;
                }
            }
        }

        if substitutions[1] == 1 {
            let is_add_or_mod2x_blend =
                current_material.blend == BLEND_ADD || current_material.blend == BLEND_MOD2X;
            let is_single_texture = batches[i].texture_count == 1;
            let is_texture_coord_t1_env =
                model.coord(batches[i].texture_coord_combo_index) == Some(COORD_ENV);
            let is_shared_weights = model.weight(batches[i].texture_weight_combo_index)
                == model.weight(batches[first_layer_batch as usize].texture_weight_combo_index);
            if is_add_or_mod2x_blend && is_single_texture && is_texture_coord_t1_env && is_shared_weights
            {
                batches[i].shader_id = 0x8000;
                batches[first_layer_batch as usize].shader_id =
                    if current_material.blend == BLEND_ADD { 0x8002 } else { 14 };
                batches[first_layer_batch as usize].texture_count = 2;
                let fl_index = batches[first_layer_batch as usize].texture_indices.get(0).copied().flatten();
                let cur_index = batches[i].texture_indices.get(0).copied().flatten();
                batches[first_layer_batch as usize].texture_indices = vec![fl_index, cur_index];
                let fl_transform =
                    batches[first_layer_batch as usize].texture_transform_indices.get(0).copied().flatten();
                let cur_transform =
                    batches[i].texture_transform_indices.get(0).copied().flatten();
                batches[first_layer_batch as usize].texture_transform_indices =
                    vec![fl_transform, cur_transform];
                substitutions[1] = 2;
                i += 1;
                continue;
            }
            substitutions[1] = 0;
        } else if substitutions[1] == 2 {
            let is_alpha_blend = current_material.blend == BLEND_ALPHA
                || current_material.blend == BLEND_ALPHA_KEY;
            let is_single_texture = batches[i].texture_count == 1;
            let is_shared_lighting =
                (current_material.flags ^ model.materials[first_layer_material as usize].flags) & 1
                    == 0;
            let is_shared_textures =
                batches[i].texture_combo_index == batches[first_layer_batch as usize].texture_combo_index;
            let is_shared_weights = model.weight(batches[i].texture_weight_combo_index)
                == model.weight(batches[first_layer_batch as usize].texture_weight_combo_index);
            if is_alpha_blend && is_single_texture && is_shared_lighting && is_shared_textures
                && is_shared_weights
            {
                batches[i].shader_id = 0x8000;
                let fl_batch_shader = batches[first_layer_batch as usize].shader_id;
                batches[first_layer_batch as usize].shader_id = if fl_batch_shader == 0x8002 {
                    0x8003
                } else {
                    0x8001
                };
                substitutions[1] = 3;
                i += 1;
                continue;
            }
            substitutions[1] = 0;
        }

        if current_material.blend == BLEND_OPAQUE
            && batches[i].texture_count == 1
            && model.coord(batches[i].texture_coord_combo_index) == Some(COORD_T1)
        {
            substitutions[1] = 1;
        }

        i += 1;
    }

    if shared_materials {
        let mut prev: i32 = -1;
        for i in 0..batches.len() {
            let current_material_index = batches[i].material_index as i32;
            if current_material_index == prev {
                let prev_shader = batches[i - 1].shader_id;
                let prev_count = batches[i - 1].texture_count;
                let prev_indices = batches[i - 1].texture_indices.clone();
                let prev_transforms = batches[i - 1].texture_transform_indices.clone();
                batches[i].shader_id = prev_shader;
                batches[i].texture_count = prev_count;
                batches[i].texture_indices = prev_indices;
                batches[i].texture_transform_indices = prev_transforms;
            } else {
                prev = current_material_index;
            }
        }
    }
}

fn get_simple_batch_shaders(shader_id: u16, texture_count: u16, first_tex_coord: u16) -> (Shader, Shader) {
    let combiner = [
        (shader_id >> COMBINER_STAGE_SHIFT) & COMBINER_OP_MASK,
        shader_id & COMBINER_OP_MASK,
    ];
    let envmap = [
        (shader_id >> COMBINER_STAGE_SHIFT) & COMBINER_ENV_MAP,
        shader_id & COMBINER_ENV_MAP,
    ];

    if texture_count == 1 {
        let vertex_shader = if envmap[0] != 0 {
            VSHADER_ENV
        } else if first_tex_coord == COORD_T1 {
            VSHADER_T1
        } else {
            VSHADER_T2
        };
        let fragment_shader = match combiner[0] {
            COMBINER_OPAQUE => FSHADER_OPAQUE,
            COMBINER_MOD => FSHADER_MOD,
            COMBINER_DECAL => FSHADER_DECAL,
            COMBINER_ADD => FSHADER_ADD,
            COMBINER_MOD2X => FSHADER_MOD2X,
            COMBINER_FADE => FSHADER_FADE,
            _ => FSHADER_MOD,
        };
        return (vertex_shader, fragment_shader);
    }

    // Two textures (or, defensively, none — the renderer never sees count 0).
    let vertex_shader = if envmap[0] != 0 && envmap[1] != 0 {
        VSHADER_ENV_ENV
    } else if envmap[0] != 0 {
        VSHADER_ENV_T2
    } else if envmap[1] != 0 {
        VSHADER_T1_ENV
    } else {
        VSHADER_T1_T2
    };
    let fragment_shader = match combiner[0] {
        COMBINER_OPAQUE => match combiner[1] {
            COMBINER_OPAQUE => FSHADER_OPAQUE_OPAQUE,
            COMBINER_ADD => FSHADER_OPAQUE_ADD,
            COMBINER_MOD2X => FSHADER_OPAQUE_MOD2X,
            COMBINER_MOD2XNA => FSHADER_OPAQUE_MOD2XNA,
            COMBINER_ADDNA => FSHADER_OPAQUE_ADDNA,
            _ => FSHADER_OPAQUE_MOD,
        },
        COMBINER_MOD => match combiner[1] {
            COMBINER_OPAQUE => FSHADER_MOD_OPAQUE,
            COMBINER_MOD => FSHADER_MOD_MOD,
            COMBINER_ADD => FSHADER_MOD_ADD,
            COMBINER_MOD2X => FSHADER_MOD_MOD2X,
            COMBINER_MOD2XNA => FSHADER_MOD_MOD2XNA,
            COMBINER_ADDNA => FSHADER_MOD_ADDNA,
            _ => FSHADER_MOD_MOD,
        },
        COMBINER_ADD => match combiner[1] {
            COMBINER_MOD => FSHADER_ADD_MOD,
            _ => FSHADER_UNKNOWN,
        },
        COMBINER_MOD2X => match combiner[1] {
            COMBINER_MOD2X => FSHADER_MOD2X_MOD2X,
            _ => FSHADER_UNKNOWN,
        },
        _ => FSHADER_UNKNOWN,
    };
    (vertex_shader, fragment_shader)
}

fn get_batch_shaders(model: &Model, batch: &Batch) -> (Shader, Shader) {
    if batch.shader_id & 0x8000 == 0 {
        // A character model's coord combo array is empty, so this read is
        // usually `undefined`; the fragment shader below only distinguishes
        // "is it T1" from "everything else", so `undefined` folds to the same
        // non-T1 branch as T2.
        let first_texture_coord = model.coord(batch.texture_coord_combo_index).unwrap_or(COORD_T2);
        let shaders = get_simple_batch_shaders(batch.shader_id, batch.texture_count, first_texture_coord);
        if shaders.0 != VSHADER_UNKNOWN && shaders.1 != FSHADER_UNKNOWN {
            return shaders;
        }
        return get_simple_batch_shaders(0x11, batch.texture_count, first_texture_coord);
    }
    match batch.shader_id & 0x7fff {
        0 => (VSHADER_UNKNOWN, FSHADER_UNKNOWN),
        1 => (VSHADER_T1_ENV, FSHADER_OPAQUE_MOD2XNA_ALPHA),
        2 => (VSHADER_T1_ENV, FSHADER_OPAQUE_ADDALPHA),
        3 => (VSHADER_T1_ENV, FSHADER_OPAQUE_ADDALPHA_ALPHA),
        _ => (VSHADER_UNKNOWN, FSHADER_UNKNOWN),
    }
}

// ---------------------------------------------------------------- loader

// The texture "component" (type) is the first u32 of each 16-byte texture
// record. The crate parses that field into `M2TextureType`, but its
// `from_u32` only names values 0..=14 and drops the rest to `Unknown`, while
// character models carry components up to 19 (eyes). The raw value is read
// here from the crate-provided header offset so the slot indices stay intact.
fn texture_components(payload: &[u8], count: usize, offset: u32) -> Vec<u32> {
    let mut out = Vec::with_capacity(count);
    for i in 0..count {
        let off = offset as usize + i * 16;
        let comp = if off + 4 <= payload.len() {
            u32::from_le_bytes(payload[off..off + 4].try_into().unwrap_or([0; 4]))
        } else {
            0
        };
        out.push(comp);
    }
    out
}

// The texture-file-ID chunk (TXID) sits in the MD21 body, scanned for by tag,
// exactly as the renderer needs the fileDataIDs per texture slot.
fn txid_of(bytes: &[u8], texture_count: usize) -> Vec<u32> {
    let start = bytes.len().saturating_sub(4 * 1024 * 1024);
    let tail = &bytes[start..];
    let Some(at) = tail.windows(4).position(|w| w == b"TXID") else {
        return Vec::new();
    };
    if at + 8 > tail.len() {
        return Vec::new();
    }
    let declared = u32::from_le_bytes(tail[at + 4..at + 8].try_into().unwrap()) as usize;
    let fits = (tail.len() - (at + 8)) / 4;
    let n = fits.min(declared).min(texture_count);
    let mut ids = Vec::with_capacity(n);
    for i in 0..n {
        let off = at + 8 + i * 4;
        ids.push(u32::from_le_bytes(tail[off..off + 4].try_into().unwrap()));
    }
    ids
}

struct Geometry {
    pos: Vec<f32>,
    nrm: Vec<f32>,
    uv: Vec<f32>,
    count: usize,
    lookup: Vec<u16>,
    indices: Vec<u16>,
    sections: Vec<serde_json::Value>,
    batches: serde_json::Value,
    slots: Vec<u32>,
    texture_count: usize,
    txids: Vec<u32>,
    skin_slot: i32,
    hair_slot: i32,
    eye_slot: i32,
}

fn load_model(m2_path: &str, skin_path: &str) -> Result<Geometry, String> {
    let bytes = std::fs::read(m2_path).map_err(|e| format!("{m2_path}: {e}"))?;
    if bytes.len() < 8 || &bytes[0..4] != b"MD21" {
        return Err(format!("{m2_path}: not an MD21 model"));
    }
    let chunk_len = u32::from_le_bytes(bytes[4..8].try_into().unwrap()) as usize;
    let end = 8usize.saturating_add(chunk_len).min(bytes.len());
    let payload = &bytes[8..end];

    let model = M2Header::parse(&mut Cursor::new(payload)).map_err(|e| format!("{m2_path}: {e}"))?;
    let vertices = read_array(&mut Cursor::new(payload), &model.vertices.convert::<M2Vertex>(), |r| {
        M2Vertex::parse(r, model.version)
    })
    .map_err(|e| format!("{m2_path}: {e}"))?;
    let crate_materials =
        read_array(&mut Cursor::new(payload), &model.render_flags.convert::<M2Material>(), |r| {
            M2Material::parse(r, model.version)
        })
        .map_err(|e| format!("{m2_path}: {e}"))?;
    let materials: Vec<Material> = crate_materials
        .iter()
        .map(|mm| Material { flags: mm.flags.bits(), blend: mm.blend_mode.bits() })
        .collect();
    let m = Model {
        materials,
        texture_combos: read_array(&mut Cursor::new(payload), &model.texture_lookup_table, |r| {
            Ok(r.read_u16_le()?)
        })
        .map_err(|e| format!("{m2_path}: {e}"))?,
        texture_coord_combos: read_array(&mut Cursor::new(payload), &model.texture_units, |r| {
            Ok(r.read_u16_le()?)
        })
        .map_err(|e| format!("{m2_path}: {e}"))?,
        texture_weight_combos: read_array(&mut Cursor::new(payload), &model.transparency_lookup_table, |r| {
            Ok(r.read_u16_le()?)
        })
        .map_err(|e| format!("{m2_path}: {e}"))?,
        texture_transform_combos: read_array(&mut Cursor::new(payload), &model.texture_animation_lookup, |r| {
            Ok(r.read_u16_le()?)
        })
        .map_err(|e| format!("{m2_path}: {e}"))?,
    };

    let skin = SkinFile::load(skin_path).map_err(|e| format!("{skin_path}: {e}"))?;
    let (lookup, indices, submeshes, skin_batches) = match &skin {
        SkinFile::New(s) => (&s.indices, &s.triangles, &s.submeshes, &s.batches),
        SkinFile::Old(s) => (&s.indices, &s.triangles, &s.submeshes, &s.batches),
    };

    let mut batches: Vec<Batch> = skin_batches.iter().map(make_batch).collect();
    substitute_simple_effect(&m, &mut batches);
    substitute_specialized_effect(&m, &mut batches);
    let texture_count = model.textures.count as usize;

    let sections: Vec<serde_json::Value> = submeshes
        .iter()
        .enumerate()
        .map(|(index, s): (usize, &SkinSubmesh)| {
            let level = u32::from(s.level);
            json!({
                "index": index,
                "id": s.id,
                "indexStart": (u32::from(s.triangle_start) | (level << 16)),
                "indexCount": s.triangle_count,
            })
        })
        .collect();

    let mut batches_map = serde_json::Map::new();
    for b in &batches {
        let (vshader, fshader) = get_batch_shaders(&m, b);
        if vshader == VSHADER_UNKNOWN || fshader == FSHADER_UNKNOWN {
            continue;
        }
        let section_index = b.skin_section_index as usize;
        if section_index >= sections.len() {
            continue;
        }
        let material = m.materials[b.material_index as usize];
        // `slot` is the texture index the renderer binds, or -1 when the batch
        // names no texture (or one the model does not carry). A combo lookup
        // that fell outside the combo array is `None` here, and a value past
        // the model's texture table is dropped the same way the loader dropped
        // `undefined`.
        let slot = if b.texture_count > 0 {
            match b.texture_indices.first().copied().flatten() {
                Some(t) if (t as usize) < texture_count => t as i32,
                _ => -1,
            }
        } else {
            -1
        };
        let entry = json!({
            "layer": b.material_layer,
            "priorityPlane": b.priority_plane,
            "blend": material.blend,
            "materialFlags": material.flags,
            "slot": slot,
            "indexStart": sections[section_index]["indexStart"],
            "indexCount": sections[section_index]["indexCount"],
        });
        batches_map
            .entry(section_index.to_string())
            .or_insert_with(|| json!([]))
            .as_array_mut()
            .unwrap()
            .push(entry);
    }

    let components = texture_components(payload, model.textures.count as usize,
        model.textures.offset);
    let skin_slot = components.iter().position(|&c| c == 1).map(|i| i as i32).unwrap_or(-1);
    let hair_slot = components.iter().position(|&c| c == 6).map(|i| i as i32).unwrap_or(-1);
    let eye_slot = components.iter().position(|&c| c == 19).map(|i| i as i32).unwrap_or(-1);

    let count = vertices.len();
    let mut pos = Vec::with_capacity(count * 3);
    let mut nrm = Vec::with_capacity(count * 3);
    let mut uv = Vec::with_capacity(count * 2);
    for v in &vertices {
        pos.push(v.position.x);
        pos.push(v.position.y);
        pos.push(v.position.z);
        nrm.push(v.normal.x);
        nrm.push(v.normal.y);
        nrm.push(v.normal.z);
        uv.push(v.tex_coords.x);
        uv.push(v.tex_coords.y);
    }

    Ok(Geometry {
        pos,
        nrm,
        uv,
        count,
        lookup: lookup.clone(),
        indices: indices.clone(),
        sections,
        batches: serde_json::Value::Object(batches_map),
        slots: components,
        texture_count,
        txids: txid_of(&bytes, texture_count),
        skin_slot,
        hair_slot,
        eye_slot,
    })
}

// ---------------------------------------------------------------- self-test

// Byte-writer helpers for the synthetic model below.
fn w32(b: &mut [u8], off: usize, v: u32) {
    b[off..off + 4].copy_from_slice(&v.to_le_bytes());
}
fn w16(b: &mut [u8], off: usize, v: u16) {
    b[off..off + 2].copy_from_slice(&v.to_le_bytes());
}
fn wf32(b: &mut [u8], off: usize, v: f32) {
    b[off..off + 4].copy_from_slice(&v.to_le_bytes());
}
fn marr(b: &mut [u8], off: usize, count: u32, offset: u32) {
    w32(b, off, count);
    w32(b, off + 4, offset);
}

/// A minimal MD20 model (five vertices, one texture, one material, the four
/// combo arrays) wrapped in an MD21 chunk, so `load_model` exercises the same
/// MD21→MD20 unwrap a real avatar takes. Every header array the crate reads is
/// present (empty where unused) so `M2Header::parse` consumes the whole
/// 304-byte WotLK header and stops at the data.
fn build_synthetic_m2() -> Vec<u8> {
    const HDR: usize = 304;
    const NVERT: usize = 5;
    let v_off = HDR;
    let t_off = v_off + NVERT * 48;
    let m_off = t_off + 16;
    let tc_off = m_off + 4; // texture combos
    let cc_off = tc_off + 2; // coord combos
    let wc_off = cc_off + 2; // weight combos
    let xc_off = wc_off + 2; // transform combos
    let total = xc_off + 2;
    let mut p = vec![0u8; total];

    p[0..4].copy_from_slice(b"MD20");
    w32(&mut p, 4, 264); // WotLK version, so no playable-lookup / legion extras

    // Vertices, textures, materials, and the four combo arrays are the only
    // non-empty arrays; everything else the crate reads stays zeroed.
    marr(&mut p, 60, NVERT as u32, v_off as u32);
    w32(&mut p, 68, 1); // num_skin_profiles
    marr(&mut p, 80, 1, t_off as u32); // textures
    marr(&mut p, 112, 1, m_off as u32); // render_flags (materials)
    marr(&mut p, 128, 1, tc_off as u32); // texture lookup (texture combos)
    marr(&mut p, 136, 1, cc_off as u32); // texture units (coord combos)
    marr(&mut p, 144, 1, wc_off as u32); // transparency lookup (weight combos)
    marr(&mut p, 152, 1, xc_off as u32); // texture-anim lookup (transform combos)

    // Five vertices: position + a +Z normal; two UVs beyond the first triangle
    // so the renderer has a full table to index.
    let pos = [[0.0f32, 0.0, 0.0], [1.0, 0.0, 0.0], [0.0, 1.0, 0.0], [1.0, 1.0, 0.0], [0.0, 0.0, 1.0]];
    for (i, pv) in pos.iter().enumerate() {
        let b = v_off + i * 48;
        wf32(&mut p, b, pv[0]);
        wf32(&mut p, b + 4, pv[1]);
        wf32(&mut p, b + 8, pv[2]);
        // weights / indices left zero
        wf32(&mut p, b + 20, 0.0);
        wf32(&mut p, b + 24, 0.0);
        wf32(&mut p, b + 28, 1.0); // normal +Z
        wf32(&mut p, b + 32, pv[0]);
        wf32(&mut p, b + 36, pv[1]); // uv = x,y
    }

    // One texture record: component 1 (body), no flags, empty name.
    w32(&mut p, t_off, 1); // component
    w32(&mut p, t_off + 4, 0); // flags
    w32(&mut p, t_off + 8, 0); // name count
    w32(&mut p, t_off + 12, 0); // name offset

    // One material: opaque, unlit.
    w16(&mut p, m_off, 0); // flags
    w16(&mut p, m_off + 2, 0); // blend = opaque

    // Combos: texture 0, coord T1, weight 0, transform 0.
    w16(&mut p, tc_off, 0);
    w16(&mut p, cc_off, 0);
    w16(&mut p, wc_off, 0);
    w16(&mut p, xc_off, 0);

    // Wrap in an MD21 chunk (magic + length + the MD20 payload).
    let mut file = Vec::with_capacity(8 + total);
    file.extend_from_slice(b"MD21");
    file.extend_from_slice(&(total as u32).to_le_bytes());
    file.extend_from_slice(&p);
    file
}

/// A minimal old-format SKIN (five lookup entries, one triangle, one submesh,
/// one batch). The lookup count exceeds four so the crate's format sniff reads
/// it as the character (old) skin, not a camera (versioned) skin.
fn build_synthetic_skin() -> Vec<u8> {
    // Six vertices so the lookup count clears the old/new sniff threshold.
    let lookup_count = 5usize;
    let tri_count = 3usize;
    let hdr = 48;
    let l_off = hdr;
    let t_off = l_off + lookup_count * 2;
    let bn_off = t_off + tri_count * 2;
    let sm_off = bn_off + lookup_count * 4; // bone_indices: count*4 bytes
    let bt_off = sm_off + 48; // one submesh
    let total = bt_off + 24; // one batch
    let mut s = vec![0u8; total];

    s[0..4].copy_from_slice(b"SKIN");
    marr(&mut s, 4, lookup_count as u32, l_off as u32); // indices (lookup)
    marr(&mut s, 12, tri_count as u32, t_off as u32); // triangles
    marr(&mut s, 20, lookup_count as u32, bn_off as u32); // bone indices
    marr(&mut s, 28, 1, sm_off as u32); // submeshes
    marr(&mut s, 36, 1, bt_off as u32); // batches
    w32(&mut s, 44, 0); // bone_count_max

    for i in 0..lookup_count {
        w16(&mut s, l_off + i * 2, i as u16); // lookup 0..4
    }
    for (i, v) in [0u16, 1, 2].iter().enumerate() {
        w16(&mut s, t_off + i * 2, *v); // one triangle 0,1,2
    }

    // One submesh: id 1, level 0, vertex range 0..5, triangle range 0..3.
    w16(&mut s, sm_off, 1); // id
    w16(&mut s, sm_off + 2, 0); // level
    w16(&mut s, sm_off + 4, 0); // vertex_start
    w16(&mut s, sm_off + 6, lookup_count as u16); // vertex_count
    w16(&mut s, sm_off + 8, 0); // triangle_start
    w16(&mut s, sm_off + 10, tri_count as u16); // triangle_count

    // One batch: opaque shader 0, section 0, material 0, one texture.
    w16(&mut s, bt_off + 2, 0); // shader_id (flags/priority zeroed)
    w16(&mut s, bt_off + 4, 0); // skin_section_index
    w16(&mut s, bt_off + 10, 0); // material_index
    w16(&mut s, bt_off + 12, 0); // material_layer
    w16(&mut s, bt_off + 14, 1); // texture_count
    w16(&mut s, bt_off + 16, 0); // texture_combo_index
    w16(&mut s, bt_off + 18, 0); // texture_coord_combo_index
    w16(&mut s, bt_off + 20, 0); // texture_weight_combo_index
    w16(&mut s, bt_off + 22, 0); // texture_transform_combo_index

    s
}

/// Load the synthetic model through the real path and assert the renderer's
/// geometry contract. This is what `--self-test` runs and what a decoder
/// regression would break.
fn self_test() -> Result<(), String> {
    let dir = std::env::temp_dir().join(format!("m2-geometry-self-{}", std::process::id()));
    std::fs::create_dir_all(&dir).map_err(|e| format!("tempdir: {e}"))?;
    let m2 = dir.join("m.m2");
    let skin = dir.join("m.skin");
    std::fs::write(&m2, build_synthetic_m2()).map_err(|e| format!("write m2: {e}"))?;
    std::fs::write(&skin, build_synthetic_skin()).map_err(|e| format!("write skin: {e}"))?;

    let result = load_model(m2.to_str().unwrap(), skin.to_str().unwrap());
    let _ = std::fs::remove_dir_all(&dir);
    let g = result?;

    let mut failures = Vec::new();
    if g.count != 5 {
        failures.push(format!("vertex count {} != 5", g.count));
    }
    if g.sections.len() != 1 {
        failures.push(format!("section count {}", g.sections.len()));
    } else if g.sections[0]["id"] != json!(1) {
        failures.push(format!("section id {:?}", g.sections[0]["id"]));
    }
    if g.slots != vec![1] {
        failures.push(format!("slots {:?}", g.slots));
    }
    if g.skin_slot != 0 || g.hair_slot != -1 || g.eye_slot != -1 {
        failures.push(format!("slots skin/hair/eye {}/{}/{}", g.skin_slot, g.hair_slot, g.eye_slot));
    }
    if g.lookup.len() != 5 || g.indices.len() != 3 {
        failures.push(format!("lookup {} / indices {}", g.lookup.len(), g.indices.len()));
    }
    if !failures.is_empty() {
        return Err(format!("self-test failed: {}", failures.join("; ")));
    }
    Ok(())
}

// ---------------------------------------------------------------- CLI

fn usage() -> String {
    "usage: m2-geometry --m2 <model.m2> --skin <model00.skin>".to_string()
}

fn main() -> std::process::ExitCode {
    if std::env::args().any(|a| a == "--self-test") {
        return match self_test() {
            Ok(()) => {
                println!("PASS self-test: synthetic M2/SKIN parse through the MD20 path holds");
                std::process::ExitCode::SUCCESS
            }
            Err(e) => {
                eprintln!("FAIL self-test: {e}");
                std::process::ExitCode::from(1)
            }
        };
    }
    let mut m2: Option<String> = None;
    let mut skin: Option<String> = None;
    let mut args = std::env::args().skip(1);
    while let Some(arg) = args.next() {
        match arg.as_str() {
            "--m2" => m2 = args.next(),
            "--skin" => skin = args.next(),
            other => {
                eprintln!("m2-geometry: unknown argument {other:?}\n{}", usage());
                return std::process::ExitCode::from(2);
            }
        }
    }
    let (Some(m2), Some(skin)) = (m2, skin) else {
        eprintln!("{}", usage());
        return std::process::ExitCode::from(2);
    };
    let geometry = match load_model(&m2, &skin) {
        Ok(g) => g,
        Err(e) => {
            eprintln!("m2-geometry: {e}");
            return std::process::ExitCode::from(1);
        }
    };
    let out = json!({
        "count": geometry.count,
        "pos": geometry.pos,
        "nrm": geometry.nrm,
        "uv": geometry.uv,
        "lookup": geometry.lookup,
        "indices": geometry.indices,
        "sections": geometry.sections,
        "batches": geometry.batches,
        "slots": geometry.slots,
        "textureCount": geometry.texture_count,
        "txids": geometry.txids,
        "skinSlot": geometry.skin_slot,
        "hairSlot": geometry.hair_slot,
        "eyeSlot": geometry.eye_slot,
    });
    println!("{out}");
    std::process::ExitCode::SUCCESS
}

// ---------------------------------------------------------------- tests
#[cfg(test)]
mod tests {
    use super::*;

    fn model(materials: Vec<(u16, u16)>, combos: Vec<u16>, coords: Vec<u16>, weights: Vec<u16>, transforms: Vec<u16>) -> Model {
        Model {
            materials: materials.into_iter().map(|(flags, blend)| Material { flags, blend }).collect(),
            texture_combos: combos,
            texture_coord_combos: coords,
            texture_weight_combos: weights,
            texture_transform_combos: transforms,
        }
    }

    #[test]
    fn simple_batch_shaders_one_texture_opaque_t1() {
        // one texture, combiner OPAQUE (0), no env map, coord T1 -> T1 + OPAQUE.
        let (v, f) = get_simple_batch_shaders(0, 1, COORD_T1);
        assert_eq!(v, VSHADER_T1);
        assert_eq!(f, FSHADER_OPAQUE);
    }

    #[test]
    fn simple_batch_shaders_one_texture_mod_with_env() {
        // one texture, combiner MOD (1) in stage 0, env map set -> ENV + MOD.
        // The env bit lives in stage 0's own byte (0x8 << shift).
        let shader = (COMBINER_MOD | COMBINER_ENV_MAP) << COMBINER_STAGE_SHIFT;
        let (v, f) = get_simple_batch_shaders(shader, 1, COORD_T1);
        assert_eq!(v, VSHADER_ENV);
        assert_eq!(f, FSHADER_MOD);
    }

    #[test]
    fn simple_batch_shaders_two_textures_opaque_opaque() {
        // two textures, combiner [OPAQUE, OPAQUE] -> T1_T2 + OPAQUE_OPAQUE.
        let (v, f) = get_simple_batch_shaders(0, 2, COORD_T1);
        assert_eq!(v, VSHADER_T1_T2);
        assert_eq!(f, FSHADER_OPAQUE_OPAQUE);
    }

    #[test]
    fn simple_batch_shaders_two_textures_mod_add() {
        // combiner [MOD, ADD] -> T1_T2 + MOD_ADD.
        let shader = (COMBINER_MOD << COMBINER_STAGE_SHIFT) | COMBINER_ADD;
        let (v, f) = get_simple_batch_shaders(shader, 2, COORD_T1);
        assert_eq!(v, VSHADER_T1_T2);
        assert_eq!(f, FSHADER_MOD_ADD);
    }

    #[test]
    fn simple_batch_shaders_add_with_non_mod_is_unknown() {
        // combiner [ADD, OPAQUE] names no fragment shader (only ADD+MOD does).
        let shader = (COMBINER_ADD << COMBINER_STAGE_SHIFT) | COMBINER_OPAQUE;
        let (_v, f) = get_simple_batch_shaders(shader, 2, COORD_T1);
        assert_eq!(f, FSHADER_UNKNOWN);
    }

    #[test]
    fn substitute_simple_effect_rewrites_shader_id() {
        // A single opaque batch with coord T1. Opaque -> combiner OPAQUE, so
        // shader becomes (0 << 4) = 0 (no 0x8000, no 0x4000).
        let m = model(vec![(0, BLEND_OPAQUE)], vec![0], vec![COORD_T1], vec![0], vec![0]);
        let mut batch = make_batch(&SkinBatch {
            flags: 0,
            priority_plane: 0,
            shader_id: 0,
            skin_section_index: 0,
            geoset_index: 0,
            color_index: 0,
            material_index: 0,
            material_layer: 0,
            texture_count: 1,
            texture_combo_index: 0,
            texture_coord_combo_index: 0,
            texture_weight_combo_index: 0,
            texture_transform_combo_index: 0,
        });
        substitute_simple_effect(&m, std::slice::from_mut(&mut batch));
        // opaque + T1 -> combiner OPAQUE, no env, no T2 -> shader 0.
        assert_eq!(batch.shader_id, 0);
    }

    #[test]
    fn substitute_simple_effect_env_coord_sets_env_map() {
        // coord ENV -> stage gets the env-map bit (0x8) -> shader 0x80.
        let m = model(vec![(0, BLEND_OPAQUE)], vec![0], vec![COORD_ENV], vec![0], vec![0]);
        let mut batch = make_batch(&SkinBatch {
            flags: 0,
            priority_plane: 0,
            shader_id: 0,
            skin_section_index: 0,
            geoset_index: 0,
            color_index: 0,
            material_index: 0,
            material_layer: 0,
            texture_count: 1,
            texture_combo_index: 0,
            texture_coord_combo_index: 0,
            texture_weight_combo_index: 0,
            texture_transform_combo_index: 0,
        });
        substitute_simple_effect(&m, std::slice::from_mut(&mut batch));
        assert_eq!(batch.shader_id, COMBINER_ENV_MAP << COMBINER_STAGE_SHIFT);
    }

    #[test]
    fn get_batch_shaders_specialized_codes() {
        let m = model(vec![(0, BLEND_OPAQUE)], vec![0], vec![COORD_T1], vec![0], vec![0]);
        let batch = make_batch(&SkinBatch {
            flags: 0,
            priority_plane: 0,
            shader_id: 0x8001,
            skin_section_index: 0,
            geoset_index: 0,
            color_index: 0,
            material_index: 0,
            material_layer: 0,
            texture_count: 1,
            texture_combo_index: 0,
            texture_coord_combo_index: 0,
            texture_weight_combo_index: 0,
            texture_transform_combo_index: 0,
        });
        assert_eq!(get_batch_shaders(&m, &batch), (VSHADER_T1_ENV, FSHADER_OPAQUE_MOD2XNA_ALPHA));
    }

    #[test]
    fn get_batch_shaders_unknown_code_is_unknown() {
        let m = model(vec![(0, BLEND_OPAQUE)], vec![0], vec![COORD_T1], vec![0], vec![0]);
        let batch = make_batch(&SkinBatch {
            flags: 0,
            priority_plane: 0,
            shader_id: 0x8004,
            skin_section_index: 0,
            geoset_index: 0,
            color_index: 0,
            material_index: 0,
            material_layer: 0,
            texture_count: 1,
            texture_combo_index: 0,
            texture_coord_combo_index: 0,
            texture_weight_combo_index: 0,
            texture_transform_combo_index: 0,
        });
        assert_eq!(get_batch_shaders(&m, &batch), (VSHADER_UNKNOWN, FSHADER_UNKNOWN));
    }

    #[test]
    fn synthetic_parse_holds() {
        // The same synthetic model the `--self-test` CLI flag exercises, so a
        // decoder regression fails `cargo test` and the gate alike.
        self_test().expect("synthetic M2/SKIN failed to parse");
    }

    #[test]
    fn texture_component_reads_raw_values_past_fourteen() {
        // Two 16-byte records; the second carries component 19 (eyes), which
        // the crate's enum cannot name but the raw read must preserve.
        let mut payload = vec![0u8; 32];
        payload[0..4].copy_from_slice(&1u32.to_le_bytes());
        payload[16..20].copy_from_slice(&19u32.to_le_bytes());
        let comps = texture_components(&payload, 2, 0);
        assert_eq!(comps, vec![1, 19]);
    }
}
