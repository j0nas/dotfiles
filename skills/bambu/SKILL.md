---
name: bambu
description: Work with Bambu Studio projects, generate 3MF files, multi-colour paint models, and manage 3D printing workflows for the H2C printer. Triggers on "3MF", "Bambu Studio", "H2C", "3D print", "filament swatch", "STL", "paint", "multicolor", "color scheme".
user-invocable: true
allowed-tools: Bash, Read, Write, Edit, Grep, Glob
---

# Bambu Studio & 3D Printing

## Printer

Jonas has a **Bambu Lab H2C** (dual nozzle, tool changer, 0.4mm default nozzle).

| Spec                               | Value                 |
| ---------------------------------- | --------------------- |
| Build volume (single nozzle, left) | 325 x 320 x 320 mm    |
| Build volume (dual nozzle)         | 300 x 320 x 325 mm    |
| Max nozzle temp                    | 350 C                 |
| Max bed temp                       | 120 C                 |
| Active chamber heating             | 65 C                  |
| Multi-color                        | 6-color via AMS 2 PRO |

Jonas's actual setup (from a synced project, 2026-12): left nozzle = one fixed filament (no
AMS); right nozzle = one 4-slot AMS + Vortek hotend rack. Hotend inventory
(`extruder_nozzle_diameter`): left 0.6 HF; rack 0.2 Std, 0.6 HF x3, 0.8 HF. Current prints use
the 0.6 nozzle profile. So 5 colour slots, and with 0.6 one rack hotend is shared by two AMS
filaments (purge returns for that pair).

**PLA bed temperature: 60 °C, always.** Jonas wants every PLA print at 60 °C instead of Studio's
55 °C default. When writing project settings, set `hot_plate_temp`, `textured_plate_temp`,
`eng_plate_temp`, `effect_plate_temp` and their `_initial_layer` keys to 60 for each PLA slot
(per-filament arrays); leave Cool Plate and Supertack alone.

