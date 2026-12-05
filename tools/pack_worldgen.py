"""バニラのデータ生成器が出力した worldgen/ 以下の JSON を 1 つの gzip JSON にまとめる。

使い方:
  java -DbundlerMainClass=net.minecraft.data.Main -jar server.jar --server --output gen-data
  python3 tools/pack_worldgen.py gen-data/data/minecraft/worldgen server/internal/worldgen/data/worldgen.json.gz
キーは "density_function/overworld/continents" のような拡張子なしの相対パス。
"""
import gzip, json, os, sys

root, out = sys.argv[1], sys.argv[2]
d = {}
for r, _, fs in os.walk(root):
    for f in fs:
        if f.endswith(".json"):
            p = os.path.join(r, f)
            d[os.path.relpath(p, root)[:-5].replace(os.sep, "/")] = json.load(open(p))
with gzip.GzipFile(out, "wb", mtime=0) as g:
    g.write(json.dumps(d, sort_keys=True, separators=(",", ":")).encode())
print(len(d), "files")
