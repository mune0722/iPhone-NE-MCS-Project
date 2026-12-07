#!/usr/bin/env python3
"""サーバー jar のデータ(data/minecraft/enchantment と tags)から、/enchant に要るもの
(最大レベル・付けられるアイテム・排他の組)だけを抜き出す。
使い方: python3 tools/gen_enchantments.py <server.jar> server/internal/command/enchantments.json.gz"""
import gzip, json, sys, zipfile
jar, dst = sys.argv[1], sys.argv[2]
z = zipfile.ZipFile(jar)
names = z.namelist()

def load(p):
    return json.loads(z.read(p))

def expand(kind, ref, seen=()):
    """ref は "#tag"・"id"・[id...] のいずれか。"""
    if isinstance(ref, list):
        out = []
        for r in ref:
            out += expand(kind, r, seen)
        return out
    if ref.startswith('#'):
        t = ref[1:].split(':', 1)[-1]
        if t in seen:
            return []
        p = f'data/minecraft/tags/{kind}/{t}.json'
        out = []
        for v in load(p)['values']:
            if isinstance(v, dict):
                v = v['id']
            out += expand(kind, v, seen + (t,))
        return out
    return [ref]

res = {}
for n in names:
    if n.startswith('data/minecraft/enchantment/') and n.endswith('.json'):
        d = load(n)
        eid = 'minecraft:' + n.split('/')[-1][:-5]
        ex = d.get('exclusive_set')
        res[eid] = {'max': d['max_level'],
                    'items': sorted(set(expand('item', d['supported_items']))),
                    'exclusive': sorted(set(expand('enchantment', ex))) if ex else []}
with gzip.open(dst, 'wt', encoding='utf-8') as f:
    json.dump(res, f, separators=(',', ':'), sort_keys=True)
print(len(res), 'enchantments')
