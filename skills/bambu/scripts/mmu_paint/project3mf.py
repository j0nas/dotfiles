"""Write painted meshes into Bambu Studio projects.

  project3mf.py paint SRC.3mf DST.3mf PAINT.pkl [options]
      Copy an existing project and add paint. PAINT.pkl maps object members to paint:
      {"3D/Objects/object_1.model": strings, ...}, or {member: {"strings", "V", "F"}} to replace
      that member's mesh too (a re-triangulated mesh, cutmesh.py); face counts are updated.
  project3mf.py build TEMPLATE.3mf DST.3mf PAINT.pkl --name NAME [--title T] [--at X,Y] [options]
      New single-object project around a mesh that came without one (an STL), with the
      template project's print settings. PAINT.pkl = {"strings", "V", "F"}. The template's
      objects, thumbnails and model metadata are left out.

options: --colors "#hex,..." (display colour per slot; same count as the project's filaments)
         --filament-map 1,2,2,2,2 (nozzle per slot, 1 = left; sets the manual map)
         --paint-depth MM (mmu_segmented_region_max_width; 0 = unlimited)
Settings are edited textually so everything else stays byte-identical.
"""
import argparse, datetime, json, pickle, re, uuid, zipfile
import numpy as np

NS = ('xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02" '
      'xmlns:BambuStudio="http://schemas.bambulab.com/package/2021" '
      'xmlns:p="http://schemas.microsoft.com/3dmanufacturing/production/2015/06" requiredextensions="p"')
TRI = re.compile(rb'^(\s*<triangle v1="\d+" v2="\d+" v3="\d+")(/>)$')
U = lambda: str(uuid.uuid4())
esc = lambda s: s.replace("&", "&amp;").replace('"', "&quot;").replace("<", "&lt;")


def _list(txt, key, values):
    m = re.search(r'("' + key + r'": \[)([^\]]*)(\])', txt)
    assert m, key
    old = re.findall(r'"[^"]*"', m.group(2))
    assert len(old) == len(values), (key, len(old), len(values))
    indent = re.search(r'\n(\s*)"', m.group(2)).group(1)
    body = ",".join("\n" + indent + '"' + v + '"' for v in values) + "\n" + indent[:-4]
    return txt[:m.start(2)] + body + txt[m.end(2):]


def edit_settings(txt, a):
    if a.colors:
        cols = a.colors.split(",")
        for key in ("filament_colour", "filament_multi_colour"):
            if f'"{key}"' in txt:
                txt = _list(txt, key, cols)
    if a.filament_map:
        txt = _list(txt, "filament_map", a.filament_map.split(","))
        txt = re.sub(r'"filament_map_mode": "[^"]*"', '"filament_map_mode": "Manual"', txt, count=1)
    if a.paint_depth is not None:
        txt, n = re.subn(r'"mmu_segmented_region_max_width": "[^"]*"',
                         f'"mmu_segmented_region_max_width": "{a.paint_depth:g}"', txt)
        assert n == 1
    json.loads(txt)
    return txt


def plate_map(t, a):
    if a.filament_map:
        t = re.sub(r'<metadata key="filament_map_mode" value="[^"]*"/>',
                   '<metadata key="filament_map_mode" value="Manual"/>', t)
        t = re.sub(r'<metadata key="filament_maps" value="[^"]*"/>',
                   f'<metadata key="filament_maps" value="{a.filament_map.replace(",", " ")}"/>', t)
    return t


def mesh_xml(V, F, strings, ind="     "):
    verts = "\n".join(f'{ind}<vertex x="{x:.7f}" y="{y:.7f}" z="{z:.7f}"/>' for x, y, z in V)
    tris = "\n".join(f'{ind}<triangle v1="{p}" v2="{q}" v3="{r}"' + (f' paint_color="{s}"' if s else "") + "/>"
                     for (p, q, r), s in zip(F, strings))
    return verts, tris


def inject(data, strings):
    lines = data.split(b"\n")
    k = 0
    for i, ln in enumerate(lines):
        m = TRI.match(ln)
        if m:
            if strings[k]:
                lines[i] = m.group(1) + b' paint_color="' + strings[k].encode() + b'"' + m.group(2)
            k += 1
    assert k == len(strings), (k, len(strings))
    return b"\n".join(lines)