**High Flow presets, always.** The installed 0.6 hotends are all High Flow and never get swapped,
so every slot uses Jonas's HF user preset for its material, from
`~/Library/Application Support/BambuStudio/user/<id>/filament/`: `PLA HF 32mm cubed`,
`PLA Silk HF 12mm cubed`, `PLA Wood HF 18mm cubed`, `PETG HF 30mm cubed`, `ABS HF 26mm cubed`,
`ASA HF 26mm cubed`, `HIPS HF 28mm cubed`. The number is the cap in mm³/s, and Jonas wants name and
cap to match. They sit 13-20 % below Bambu's own for the H2C 0.6 nozzle (`Bambu PLA Basic/PETG
HF/ABS/ASA @BBL H2C 0.6 nozzle`: 40/35/30/30), because PLA infill visibly under-extruded even at
36 (2026-12). PLA Silk and Wood are Bambu's own, the same on every hotend. HIPS has no Bambu
figure (every HIPS profile in Studio and Orca ships a placeholder 8), so its 28 is estimated from
melt-flow data and other hotends' tests (sources in `patch_system_presets.py`) and is unprinted
until a flow test says otherwise. TPU has no High Flow figure and stays on the system presets.

Studio's own presets carry the same defaults, because its AMS sync always picks a system preset by
material type and can't be told to prefer a user preset: `scripts/patch_system_presets.py` writes
the High Flow values into the Generic H2C presets and a 60 °C bed into every H2C PLA preset, in
`~/Library/Application Support/BambuStudio/system/BBL/filament/`. Bambu profile updates replace
that folder; the LaunchAgent `com.jonas.bambu.presets` (launchd WatchPaths on it) re-runs the
script whenever that happens. Change the numbers in the script, not in the folder. Studio's `Generic PLA @BBL H2C` caps at
12 mm³/s on every variant, which more than halves print speed. To switch a project slot, copy the
preset's overrides into that slot (per-variant keys mapped by `filament_extruder_variant`, `nil`
keeps the parent value) and set `filament_settings_id`; the shelf-tags project's `build3mf.py`
(`apply_preset`) is a working implementation.

User presets sync to Jonas's Bambu cloud account. To change a value in one, edit the `.json` and raise `updated_time` in the `.info` above its current value (the server's stamps run 7-8 h ahead, so the current time can be too low): at its next start Studio uploads the copy that is newer than the cloud's (`PresetCollection::load_user_preset`), and an older one gets overwritten. To rename one, create a new preset file (`.info`: `sync_info = create`, empty `setting_id`) and delete the old one in Studio's preset menu. Editing `name` in place (same `setting_id`, `sync_info = update`) is undone at the next start: the cloud name wins and the renamed file disappears, and a project open at the time can end up with the preset as an embedded "project" preset. Deleting a synced preset's files locally only brings it back on the next sync (verified 02.09, 2026-12).

## Layer time, flow and gloss

Weigh this in every part you design and every plate you put together. Where a layer's area changes
at once, its time changes, and the slicer answers with another speed, flow and fan: a band in the
gloss right round the part, and layers that bond differently on either side of it. A shower hook
(2026-12) went from 70 s to 27 s a layer where its strap ended and a thin trough stood on, and the
trough snapped off there when it was dropped.

- **In the shape**, wherever the design doesn't suffer: let a section run out over many layers (a
  web or taper at 45°) instead of ending flat with something thin going on from it, put floors and
  lids level with an edge or groove, and keep load across the layers away from a jump.
- **On the plate**: a tall part gets a jump where a shorter neighbour ends. Print parts of like
  heights together, and a tall thin one alone.
- **In the settings**, for what is left: `outer_wall_speed` down to what the shortest layers reach
  anyway, and `fan_min_speed` equal to `fan_max_speed` (40 mm/s and 40 % evened out that hook in
  PETG for 12 minutes more on 84). `cooling_slowdown_logic: consistent_surface` keeps the outer
  wall's speed and slows the inside first, but took that hook's last layers from 200 mm/s to 13.
  Name every key you change in `different_settings_to_system` too (`;` between keys; one entry for
  the process, one per filament, one for the printer): when Studio opens a project it puts the
  preset's value back for any key not named there (`update_non_diff_values_to_base_config`,
  PrintConfig.cpp), which the command line doesn't show.
- **To see it**: slice, then `scripts/layer_times.py <plate.gcode or sliced.3mf>` prints time, wall
  speed, fan and volume by height and marks the jumps. Studio's preview shows the same under
  "Layer Time" and "Fan Speed".

## Tool paths

**Bambu Studio is installed on the Mac too — prefer it over reaching for PomeloMadness.**

macOS (verified 2026-08-06, Studio 02.08.01.55):

| Tool             | Path                                                          |
| ---------------- | ------------------------------------------------------------- |
| Bambu Studio CLI | `/Applications/BambuStudio.app/Contents/MacOS/BambuStudio`    |
| All BBL profiles | `/Applications/BambuStudio.app/Contents/Resources/profiles/BBL/` |
| User settings    | `~/Library/Application Support/BambuStudio/`                  |

Windows (PomeloMadness, via the stationary skill):

| Tool                 | Path                                                                                         |
| -------------------- | -------------------------------------------------------------------------------------------- |
| Bambu Studio         | `C:/Program Files/Bambu Studio/bambu-studio.exe`                                             |
| OpenSCAD             | `C:/Program Files/OpenSCAD/openscad.exe` (install: `winget install OpenSCAD.OpenSCAD`)       |
| H2C machine profiles | `C:/Program Files/Bambu Studio/resources/profiles/BBL/machine/Bambu Lab H2C 0.4 nozzle.json` |
| H2C process profiles | `C:/Program Files/Bambu Studio/resources/profiles/BBL/process/0.20mm Standard @BBL H2C.json` |
| All BBL profiles     | `C:/Program Files/Bambu Studio/resources/profiles/BBL/`                                      |
| User settings        | `C:/Users/jonas/AppData/Roaming/BambuStudio/`                                                |
| Projects directory   | `C:/Users/jonas/Desktop/bambu/`                                                              |

## 3MF format reference

A 3MF file is a ZIP archive. Bambu Studio expects this structure:

```
[Content_Types].xml
_rels/.rels
3D/3dmodel.model                    # assembly: top-level objects + build plate items
3D/_rels/3dmodel.model.rels         # references to object model files
3D/Objects/object_N.model           # per-object mesh data (vertices + triangles)
Metadata/model_settings.config      # object/part names + extruder assignments
Metadata/project_settings.config    # full slicer/machine/filament settings
Metadata/slice_info.config          # client version header
Metadata/cut_information.xml        # cut data per object (stub OK)
Metadata/filament_sequence.json     # {"plate_1":{"sequence":[]}}
```

### XML namespace convention

3MF model files MUST use `p:` as the namespace prefix:

```xml
<model unit="millimeter" xml:lang="en-US"
  xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02"
  xmlns:BambuStudio="http://schemas.bambulab.com/package/2021"
  xmlns:p="http://schemas.microsoft.com/3dmanufacturing/production/2015/06"
  requiredextensions="p">
```

Components use `p:UUID`, `p:path`. Build items use `p:UUID`.

### Multi-color objects

Each top-level object in `3dmodel.model` has `<components>` referencing mesh parts in an object file. Each part gets its own extruder assignment in `model_settings.config`.

Number mesh and object ids uniquely across the whole package: Studio resolves a component's `objectid` globally and ignores `p:path`, so per-object model files that each reuse mesh ids 1 and 2 all load the first file's meshes (verified 02.09, 2026-12). Per-object overrides (`enable_support`, `brim_type`, `wall_loops`, `layer_height`) go as `<metadata key=... value=.../>` in the object's block. A `<part id>` in model_settings.config must be that mesh's object id (the component's `objectid`), not a 1-based index: otherwise Studio drops the part's settings without a warning and prints every part in the object's filament (verified 02.09, 2026-12). To add objects to a project Jonas saved, insert them and copy every other package file byte for byte, so his settings survive.

```xml
<!-- In model_settings.config -->
<object id="3">
  <metadata key="name" value="My Object"/>
  <metadata key="extruder" value="2"/>
  <part id="1" subtype="normal_part">
    <metadata key="name" value="Body"/>
    <metadata key="extruder" value="2"/>
  </part>
  <part id="2" subtype="normal_part">
    <metadata key="name" value="Accent"/>
    <metadata key="extruder" value="1"/>
  </part>
</object>
```

### Avoiding the "old version" warning

Without `Metadata/slice_info.config` and `Metadata/project_settings.config`, Bambu Studio shows a "generated by an old version" warning. Always include both. A saved H2C settings template exists at `C:/Users/jonas/Desktop/bambu/Filament Swatch/h2c_project_settings.config`.

The `slice_info.config` is minimal:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<config>
  <header>
    <header_item key="X-BBL-Client-Type" value="slicer"/>
    <header_item key="X-BBL-Client-Version" value="02.05.00.66"/>
  </header>
</config>
```

