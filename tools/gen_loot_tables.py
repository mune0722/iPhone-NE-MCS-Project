"""ブロック・エンティティ以外のルートテーブル(chests・gameplay・archaeology など)を server/internal/loot/tables.json.gz にまとめる。

    python3 tools/gen_loot_tables.py /home/claude/vanilla/gen-data/data/minecraft server/internal/loot/tables.json.gz
"""
import glob
import gzip
import json
import os
import sys

src, dst = sys.argv[1], sys.argv[2]
base = f"{src}/loot_table"
out = {}
for p in sorted(glob.glob(f"{base}/**/*.json", recursive=True)):
    rel = os.path.splitext(os.path.relpath(p, base))[0]
    if rel.startswith("blocks/") or rel.startswith("entities/"):
        continue
    with open(p) as f:
        out["minecraft:" + rel] = json.load(f)
with gzip.open(dst, "wt", compresslevel=9) as f:
    json.dump(out, f, separators=(",", ":"))
print(len(out))
