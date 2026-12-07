#!/usr/bin/env python3
"""ルートテーブルの関数(enchant_randomly・enchant_with_levels・set_damage・set_instrument)に要るデータをまとめる。
  python3 tools/gen_loot_data.py /home/claude/vanilla server/internal/loot/lootdata.json.gz
入力: <v>/gen-data/data/minecraft/{enchantment,tags/enchantment,tags/item,tags/instrument}、<v>/gen/reports/minecraft/components/item/*.json"""
import gzip, json, os, sys
root, out = sys.argv[1], sys.argv[2]
data = os.path.join(root, 'gen-data/data/minecraft')

def expand(kind, ref, seen=()):
    """タグ・id・リストを、重複なしで順番を保ったまま展開する(TagLoader と同じ)。"""
    if isinstance(ref, list):
        res = []
        for r in ref:
            for x in expand(kind, r, seen):
                if x not in res:
                    res.append(x)
        return res
    if isinstance(ref, dict):
        ref = ref['id']
    if ref.startswith('#'):
        t = ref[1:].split(':', 1)[-1]
        if t in seen:
            return []
        d = json.load(open(os.path.join(data, 'tags', kind, t + '.json')))
        return expand(kind, d['values'], seen + (t,))
    return [ref]

ench = {}
edir = os.path.join(data, 'enchantment')
for f in sorted(os.listdir(edir)):
    d = json.load(open(os.path.join(edir, f)))
    sup = expand('item', d['supported_items'])
    ench['minecraft:' + f[:-5]] = {
        'weight': d['weight'], 'max': d['max_level'],
        'min_cost': [d['min_cost']['base'], d['min_cost']['per_level_above_first']],
        'max_cost': [d['max_cost']['base'], d['max_cost']['per_level_above_first']],
        'supported': sup,
        'primary': expand('item', d['primary_items']) if 'primary_items' in d else sup,
        'exclusive': expand('enchantment', d['exclusive_set']) if 'exclusive_set' in d else [],
    }

def alltags(kind):
    res = {}
    base = os.path.join(data, 'tags', kind)
    for dp, _, fs in os.walk(base):
        for f in fs:
            if f.endswith('.json'):
                rel = os.path.relpath(os.path.join(dp, f), base)[:-5]
                res['minecraft:' + rel] = expand(kind, '#minecraft:' + rel)
    return res

items = {}
cdir = os.path.join(root, 'gen/reports/minecraft/components/item')
for f in sorted(os.listdir(cdir)):
    c = json.load(open(os.path.join(cdir, f)))['components']
    e = {}
    if 'minecraft:enchantable' in c:
        e['enchantable'] = c['minecraft:enchantable']['value']
    if 'minecraft:max_damage' in c:
        e['dmg'] = c['minecraft:max_damage']
    if e:
        items['minecraft:' + f[:-5]] = e

res = {'enchantments': ench, 'enchantment_tags': alltags('enchantment'), 'instrument_tags': alltags('instrument'), 'items': items}
with gzip.open(out, 'wt', encoding='utf-8') as f:
    json.dump(res, f, separators=(',', ':'), sort_keys=False)
print(len(ench), 'enchantments', len(items), 'items')
