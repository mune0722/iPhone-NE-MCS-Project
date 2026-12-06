"""バイオームタグ(data/minecraft/tags/worldgen/biome)を、入れ子を展開して 1 つの gzip JSON にまとめる。
使い方: python3 tools/gen_biome_tags.py /home/claude/vanilla/gen-data/data/minecraft/tags/worldgen/biome server/internal/worldgen/structure/biometags.json.gz
キーは "has_structure/village_plains" のような拡張子なしの相対パス、値はバイオーム名(minecraft: なし)の昇順。
"""
import gzip, json, os, sys

root, out = sys.argv[1], sys.argv[2]
raw = {}
for r, _, fs in os.walk(root):
    for f in fs:
        if f.endswith(".json"):
            p = os.path.join(r, f)
            raw[os.path.relpath(p, root)[:-5].replace(os.sep, "/")] = json.load(open(p))["values"]

def expand(k, seen=()):
    res = set()
    for v in raw[k]:
        if isinstance(v, dict):
            v = v["id"]
        v = v.replace("minecraft:", "")
        if v.startswith("#"):
            res |= expand(v[1:], seen + (k,))
        else:
            res.add(v)
    return res

d = {k: sorted(expand(k)) for k in raw}
with gzip.GzipFile(out, "wb", mtime=0) as g:
    g.write(json.dumps(d, sort_keys=True, separators=(",", ":")).encode())
print(len(d), "tags")
