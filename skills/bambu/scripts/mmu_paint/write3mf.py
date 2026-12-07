"""Write the painted project: copy every original entry, inject paint_color into the four
mesh files, and set display colours for the five filament slots. If the pickle carries
hand_V/hand_F (a re-triangulated hand, cutmesh.py), the hand meshes are rewritten with it."""
import sys, zipfile, pickle, re, json

SRC = sys.argv[1]
DST = sys.argv[2]
COLORS = sys.argv[3].split(",") if len(sys.argv) > 3 else None
paint = pickle.load(open(sys.argv[4] if len(sys.argv) > 4 else "paint_full.pkl", "rb"))
MESH = {"3D/Objects/object_1.model": paint["hand"], "3D/Objects/object_3.model": paint.get("hand_left", paint["hand"]),
        "3D/Objects/object_2.model": paint["thumb"], "3D/Objects/object_4.model": paint["thumb"]}
TRI = re.compile(rb'^(\s*<triangle v1="\d+" v2="\d+" v3="\d+")(/>)$')


def inject(data, strings):
    lines = data.split(b"\n")
    k = 0
    for i, ln in enumerate(lines):
        m = TRI.match(ln)
        if m:
            s = strings[k]
            if s:
                lines[i] = m.group(1) + b' paint_color="' + s.encode() + b'"' + m.group(2)
            k += 1
    assert k == len(strings), (k, len(strings))
    return b"\n".join(lines)


HAND_FILES = ("3D/Objects/object_1.model", "3D/Objects/object_3.model")


def remesh(data, V, F, strings):
    """Replace the <vertices> and <triangles> blocks; everything else stays byte-identical."""
    txt = data.decode()
    i0, i1 = txt.index("<vertices>"), txt.index("</vertices>")
    j0, j1 = txt.index("<triangles>"), txt.index("</triangles>")
    ind = "\n     "
    verts = "".join(f'{ind}<vertex x="{x:.7f}" y="{y:.7f}" z="{z:.7f}"/>' for x, y, z in V)
    tris = "".join(f'{ind}<triangle v1="{a}" v2="{b}" v3="{c}"' + (f' paint_color="{s}"' if s else "") + "/>"
                   for (a, b, c), s in zip(F, strings))
    out = txt[:i0 + 10] + verts + "\n    " + txt[i1:j0 + 11] + tris + "\n    " + txt[j1:]
    return out.encode()


def recolor(data):
    """Textual swap of the two colour arrays so the rest of the file stays byte-identical."""
    txt = data.decode()
    for key in ("filament_colour", "filament_multi_colour"):
        pat = re.compile(r'("' + key + r'": \[)([^\]]*)(\])')
        m = pat.search(txt)
        assert m and m.group(2).count('"') == 10, key
        indent = re.search(r'\n(\s*)"', m.group(2)).group(1)
        body = ",".join('\n' + indent + '"' + c + '"' for c in COLORS) + "\n" + indent[:-4]
        txt = txt[:m.start(2)] + body + txt[m.end(2):]
    # filament 1 on the fixed left nozzle, 2-5 on the right (AMS) nozzle
    m = re.search(r'("filament_map": \[)([^\]]*)(\])', txt)
    assert m.group(2).count('"') == 10
    body = m.group(2)
    vals = re.findall(r'"\d+"', body)
    newvals = ['"1"', '"2"', '"2"', '"2"', '"2"']
    for old, new in zip(vals, newvals):
        body = body.replace(old, "@@" + new[1:-1] + "@@", 1)
    body = re.sub(r"@@(\d+)@@", r'"\1"', body)
    txt = txt[:m.start(2)] + body + txt[m.end(2):]
    txt = txt.replace('"filament_map_mode": "Auto For Flush"', '"filament_map_mode": "Manual"', 1)
    d = json.loads(txt)
    assert d["filament_map"] == ["1", "2", "2", "2", "2"] and d["filament_map_mode"] == "Manual"
    return txt.encode()


zin = zipfile.ZipFile(SRC)
N_HAND = zin.read("3D/Objects/object_1.model").count(b"<triangle ")
with zipfile.ZipFile(DST, "w", zipfile.ZIP_DEFLATED) as zout:
    for info in zin.infolist():
        data = zin.read(info.filename)
        if info.filename in HAND_FILES and "hand_V" in paint:
            data = remesh(data, paint["hand_V"], paint["hand_F"], MESH[info.filename])
        elif info.filename in MESH:
            data = inject(data, MESH[info.filename])
        elif info.filename == "Metadata/project_settings.config" and COLORS:
            data = recolor(data)
        elif info.filename == "Metadata/model_settings.config":
            t = data.decode()
            t = t.replace('<metadata key="filament_map_mode" value="Auto For Flush"/>', '<metadata key="filament_map_mode" value="Manual"/>')
            t = t.replace('<metadata key="filament_maps" value="1 1 1 1 1"/>', '<metadata key="filament_maps" value="1 2 2 2 2"/>')
            assert 'value="1 2 2 2 2"' in t and 'value="Manual"' in t
            if "hand_F" in paint:  # face counts of the two hand objects
                assert t.count(f'face_count="{N_HAND}"') == 4, N_HAND
                t = t.replace(f'face_count="{N_HAND}"', f'face_count="{len(paint["hand_F"])}"')
            data = t.encode()
        zout.writestr(info, data, compress_type=zipfile.ZIP_DEFLATED)
print("wrote", DST)
