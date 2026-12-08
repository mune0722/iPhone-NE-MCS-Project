#!/usr/bin/env python3
"""バニラのデータ生成(net.minecraft.data.Main --server --all --reports)の出力から、
エンチャント・修理材料・エンチャントしやすさ・鍛冶台レシピを server/internal/item/itemdata.json.gz にまとめる。
使い方: gen_itemdata.py <生成先のディレクトリ(data/ と reports/ がある)> <出力 gz> [gen_potions.py の出力]"""
import json, sys, os, glob, gzip

root, out = sys.argv[1], sys.argv[2]
potions = json.load(open(sys.argv[3])) if len(sys.argv) > 3 else {}
data = os.path.join(root, 'data', 'minecraft')
comp = os.path.join(root, 'reports', 'minecraft', 'components', 'item')

def tag_values(kind, name, seen=None):
    p = os.path.join(data, 'tags', kind, name.replace('minecraft:', '') + '.json')
    res = []
    for v in json.load(open(p))['values']:
        if isinstance(v, dict):
            v = v['id']
        if v.startswith('#'):
            res += tag_values(kind, v[1:])
        else:
            res.append(v)
    return res

def resolve(kind, v):
    if v is None:
        return []
    if isinstance(v, list):
        r = []
        for x in v:
            r += resolve(kind, x)
        return r
    if v.startswith('#'):
        return list(dict.fromkeys(tag_values(kind, v[1:])))
    return [v]

ench = {}
for f in sorted(glob.glob(os.path.join(data, 'enchantment', '*.json'))):
    d = json.load(open(f))
    n = 'minecraft:' + os.path.basename(f)[:-5]
    e = {
        'anvil': d['anvil_cost'], 'max': d['max_level'], 'weight': d['weight'],
        'min': [d['min_cost']['base'], d['min_cost']['per_level_above_first']],
        'maxc': [d['max_cost']['base'], d['max_cost']['per_level_above_first']],
        'supported': resolve('item', d['supported_items']),
        'primary': resolve('item', d.get('primary_items')),
        'exclusive': resolve('enchantment', d.get('exclusive_set')),
    }
    ench[n] = e
items = {}
for f in sorted(glob.glob(os.path.join(comp, '*.json'))):
    c = json.load(open(f))['components']
    n = 'minecraft:' + os.path.basename(f)[:-5]
    it = {}
    if 'minecraft:repairable' in c:
        it['rep'] = resolve('item', c['minecraft:repairable']['items'])
    if 'minecraft:enchantable' in c:
        it['ench'] = c['minecraft:enchantable']['value']
    if 'minecraft:provides_trim_material' in c:
        it['trim'] = c['minecraft:provides_trim_material']
    if it:
        items[n] = it
smith = []
for f in sorted(glob.glob(os.path.join(data, 'recipe', '*.json'))):
    d = json.load(open(f))
    if d['type'] in ('minecraft:smithing_transform', 'minecraft:smithing_trim'):
        d['id'] = 'minecraft:' + os.path.basename(f)[:-5]
        for k in ('base', 'template', 'addition'):
            if k in d:
                d[k] = resolve('item', d[k])
        smith.append(d)
brewing = []
for f in sorted(glob.glob(os.path.join(data, 'recipe', 'brewing', '*.json'))):
    d = json.load(open(f))
    brewing.append([d['input']['item'], d['input']['potion_contents']['potions'], d['reagent']['item'],
                    d['output']['id'], d['output']['components']['minecraft:potion_contents']['potion']])
res = {'potions': potions, 'brewing': brewing, 'enchantments': ench, 'items': items, 'in_table': resolve('enchantment', '#minecraft:in_enchanting_table'), 'curse': resolve('enchantment', '#minecraft:curse'), 'smithing': smith}
with gzip.open(out, 'wt', compresslevel=9) as g:
    json.dump(res, g, sort_keys=True, separators=(',', ':'))
print(len(ench), len(items), len(smith))