### STL to 3MF mesh conversion

To embed STL mesh data in a 3MF object file, parse the STL (ASCII or binary), deduplicate vertices, and write:

```xml
<object id="1" p:UUID="..." type="model">
  <mesh>
    <vertices>
      <vertex x="0.0" y="3.0" z="0.0"/>
      ...
    </vertices>
    <triangles>
      <triangle v1="0" v2="1" v3="2"/>
      ...
    </triangles>
  </mesh>
</object>
```

## Bambu Studio CLI reference

```
bambu-studio.exe [OPTIONS] [file.3mf/file.stl ...]

Arrangement & orientation:
  --arrange 0|1           Auto-arrange objects on plate
  --orient                Auto-orient models
  --scale factor          Scale model

Slicing & export:
  --slice 0|i             Slice plates (0=all, i=plate i)
  --export-3mf file.3mf   Export project as 3MF
  --export-stl            Export as single STL
  --export-stls           Export as multiple STLs

Settings:
  --load-settings "machine.json;process.json"
  --load-filaments "fil1.json;fil2.json"
  --load-filament-ids "1,2,3,1"

Info:
  --info                  Output model info
  --debug 0-5             Logging verbosity
```

### CLI limitations

- Cannot create geometry or add text (GUI only)
- `--uptodate` flag segfaults on programmatically generated 3MFs
- Re-exporting programmatically generated 3MFs via CLI segfaulted on Windows 02.05/02.06;
  on macOS 02.08.01.55 `--arrange 1 --slice 0 --export-3mf out.3mf in.3mf` works on
  programmatic 3MFs (validated headless, G-code inspected)
- Works fine for slicing and exporting known-good 3MFs

### CLI gotchas (macOS 02.08, hard-won)

- **`--arrange 1` is mandatory for programmatic 3MFs** (no plate block in
  model_settings.config): without it the CLI "succeeds" in ~2 s having sliced nothing.
- **Pass `--export-3mf` an absolute path** — relative paths resolve against Studio's own
  cwd and the file lands somewhere else.
- The sliced project stores its G-code as `Metadata/plate_1.gcode` inside the exported
  3MF — unzip and grep it to verify temps/settings actually applied.
- `[error] Invalid T command (T1001/T65535/T65279)` lines are benign — Bambu's own start
  G-code AMS commands upsetting their G-code analyzer.
- Exit 139 + `type must be string, but is array` right after load = a malformed value
  shape in project_settings.config (see the arity rules below).

## Per-layer temperature changes (temp towers) — what actually works

**Height-range modifiers CANNOT change nozzle temperature.** BambuStudio parses
`nozzle_temperature` inside `Metadata/layer_config_ranges.xml` without error and then
silently drops it before slicing: only `PrintRegionConfig` keys survive
`apply_to_print_region_config` (plus the special-cased `extruder` and `layer_height`),
and GCode.cpp never reads ranges. This is why naive tower generators need hand-edited
G-code.

What works — and what the GUI itself produces — is **per-layer custom G-code**:
`Metadata/custom_gcode_per_layer.xml`, one `M104` per floor boundary:

```xml
<?xml version="1.0" encoding="utf-8"?>
<custom_gcodes_per_layer>
<plate>
<plate_info id="1"/>
 <layer top_z="10.05" type="4" extruder="1" color="" extra="M104 S225" gcode="M104 S225"/>
<mode value="SingleExtruder"/>
</plate>
</custom_gcodes_per_layer>
```

- `type="4"` = CustomGCode::Custom (ColorChange 0, PausePrint 1, ToolChange 2, Template 3);
  the `extra` payload is emitted verbatim at that layer. Duplicate `gcode=` attr for parity
  with Studio's writer.
- Put markers at boundary **+0.05 mm** so they attach to the next floor's first layer at
  any layer height; an exact-boundary marker can fire one layer early.
- **The file only loads when `dont_load_config` is false** — the 3MF must carry
  `<metadata name="Application">BambuStudio-XX.XX.XX.XX</metadata>` in 3dmodel.model
  (unlike `layer_config_ranges.xml`, which loads unconditionally).
- Works fine with NO project_settings.config embedded: the user's own profiles apply and
  only layer 1 prints at their filament's first-layer temp.

## Multi-filament + per-layer temps: the clobber trap (H2C, verified 2026-08)

**Filament changes re-impose the profile temperature.** The machine's
`machine_change_filament_gcode` template resolves `new_filament_temp` placeholders at slice
time, so every swap emits `M104 T0/T1 S<profile temp>` — silently overwriting any per-layer
custom-G-code temps (`layer_z` IS available in that template context, so a conditional
corrective chain is technically possible, but fragile — don't). Consequences:

- A temp tower's floors CANNOT carry a second filament (each swap resets both heads to the
  profile temp; the preview still shows the stepped colours — it lies).
- Multi-colour is safe only where the intended temp equals the profile temp — e.g. features
  confined to the first floor of a tower (base-plate label inlay). Verified in G-code:
  swaps confined to the base layers, staircase intact, zero tool-addressed reheats after.
- On the H2C the CLI maps 2 filaments to separate heads (T0/T1 swaps + standby cooldowns
  `M104 T0 S25/S60`); grouping is Studio's "Auto For Flush" (`filament_map_mode`).

