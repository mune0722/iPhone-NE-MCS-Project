"""エンティティのルートテーブル(loot_table/entities/**)を server/internal/loot/entities.json.gz にまとめる。

    python3 tools/gen_loot_entities.py /home/claude/vanilla/gen-data/data/minecraft server/internal/loot/entities.json.gz
"""
import glob
import gzip
import json
import os
import sys

src, dst = sys.argv[1], sys.argv[2]
base = f"{src}/loot_table/entities"
out = {}
for p in sorted(glob.glob(f"{base}/**/*.json", recursive=True)):
    name = "minecraft:entities/" + os.path.splitext(os.path.relpath(p, base))[0]
    with open(p) as f:
        out[name] = json.load(f)
with gzip.open(dst, "wt", compresslevel=9) as f:
    json.dump(out, f, separators=(",", ":"))
print(len(out))
