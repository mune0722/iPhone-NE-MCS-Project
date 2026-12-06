#!/usr/bin/env python3
"""バイオームタグ(data/minecraft/tags/worldgen/biome)を、入れ子を展開して 1 つの JSON にする。
使い方: python3 tools/gen_command_biome_tags.py <data/minecraft/tags/worldgen/biome> server/internal/command/biome_tags.json.gz"""
import gzip, json, os, sys
src, dst = sys.argv[1], sys.argv[2]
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
        else:
            out.append(v)
    return sorted(set(out))

res = {k: expand(k) for k in sorted(raw)}
with gzip.open(dst, 'wt', encoding='utf-8') as f:
    json.dump(res, f, separators=(',', ':'), sort_keys=True)
print(len(res), 'tags')