## project_settings.config array-arity rules (H2-series projects)

Value shapes are strict — get them wrong and load crashes (see CLI gotchas):

- Scalar keys must stay scalars (`description`, `printer_settings_id`…). Wrapping a
  scalar in an array = `type must be string, but is array` crash.
- Per-filament keys: array length == project filament count (N).
- On H2 series, ~43 keys (incl. `nozzle_temperature`, `nozzle_temperature_initial_layer`,
  most `filament_*`) are per-filament × hotend-variant: length = N × the machine's
  hotend-variant union (see below), interleaved (`filament_self_index` = 1,1,2,2,…).
- `flush_volumes_vector` is per-filament × EXTRUDER (2N) — same length as the variant
  interleave on 2-variant machines, NOT the same key family. `flush_volumes_matrix` is
  N²×2 (both extruders). Machine per-extruder keys are length 2, `printable_area` /
  `wrapping_exclude_area` are coordinate lists — leave those alone when resizing slots.
- Only include keys a real project save contains; profile-only extras (`description`,
  `include`, `filament_extruder_compatibility`…) crash or pollute the strict loader.

**Combo arity is PER-NOZZLE, not fixed at 4** (learned 2026-08-07 the hard way). Process
and machine per-variant vectors are indexed by the machine's (extruder, hotend-variant)
enumeration — `printer_extruder_id` × `printer_extruder_variant`:

- H2C 0.2/0.4/0.8: 4 combos `[1-Std, 1-HF, 2-Std, 2-HF]`; filament-variant union 2.
- H2C 0.6: **5 combos** `[1-Std, 1-HF, 1-E3D, 2-Std, 2-HF]`; filament union 3 (`[S,HF,E3D]`,
  `filament_self_index` = 1,1,1 for one filament). `machine_max_*` are combo PAIRS
  (combos × 2 → length 10 on 0.6).
- The stock "Bambu Lab H2C 0.4 nozzle.json" machine file carries the 5-slot superset (it's
  the inheritance parent of 0.6); 0.2/0.8 override back to 4; real 0.4 saves use 4. The OTA
  dir (`~/Library/Application Support/BambuStudio/system/BBL`) can hold a STALE 4-slot
  profile set — trust real project saves over either profile dump.
- **The sync trap**: a project whose vectors are self-consistently SHORT (e.g. 4-slot on
  0.6) slices fine in the CLI and in the GUI pre-sync — but when Studio syncs with a
  physical printer, it converts every vector to the machine's native enumeration and fills
  missing (extruder, variant) combos FROM THE SYSTEM PRESET, silently replacing project
  values (formeriet's flow tower lost its per-floor wall speeds to stock 500 mm/s this way:
  constant cap-limited flow, no bands, on High Flow hotends). Fill EVERY slot — including
  in `layer_config_ranges.xml` option values.
- Verification trick: unzip a REAL project saved from a synced session on the target
  machine and diff array lengths key-by-key against the generated export (formeriet used
  `~/Desktop/projects/3d/bambu/temp-tower-petg-260-210.3mf` as the 0.6 ground truth).
- `filament_extruder_variant` is the machine-side enumeration — never copy it from a
  filament profile (stock profiles carry a bogus single-entry list).
- On the H2C 0.6 with exactly 5 filaments, per-filament keys and per-combo keys are both length 5
  (`initial_layer_speed`, `nozzle_volume`, `print_extruder_id` are combos). To clone or edit a
  filament slot, pick keys by name (the keys of `fdm_filament_common.json`, `fdm_filament_pla.json`
  and the Generic preset, plus `filament_*`), never by array length (verified 02.09, 2026-12).

To go from 1 filament slot to N: duplicate per-filament entries, expand per-filament×variant
groups `[v0,v1]` → `[v0,v1,v0,v1,…]`, resize the flush matrix to N²×extruders, and set
`filament_self_index` to `1,1,2,2,…`. An arity manifest generated at collapse time is the
only reliable way to tell a collapsed per-variant key from a genuine per-extruder machine
key — both are length 2.

**Reference implementation:** formeriet's `packages/tool-temp-tower` — `src/threemf.ts`
(complete validated project writer incl. custom G-code) and `scripts/flatten-settings.mjs`
(collapses a project-settings template's filament slots and flattens Generic profile
inheritance chains from the local Studio install). A working multi-part / two-filament-slot
variant (per-part extruders, arity-manifest slot expansion) lived at formeriet commits
75c41cf..60da6f8 before being removed — the clobber trap above kept breaking floor 1 of the
temp tower whenever the user swapped filament presets; dig it out of history if ever needed
for a NON-calibration multi-colour project, where preset-temp reheats are harmless.

### GUI-only load check: different_settings_to_system (verified 02.09, 2026-12)

Opening a 3MF in the GUI runs a check the CLI skips (`PresetCollection::load_external_preset` → `update_non_diff_values_to_base_config`). For each preset, every key named in that slot's `different_settings_to_system` entry that is per-variant (`filament_options_with_variant` / `print_options_with_variant` in PrintConfig.cpp) and differs from the inherited system preset is merged with the system value. If the system preset's vector length isn't its variant count, the load fails with `ConfigOptionVector::set_with_restore(): Assigning from an vector with invalid restore_index size`, even on a project Studio saved itself. Seen with `filament_retract_length_toolchange` and `filament_retract_restart_extra_toolchange` listed for three slots: all `nil`, an 11-entry vector for 5 filaments, keys the H2C system presets never define. Fix: drop such all-nil keys from the diff entry and resize them to N `nil`s. A clean CLI slice doesn't prove the GUI will open a project; to test, `open -a BambuStudio file.3mf` while Studio is already running, then `screencapture -x` and read the dialog.

