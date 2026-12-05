# 液体の判定で使うブロックタグ(washed_away_by_fluids)を、バニラの jar から展開して Go のファイルにする。
#   python3 tools/gen_fluid_tags.py /home/claude/vanilla/versions/26.3/server-26.3.jar server/internal/fluid/tags_gen.go
import json, sys, zipfile

jar, out = sys.argv[1], sys.argv[2]
z = zipfile.ZipFile(jar)

def tag(name, seen=None):
    seen = seen or set()
    if name in seen:
        return []
    seen.add(name)
    d = json.loads(z.read(f"data/minecraft/tags/block/{name}.json"))
    r = []
    for v in d["values"]:
        v = v["id"] if isinstance(v, dict) else v
        if v.startswith("#minecraft:"):
            r += tag(v[len("#minecraft:"):], seen)
        else:
            r.append(v)
    return r

names = sorted(set(tag("washed_away_by_fluids")))
with open(out, "w") as f:
    f.write("// このファイルは tools/gen_fluid_tags.py が作った。手で直さないこと。\n")
    f.write("package fluid\n\n")
    f.write("// washedAwayNames は、液体に押し流される(液体を含める)ブロックタグ washed_away_by_fluids を展開した一覧。\n")
    f.write("var washedAwayNames = []string{\n")
    for n in names:
        f.write(f'\t"{n}",\n')
    f.write("}\n")
print(len(names), "blocks")
