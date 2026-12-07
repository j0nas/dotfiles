"""Write the painted project: copy every original entry, inject paint_color into the four
mesh files, and set display colours for the five filament slots."""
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
with zipfile.ZipFile(DST, "w", zipfile.ZIP_DEFLATED) as zout:
    for info in zin.infolist():
        data = zin.read(info.filename)
        if info.filename in MESH:
            data = inject(data, MESH[info.filename])
        elif info.filename == "Metadata/project_settings.config" and COLORS:
            data = recolor(data)
        elif info.filename == "Metadata/model_settings.config":
            t = data.decode()
            t = t.replace('<metadata key="filament_map_mode" value="Auto For Flush"/>', '<metadata key="filament_map_mode" value="Manual"/>')
            t = t.replace('<metadata key="filament_maps" value="1 1 1 1 1"/>', '<metadata key="filament_maps" value="1 2 2 2 2"/>')
            assert 'value="1 2 2 2 2"' in t and 'value="Manual"' in t
            data = t.encode()
        zout.writestr(info, data, compress_type=zipfile.ZIP_DEFLATED)
print("wrote", DST)