## OrcaSlicer H2C exports crash Bambu Studio (verified 2026-08-07)

Orca 2.5.0-dev (nightly, first H2C support) `.gcode` / `.gcode.3mf` exports segfault
Studio 02.08.01.55 on open — EXC_BAD_ACCESS in `GCodeProcessor` (`process_filament_change`
null `m_nozzle_group_result` / `get_machine_config_idx` indexing empty `extruder_types`).
Root cause: Studio's producer whitelist only accepts "generated by BambuStudio" (all other
producers are commented out in `GCodeProcessor::Producers`); Orca's "generated by OrcaSlicer"
header means `process_file` resets state, skips the CONFIG_BLOCK apply, and the H2-series
dual-extruder arrays stay empty until the first `T`/`G1` dereferences them.

Fix (verified in GUI): rewrite the producer line to `; generated by BambuStudio 02.08.01.55`.
For `.gcode.3mf` that's the line inside `Metadata/plate_*.gcode`, and `plate_*.gcode.md5`
must be regenerated (uppercase hex MD5 of raw bytes). `scripts/fix_orca_h2c_for_studio.py`
(this skill) does both, plus syncs `project_settings.config` `filament_map` to
`slice_info.config`'s `filament_maps` — Orca writes `["1","1"]` there even when the plate
was actually sliced onto the left head (`filament_maps "2 1"`, Auto For Flush).

Debug techniques that paid off: parse `~/Library/Logs/DiagnosticReports/BambuStudio-*.ips`
(JSON after line 1; faultingThread frames are symbolized) instead of re-crashing blind, and
crash-test GUI-only load paths headlessly via `open -a BambuStudio <file>` + polling for new
.ips files. Caveat: the open event is dropped when the app is cold-starting — "no crash" only
counts if Studio was already running. Studio also pops a benign "generated by a newer
version, values replaced" dialog for Orca-only enum values (`rectilinear` → zig-zag etc.).

Gotcha found the same day: Orca's calibration wizard slices with whatever machine variant the
printer dropdown has — check `; printer_variant` in the export before trusting a calibration
(a 10–40 mm³/s max-flow test sliced against the 0.2-nozzle profile is garbage on 0.4 hardware).

Second failure mode (same day, PETG/0.6 High Flow export): with the producer patched, Studio
instead showed "Failed to process the G-code file ... from previous 3mf" — a caught exception
in `Print::export_gcode_from_previous_file`, which re-runs a FRESH GCodeProcessor whose only
3mf-derived input is the nozzle-group context rebuilt from `slice_info.config`. Orca's
new-format markers (`<nozzle id="1" extruder_id="2" .../>` + `group_id` on `<filament>`) with a
single-entry `filament_maps "2"` (one filament on the left head) produce a context Studio's
processing throws on; the PLA/Standard file's `filament_maps "2 1"` shape survived. Bisected
via A/B hybrid 3mfs — swapping gcode body/config did nothing; wrapper metadata was the trigger.
Fix (in the fixer script): strip the `<nozzle>` element + `group_id` attrs from slice_info so
Studio takes its backward-compat path (extruder count from `nozzle_diameters`, see
`MultiNozzleUtils.cpp` nozzle-list builder). Verified: PETG 0.6 High Flow file then loads.
Also: Studio 02.08 frequently crashes ON QUIT (malloc "pointer being freed was not allocated")
— ignore shutdown .ips reports when counting load-crash evidence.

## Multi-colour painting a model programmatically (verified on Studio 02.09.02.62)

**Design first:** read `references/paint-design.md` before choosing colours or graphics.

Jonas's colour setup: one fixed filament on the LEFT nozzle + one AMS (4 slots) on the RIGHT
nozzle = 5 slots. The right side has a hotend rack (3 x 0.6 HF besides a 0.2 and 0.8), so
right-side swaps are hotend changes, not purges. `filament_map` values: 1 = left, 2 = right.

**Format.** Studio's paint brush writes `paint_color="<hex>"` on each `<triangle>` in
`3D/Objects/object_N.model` (TriangleSelector bitstream, `bbs_3mf.cpp` MMU_SEGMENTATION_ATTR).
Nibbles are written in reverse (last hex char = first nibble), bits LSB-first:
- unsplit leaf, state s: s<3 -> one nibble `s<<2` (s=1 "4", s=2 "8"); s>=3 -> nibble `0b1100`
  then `s-3` -> "0C" (3), "1C" (4), "2C" (5). State = filament slot; 0/absent = object's filament.
- split: nibble `split_sides | special_side<<2`; 4-way split is `3`, children follow in REVERSE
  order c3,c2,c1,c0 with c0=(v0,m01,m20) c1=(m01,v1,m12) c2=(m12,v2,m20) c3=(m01,m12,m20)
  (`TriangleSelector::perform_split` case 3). Arbitrary depth loads fine, so patterns on big flat
  triangles are done by recursive subdivision.
- Triangle order = file order (no reindexing on load). Mirrored instances share the mesh paint.

