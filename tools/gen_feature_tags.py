"""地物の配置(server/internal/worldgen/feature)が使うブロック・流体のタグを、他タグへの参照を展開して 1 つの gzip JSON にする。
使い方:
  python3 tools/gen_feature_tags.py /home/claude/vanilla/gen-data/data/minecraft/tags server/internal/worldgen/feature/tags.json.gz
出力: {"block": {"stone_ore_replaceables": ["minecraft:stone", ...], ...}, "fluid": {...}}(タグ名は minecraft: なし、値は minecraft: 付き)
"""
import gzip, json, os, sys

root, out = sys.argv[1], sys.argv[2]

def load_kind(kind):
    d = os.path.join(root, kind)
    cache = {}
    def res(n):
        if n in cache:
            return cache[n]
        cache[n] = []
        p = os.path.join(d, n + ".json")
        r = []
        if os.path.exists(p):
            for v in json.load(open(p))["values"]:
                if isinstance(v, dict):
                    v = v["id"]
                if v.startswith("#"):
                    for x in res(v[1:].replace("minecraft:", "")):
                        if x not in r:
                            r.append(x)
                else:
                    if not v.startswith("minecraft:"):
                        v = "minecraft:" + v
                    if v not in r:
                        r.append(v)
        cache[n] = r
        return r
    names = []
    for r_, _, fs in os.walk(d):
        for f in fs:
            if f.endswith(".json"):
                names.append(os.path.relpath(os.path.join(r_, f), d)[:-5].replace(os.sep, "/"))
    return {n: res(n) for n in sorted(names)}

data = {"block": load_kind("block"), "fluid": load_kind("fluid")}
with gzip.GzipFile(out, "wb", mtime=0) as g:
    g.write(json.dumps(data, sort_keys=True, separators=(",", ":")).encode())
print({k: len(v) for k, v in data.items()})
