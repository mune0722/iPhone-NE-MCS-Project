#!/usr/bin/env python3
"""構造物タグ(data/minecraft/tags/worldgen/structure)を、入れ子を展開して 1 つの JSON にする。並びはバニラの HolderSet と同じ(タグの記述順)。
構造物の id の一覧(data/minecraft/worldgen/structure)も入れる(/locate structure の存在確認用)。
使い方: python3 tools/gen_structure_tags.py <data/minecraft/tags/worldgen/structure> <data/minecraft/worldgen/structure> server/internal/command/structure_tags.json.gz"""
import gzip, json, os, sys
src, structs, dst = sys.argv[1], sys.argv[2], sys.argv[3]
raw = {}
for root, _, files in os.walk(src):
    for f in files:
        if f.endswith('.json'):
            rel = os.path.relpath(os.path.join(root, f), src)[:-5].replace(os.sep, '/')
            raw['minecraft:' + rel] = json.load(open(os.path.join(root, f), encoding='utf-8'))['values']

def expand(name, seen=()):
    out = []
    for v in raw.get(name, []):
        if isinstance(v, dict):
            v = v['id']
        if v.startswith('#'):
            if v[1:] not in seen:
                out += expand(v[1:], seen + (name,))
        elif v not in out:
            out.append(v)
    return out

res = {'tags': {k: expand(k) for k in sorted(raw)},
       'structures': sorted('minecraft:' + f[:-5] for f in os.listdir(structs) if f.endswith('.json'))}
with gzip.open(dst, 'wt', encoding='utf-8') as f:
    json.dump(res, f, separators=(',', ':'), sort_keys=True)
print(len(res['tags']), 'tags', len(res['structures']), 'structures')
