"""バニラのデータ生成器の出力から、ブロックのルートテーブルなどを 1 つにまとめて埋め込み用に書き出す。

    python3 tools/gen_loot.py /home/claude/vanilla/gen-data/data/minecraft server/internal/loot/data.json.gz
"""
import glob
import gzip
import json
import os
import sys

src, dst = sys.argv[1], sys.argv[2]


def load(p):
    with open(p) as f:
        return json.load(f)


def rel(p, base):
    return os.path.splitext(os.path.relpath(p, base))[0]


out = {"blocks": {}, "predicates": {}, "item_tags": {}, "block_tags": {}}
for p in sorted(glob.glob(f"{src}/loot_table/blocks/*.json")):
    out["blocks"]["minecraft:blocks/" + rel(p, f"{src}/loot_table/blocks")] = load(p)
for p in sorted(glob.glob(f"{src}/predicate/**/*.json", recursive=True)):
    out["predicates"]["minecraft:" + rel(p, f"{src}/predicate")] = load(p)
for p in sorted(glob.glob(f"{src}/tags/item/**/*.json", recursive=True)):
    out["item_tags"]["minecraft:" + rel(p, f"{src}/tags/item")] = load(p)["values"]
for p in sorted(glob.glob(f"{src}/tags/block/**/*.json", recursive=True)):
    n = rel(p, f"{src}/tags/block")
    if n.startswith("mineable/") or n.startswith("incorrect_for_") or n.startswith("needs_"):
        out["block_tags"]["minecraft:" + n] = load(p)["values"]
with gzip.open(dst, "wt", compresslevel=9) as f:
    json.dump(out, f, separators=(",", ":"))
print({k: len(v) for k, v in out.items()})