def remesh(data, V, F, strings):
    txt = data.decode()
    i0, i1 = txt.index("<vertices>") + len("<vertices>"), txt.index("</vertices>")
    j0, j1 = txt.index("<triangles>") + len("<triangles>"), txt.index("</triangles>")
    verts, tris = mesh_xml(V, F, strings)
    return (txt[:i0] + "\n" + verts + "\n    " + txt[i1:j0] + "\n" + tris + "\n    " + txt[j1:]).encode()


def cmd_paint(a):
    paint = pickle.load(open(a.paint, "rb"))
    zin = zipfile.ZipFile(a.src)
    root = zin.read("3D/3dmodel.model").decode()
    new_counts = {}  # model_settings object id -> face count, for re-meshed members
    for member, p in paint.items():
        if isinstance(p, dict) and "F" in p:
            for oid, body in re.findall(r'<object id="(\d+)"[^>]*>(.*?)</object>', root, re.S):
                if f'p:path="/{member}"' in body:
                    new_counts[oid] = len(p["F"])
    with zipfile.ZipFile(a.dst, "w", zipfile.ZIP_DEFLATED) as zout:
        for info in zin.infolist():
            data = zin.read(info.filename)
            p = paint.get(info.filename)
            if isinstance(p, dict) and "F" in p:
                data = remesh(data, p["V"], p["F"], p["strings"])
            elif p is not None:
                data = inject(data, p["strings"] if isinstance(p, dict) else p)
            elif info.filename == "Metadata/project_settings.config":
                data = edit_settings(data.decode(), a).encode()
            elif info.filename == "Metadata/model_settings.config":
                t = plate_map(data.decode(), a)
                for oid, n in new_counts.items():
                    m = re.search(r'<object id="' + oid + r'">.*?</object>', t, re.S)
                    blk = re.sub(r'face_count="\d+"', f'face_count="{n}"', m.group(0))
                    t = t[:m.start()] + blk + t[m.end():]
                data = t.encode()
            zout.writestr(info, data, compress_type=zipfile.ZIP_DEFLATED)
    print("wrote", a.dst)