**Tooling** in `scripts/mmu_paint/` (copy it to the scratchpad, `uv venv && uv pip install numpy
scipy numba pillow`):
- `meshlib.py`: load a 3MF object member or an STL, connected components (one per print-in-place
  part), normals, a z-buffer renderer for previews.
- `painter.py`: encoder with a decoder self-check, adaptive subdivision, `paint_mesh(V, F, design)`
  for a design object with `classify(t) -> (ctx, patterned)` and `color(points, ctx) -> states`,
  and `FaceField` (rasterised face set + inside distance, to place decorations clear of edges).
- `patterns.py`: one stitch grid for every motif, charts (eight-petal rose, lice, diamond
  lattice, quincunx, side checks), whole-stitch placement near edges, and `Outline` (arc-length
  stitch columns around a silhouette, for wall patterns).
- `cutmesh.py`: re-triangulate along planes so colour boundaries become mesh edges.
- `project3mf.py paint`: paint (and re-meshed objects) into a copy of an existing project.
  `project3mf.py build`: a new project around a mesh that came as an STL, with the print settings
  of a template project (any project synced to Jonas's printer). Both set display colours, the
  manual filament map and the paint depth.
- `gcode_view.py` + `gcode_render.py`: toolpath top view and first layer by filament, from the
  G-code inside the sliced 3MF. This is the check that a pattern survives the nozzle.

A design (which part gets which colour, where the motifs sit) is model-specific code: keep it in
the project's folder, importing these modules.

**Workflow.** Load the mesh; name the parts from connected components; render top and bottom
views with an mm grid; find flat faces by normal plus a z histogram restricted to the part you
mean (a neighbouring part's face can sit 0.5 mm away); look from above at what stays visible,
since parts often cover each other's top faces; design; paint; render from several angles in the
planned colours and in greyscale; write the project; slice with the CLI; render the G-code; read
per-layer tool changes from the G-code (`; Z_HEIGHT:` + the filament switches). On the H2C every
switch is a `T<n> H-1` line (n = slot - 1); `M620 S<n>A` appears only for AMS loads, so a parser
keyed on M620 mislabels colours. Unwrap wall toolpaths onto (arc length, z) to see a wall pattern
as printed; split long moves first, single-colour layers are a few long segments.

**Cost model.** Print time follows how many filaments share a LAYER, not painted area: a layer
with k colours costs about k-1 changes. Studio estimates ~60 s per change on the H2C; a forum
stopwatch test measured 40-45 s end to end, the hotend swap itself under ~14 s
([forum](https://forum.bambulab.com/t/h2c-vortex-toolhead-change-times/241465)). Changes are
purge-free only while every filament has its own hotend.
- Jonas does not mind long prints (2026-12-13: "the H2C is a workhorse, be more ambitious"): don't
  trade a design for time; report the time and the change count instead. A deck box body with a
  patterned wall band and lattice panels on every layer came to 10 h and ~450 changes.
- With five colours on the H2C (one left, four in the AMS, three 0.6 HF hotends on the right) two
  AMS filaments share a hotend; give that pair to colours that never meet on a layer. The map
  decides time too: the dominant colour alone on the left nozzle cut a striped body from 13 h 23 to
  10 h 58.
- Horizontal stripes are layer-aligned and cheap; a stripe painted through the whole wall (inner
  surfaces too) prints as single-colour layers.

**CLI gotchas.** Manual filament map in the project (`filament_map_mode` "Manual") segfaults
the CLI (exit 139, `CLI::run`) unless you also pass `--filament-map-mode Manual --filament-map
"1,2,2,2,2"` (it reads `filament_map` from CLI-only config). The GUI reads the plate's
`filament_maps` instead, and opens a programmatic manual map fine (Studio 02.09; it survives a
filament sync and save). CLI thumbnails render uncoloured, so they prove nothing about paint.
On a multi-plate project with a manual map, `--slice 0` fails ("Group error in manual mode")
whatever the map; `--slice N` per plate works. Each plate needs its own prime tower position
(`wipe_tower_x`/`wipe_tower_y`, one entry per plate, plate-local) inside both nozzles' reach
(`extruder_printable_area`), or the plate fails "G-code in unprintable area of multi-extruder
printers".

**Moving a project to another printer.** Plates sit on a grid with a stride of 1.2 x the bed
(Studio's plate gap): plate i (0-based) has its origin at (col x 1.2 x bed width, -row x 1.2 x bed
depth), cols = ceil(sqrt(plates)). Build items keep their old printer's positions, so re-place each
item's translation on the new grid, or objects land off their plates. To swap in synced settings,
replace `project_settings.config` with a synced project's and keep the object, plate and
per-object metadata of the source. A user preset's `nil` per-variant values mean "inherit": resolve
them from the parent system preset (`inherits`), or the template's old value stays (a silk slot
kept 7.5 mm³/s instead of 12).

**Pitfalls.**
- Strokes narrower than ~3 mm print as two outline loops with a gap at 0.6 mm; below ~1.8 mm
  only outlines. Dilate lettering ~0.5 mm before painting.
- Decorations near an edge get eaten by rim or seam bands: auto-place them with the `FaceField`
  distance (slide until the whole shape clears the band + margin), not by hand coordinates.
- Vertex/centroid sampling misses a band thinner than the triangle containing it. Half-plane
  boundaries are safe (a crossing line always splits the vertices); thin bands need the
  `varies` hook or forced subdivision of patterned faces (`force_edge`).
- Collapse four identical children back into one leaf, or the strings bloat.
- **Syncing filaments in Studio can merge painted colours.** The sync rewrites every painted
  state to the printer's slot order by its own matching, and two project colours can land on one
  slot (a silk gold went to silk red; the gold slot ended up unused, with no warning). After
  Jonas syncs, compare per-state triangle counts before and after; to repair, remap the pre-sync
  paint to the synced slot order (`painter.remap_states`) and write it into the synced file
  (triangle order survives a Studio save). Best avoided by writing projects in the printer's
  slot order with its colours, taken from a recently synced project.
- **Paint on sloped faces can stall the slicer for an hour or more.** Studio projects every
  painted leaf triangle that is neither flat nor vertical onto the layers it spans
  (`mmu_segmentation_top_and_bottom_layers`), unions the result and runs `opening_ex`; with a
  million or so slivers, Clipper's `BuildIntersectList` runs single-threaded with no log output,
  and the GUI stalls the same way. The trigger is colour bands crossing long thin triangles on
  curved or sloped faces (an extruded rail is often one triangle pair end to end), which the
  painter shreds into tiny leaves. Fix: `cutmesh.py` along the band boundaries, then colour each
  triangle whole from its centroid; a 79-minute slice dropped to under a minute with the same
  print. Diagnose a slow slice with `sample <pid> 3` (read the busy thread), then slice probe
  files that keep only one surface class's paint (flat top, flat bottom, sloped, per part) on
  the idle cores.
- **Dense paint on a flat face stalls the slicer too.** Lettering and a lattice painted on a lid
  printed face down (about 900k leaves, most from the fan of sliver triangles CAD exports for a
  rounded rectangle) ran over ten minutes single-threaded without finishing. Put artwork on flat
  faces in as flush inlay parts instead: rasterise the 2D masks, trace them (scikit-image
  `find_contours`, even-odd union in shapely), extrude 0.6-0.7 mm into the face with manifold3d,
  and add each as a `normal_part` of the object with its own filament. Later parts win where
  volumes overlap, so they need no boolean against the body; that lid sliced in one second, and
  each part shows in Studio's object list where Jonas can recolour it. Clip the parts to the flat
  face shrunk by ~0.6 mm, or they poke out of the edge fillet.
  The same route works for artwork on flat vertical walls (a deck caddy's side and back panels,
  2026-12): build the art as shapely vector shapes in panel coordinates, resolve each filament's
  visible region per panel, extrude 1.2 mm into the wall and start the part 0.02 mm proud of the
  face so part and body never share a surface. Four parts, 1,377 changes, sliced in 5 s. Check
  the wall behind is thicker than the inlay. Studio labels the body's contour behind an inlay
  "Outer wall" too, so a G-code unwrap must keep only segments within ~0.5 mm of the outer face.
- Blender renders of a design (5.3): the AgX view transform washes saturated filament colours
  out to pastels; `Khronos PBR Neutral` keeps the slot hexes close. `ShaderNodeWaveTexture` no
  longer exists there; build stripes from Separate XYZ → Math sine.
- Faces that only touch a band boundary (sharing its z) are outside it: test overlap with a small
  inward tolerance, or the faces above and below the band take its context.

**Paint depth.** `mmu_segmented_region_max_width` (mm, 0 = unlimited, the default in Jonas's
projects) limits how far a painted colour reaches into the part from its surface;
`mmu_segmented_region_interlocking_depth` alternates a shallower depth on every other layer so
regions key into each other (ignored when 0, deeper than max width, or with beam interlocking)
([Orca wiki](https://www.orcaslicer.com/wiki/print_settings/multimaterial/multimaterial_settings_advanced)).
With 0, Studio splits each layer's interior among the colours of the nearest walls, so a dark
part's colour can fill the core right under a light top skin and tint it. 3 mm keeps colours near
their surfaces and leaves the core in the object's filament, for a few minutes of print time and
the same number of tool changes; set it with `project3mf.py --paint-depth 3`.

**Other routes (web search 2026-12-07), and why direct paint won.**
- OBJ with per-vertex colours (`v x y z r g b`): Studio's import shows an "Import Color" dialog
  that quantises to N filaments ([wiki](https://wiki.bambulab.com/en/software/bambu-studio/import_obj)).
  Textures/MTL are ignored, so bake textures to vertex colours first (Blender). Good for
  organic, texture-driven colouring of a model you start fresh; resolution is limited by mesh
  density and it creates a new project rather than painting an existing one.
- Standard 3MF colour groups/materials from other tools load as "geometry only" in Studio.
- Third-party tools: [pimpmy3mf](https://github.com/jjjrmy/pimpmy3mf) (images to painted
  Bambu projects via the Studio CLI), [ColorSplit3mf](https://github.com/mocsy/ColorSplit3mf)
  (split painted 3MF per colour), PrintPal's commercial painter/OBJ converter, and a
  [paint_color decoding write-up](https://dev.to/bubudong/how-bambu-studio-stores-multi-color-painting-in-a-3mf-decoding-paintcolor-in-the-browser-20n7).
  Some third-party descriptions of the encoding disagree; trust the TriangleSelector source above
  (validated by slicing: all five slots used in the expected amounts).
- For an existing Bambu project with crisp geometric patterns, writing `paint_color` directly
  keeps every project setting and gives sub-triangle detail; nothing found beats it.

## OpenSCAD notes

- Installed at `C:/Program Files/OpenSCAD/openscad.exe` (version 2021.01)
- CLI rendering: `openscad -o output.stl input.scad`
- Outputs **ASCII STL** by default -- any STL parser must handle both ASCII and binary
- Has excellent built-in `text()` function for 3D text generation (uses system fonts)
- Braces in OpenSCAD code (`{`, `}`) conflict with Python's `.format()` -- use f-strings with doubled braces or string concatenation instead

## Python + 3MF gotchas

### Do NOT use xml.etree.ElementTree for 3MF

Python's ElementTree mangles namespace prefixes (`ns0:UUID` instead of `p:UUID`), producing files Bambu Studio rejects or loads incorrectly. Use string-based XML generation instead.

### OpenSCAD ASCII STL detection

Check for `solid` keyword at start AND `facet` within first 1000 bytes. Some binary STLs happen to start with `solid` in the header, so checking both avoids misdetection.

## Existing projects

### Filament swatch generator

A working script at `C:/Users/jonas/Desktop/bambu/Filament Swatch/generate_swatches.py` generates multi-color filament sample swatches.

```bash
cd "C:/Users/jonas/Desktop/bambu/Filament Swatch"
python generate_swatches.py "PLA Matte,BambuLab,Black" "PETG HF,BambuLab,White"
```

Each argument is `"Type,Producer,Color"`. Produces a 3MF with:

- Extruder 1 = text (black)
- Extruder 2+ = one per swatch body

Options: `-o filename.3mf`, `--keep` (preserve temp files), `--openscad /path`

The swatch design: 100x36x2mm card. Left half has 9 rectangle cutouts at varying depths (0.2-1.8mm) showing filament at different thicknesses. Right half has text area for producer/type/color labels in Arial Bold, auto-sized to fit.

## Geometry-only import silently strips custom G-code (verified 2026-08-07, v02.08.01.55)

A 3MF with the `Application: BambuStudio-*` tag but NO loadable
`Metadata/project_settings.config` triggers Plater's "The 3mf is generated by old Bambu
Studio, load geometry data only." dialog (`load_config && config_loaded.empty()`), and the
geometry-only path **skips `plates_custom_gcodes` adoption** — per-layer custom G-code is
silently dropped. The CLI does NOT reproduce this (no CheckVersion strategy, no dialog):
CLI slicing shows the markers working while every GUI open loses them. Consequences:

- "Markers ride along without embedded settings" is FALSE for GUI users. Every project
  export must embed a COMPLETE project_settings.config.
- A partial config is no fix: Plater applies it over `FullPrintConfig::defaults()`, so
  missing keys become slicer defaults, not the user's presets.
- Also stamp the settings `version` key (a template save carries its own old version).

Per-nozzle H2C variants (formeriet `packages/bambu-project`, `flatten-settings.mjs`):
flatten the machine-variant + standard-process inheritance chains, diff against the
collapsed 0.4 template, adapt arities. Two traps found the hard way:

- **Never let the diff carry `*gcode*` keys**: the machine chains bottom out in
  BambuStudio's built-in defaults (Ender-style prime line at hardcoded 205 °C, X1-style
  end block), not the real machine G-code — the template save's genuine blocks must win.
- **Rewrite `print_compatible_printers`** to the variant machine name, or slicing fails
  with "process not compatible with printer".

Flow contract note: deposited cross-section is Slic3r's rounded rectangle
`(w−h)·h + π(h/2)²` (measured via E-per-mm in sliced G-code, all nozzles within 1–2 %) —
naive `w×h` overstates volumetric flow by ~11 %.

## layer_config_ranges.xml — per-height PrintRegionConfig that actually slices (2026-08-07)

Format (parsed unconditionally, unlike custom G-code): `<objects><object id="N">` where N is
the **1-based model object index** (not the 3MF object id), then
`<range min_z=".." max_z=".."><option opt_key="..">value</option></range>`. Three rules paid
for in debugging:

- Only PrintRegionConfig keys survive (speeds, widths); `nozzle_temperature` parses and is
  silently dropped (why temp towers need per-layer M104 instead).
- **Every range must include `layer_height`** — Slicing.cpp does
  `option("layer_height")->getFloat()` with no null check → exit-139 segfault in
  `layer_height_profile_from_ranges` on ranges without it. The GUI's range editor always
  adds one; programmatic writers must too.
- **Vector options need the machine's FULL combo arity** (per-nozzle — 5 on H2C 0.6, 4 on
  0.2/0.4/0.8; see the arity rules above): `outer_wall_speed` is
  ConfigOptionFloatsNullable; a bare "78" deserializes to a 1-slot vector, the
  extruder-variant lookup misses, and the range silently falls back to the global value
  (no error, wrong print). A 4-slot "78,78,78,78" on the 0.6 machine fails the same way
  AFTER printer sync (the missing (2,HF) combo gets the system preset's speed). Serialize
  one value per combo: "78,78,78,78,78" on 0.6.
- Spiral/vase mode refuses ranges outright: "The spiral vase mode does not work when an
  object contains regions with different print settings" — choose one.

Also: Studio's preview simulates M104 (Temperature view shows bands) but NOT M220 feedrate
factors — an M220-based speed tower previews as constant flow even though firmware steps it.
For preview-true speed steps, use ranges. Reference: formeriet `packages/tool-flow-tower`.