def cmd_build(a):
    p = pickle.load(open(a.paint, "rb"))
    V, F, S = p["V"], p["F"], p["strings"]
    lo, hi = V.min(0), V.max(0)
    ctr = (lo + hi) / 2
    px, py = (float(v) for v in a.at.split(","))
    tz = (hi[2] - lo[2]) / 2
    tr = f"1 0 0 0 1 0 0 0 1 {px:.6f} {py:.6f} {tz:.6f}"
    today = datetime.date.today().isoformat()
    verts, tris = mesh_xml(V - ctr, F, S)
    obj = (f'<?xml version="1.0" encoding="UTF-8"?>\n<model unit="millimeter" xml:lang="en-US" {NS}>\n'
           f' <metadata name="BambuStudio:3mfVersion">1</metadata>\n <resources>\n'
           f'  <object id="1" p:UUID="{U()}" type="model">\n   <mesh>\n    <vertices>\n{verts}\n    </vertices>\n'
           f'    <triangles>\n{tris}\n    </triangles>\n   </mesh>\n  </object>\n </resources>\n <build/>\n</model>')
    meta = "".join(f' <metadata name="{k}">{esc(v)}</metadata>\n' for k, v in
                   [("Title", a.title or a.name)] + ([("Designer", a.designer)] if a.designer else []))
    root = (f'<?xml version="1.0" encoding="UTF-8"?>\n<model unit="millimeter" xml:lang="en-US" {NS}>\n'
            f' <metadata name="Application">BambuStudio-02.09.02.62</metadata>\n'
            f' <metadata name="BambuStudio:3mfVersion">1</metadata>\n'
            f' <metadata name="CreationDate">{today}</metadata>\n <metadata name="ModificationDate">{today}</metadata>\n'
            f'{meta} <resources>\n  <object id="2" p:UUID="{U()}" type="model">\n   <components>\n'
            f'    <component p:path="/3D/Objects/object_1.model" objectid="1" p:UUID="{U()}" transform="1 0 0 0 1 0 0 0 1 0 0 0"/>\n'
            f'   </components>\n  </object>\n </resources>\n <build p:UUID="{U()}">\n'
            f'  <item objectid="2" p:UUID="{U()}" transform="{tr}" printable="1"/>\n </build>\n</model>')
    n = len(F)
    fmap = (a.filament_map or "").replace(",", " ")
    plate_meta = (f'    <metadata key="filament_map_mode" value="Manual"/>\n'
                  f'    <metadata key="filament_maps" value="{fmap}"/>\n') if fmap else ""
    settings = f'''<?xml version="1.0" encoding="UTF-8"?>
<config>
  <object id="2">
    <metadata key="name" value="{esc(a.name)}"/>
    <metadata key="extruder" value="1"/>
    <metadata face_count="{n}"/>
    <part id="1" subtype="normal_part" uuid="{U()}">
      <metadata key="name" value="{esc(a.name)}"/>
      <metadata key="matrix" value="1 0 0 0 0 1 0 0 0 0 1 0 0 0 0 1"/>
      <metadata key="source_object_id" value="0"/>
      <metadata key="source_volume_id" value="0"/>
      <metadata key="source_offset_x" value="{ctr[0]:.6f}"/>
      <metadata key="source_offset_y" value="{ctr[1]:.6f}"/>
      <metadata key="source_offset_z" value="{ctr[2]:.6f}"/>
      <mesh_stat face_count="{n}" edges_fixed="0" degenerate_facets="0" facets_removed="0" facets_reversed="0" backwards_edges="0"/>
    </part>
  </object>
  <plate>
    <metadata key="plater_id" value="1"/>
    <metadata key="plater_name" value=""/>
    <metadata key="locked" value="false"/>
{plate_meta}    <model_instance>
      <metadata key="object_id" value="2"/>
      <metadata key="instance_id" value="0"/>
      <metadata key="identify_id" value="100"/>
    </model_instance>
  </plate>
  <assemble>
   <assemble_item object_id="2" instance_id="0" transform="{tr}" offset="0 0 0" />
  </assemble>
</config>
'''
    rels = lambda target: ('<?xml version="1.0" encoding="UTF-8"?>\n<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">\n'
                           f' <Relationship Target="{target}" Id="rel-1" Type="http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel"/>\n</Relationships>')
    cut = ('<?xml version="1.0" encoding="utf-8"?>\n<objects>\n <object id="1">\n'
           '  <cut_id id="0" check_sum="1" connectors_cnt="0"/>\n </object>\n</objects>\n')
    tz_ = zipfile.ZipFile(a.src)
    files = {"[Content_Types].xml": tz_.read("[Content_Types].xml"), "_rels/.rels": rels("/3D/3dmodel.model"),
             "3D/3dmodel.model": root, "3D/_rels/3dmodel.model.rels": rels("/3D/Objects/object_1.model"),
             "3D/Objects/object_1.model": obj,
             "Metadata/project_settings.config": edit_settings(tz_.read("Metadata/project_settings.config").decode(), a),
             "Metadata/model_settings.config": settings, "Metadata/cut_information.xml": cut}
    for keep in ("Metadata/slice_info.config", "Metadata/filament_sequence.json"):
        files[keep] = tz_.read(keep)
    for name in tz_.namelist():  # project filament presets the settings may refer to
        if re.match(r"Metadata/filament_settings_\d+\.config", name):
            files[name] = tz_.read(name)
    with zipfile.ZipFile(a.dst, "w", zipfile.ZIP_DEFLATED) as z:
        for k, v in files.items():
            z.writestr(k, v)
    print("wrote", a.dst, "faces", n, "size", (hi - lo).round(1), "at", px, py)


ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
ap.add_argument("cmd", choices=["paint", "build"])
ap.add_argument("src")
ap.add_argument("dst")
ap.add_argument("paint")
ap.add_argument("--colors")
ap.add_argument("--filament-map")
ap.add_argument("--paint-depth", type=float)
ap.add_argument("--name", default="painted")
ap.add_argument("--title")
ap.add_argument("--designer")
ap.add_argument("--at", default="165,160", help="plate position of the object's centre, mm")
a = ap.parse_args()
cmd_paint(a) if a.cmd == "paint" else cmd_build(a)
