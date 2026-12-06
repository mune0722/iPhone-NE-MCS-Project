"""アイテムの性質・アイテムタグ・作業台のレシピをバニラのデータから埋め込み用にまとめる。

  python3 tools/gen_items.py /home/claude/vanilla server/internal/item/items.json.gz
かまど類の燃料(cooking_fuel の燃焼時間・速度をブロックごとに解決したもの)と、smelting/blasting/smoking のレシピも入れる。
入力: <v>/gen/reports/minecraft/components/item/*.json、<v>/gen-data/data/minecraft/{tags/item,recipe}
"""
import gzip, json, os, sys

root, out = sys.argv[1], sys.argv[2]
comp = os.path.join(root, 'gen/reports/minecraft/components/item')
data = os.path.join(root, 'gen-data/data/minecraft')

# context_int_provider / context_float_provider(cooking)を、かまどのブロック(LootContext の BLOCK_STATE)ごとに評価する。
COOKERS = ['minecraft:furnace', 'minecraft:smoker', 'minecraft:blast_furnace']
ctxdir = os.path.join(data, 'context_int_provider')
fltdir = os.path.join(data, 'context_float_provider')
fast = json.load(open(os.path.join(data, 'predicate/block/fast_cooking.json')))['blocks']

def load_provider(base, ref):
    return json.load(open(os.path.join(base, ref.split(':', 1)[1] + '.json')))

def ev(base, node, block, to_int):
    if isinstance(node, str):
        return ev(base, load_provider(base, node), block, to_int)
    if isinstance(node, (int, float)):
        return node
    t = node['type'].split(':', 1)[1]
    if t == 'conditional':
        assert node['condition'] == 'minecraft:block/fast_cooking'
        return ev(base, node['on_true' if block in fast else 'on_false'], block, to_int)
    if t == 'div':  # Quotient: Java の int 除算(0 方向への切り捨て)
        a, b = ev(base, node['left'], block, to_int), ev(base, node['right'], block, to_int)
        return int(a / b) if to_int else a / b
    raise Exception('未対応のプロバイダー ' + t)

def eval_int(ref, block): return ev(ctxdir, ref, block, True)
def eval_float(ref, block): return float(ev(fltdir, ref, block, False))

items = {}
for f in sorted(os.listdir(comp)):
    c = json.load(open(os.path.join(comp, f)))['components']
    e = {'max': c.get('minecraft:max_stack_size', 64)}
    if 'minecraft:equippable' in c:
        e['slot'] = c['minecraft:equippable']['slot']
    if 'minecraft:max_damage' in c:
        e['dmg'] = c['minecraft:max_damage']
    for m in c.get('minecraft:attribute_modifiers', []):
        if m.get('operation') == 'add_value' and m['type'] in ('minecraft:armor', 'minecraft:armor_toughness'):
            k = 'armor' if m['type'] == 'minecraft:armor' else 'tough'
            e[k] = e.get(k, 0) + m['amount']
    if 'minecraft:damage_resistant' in c:
        e['resist'] = c['minecraft:damage_resistant']['types']
    if 'minecraft:tool' in c:
        e['dpb'] = c['minecraft:tool'].get('damage_per_block', 1)
    if 'minecraft:food' in c:
        fd = c['minecraft:food']
        e['food'] = [fd['nutrition'], fd['saturation'], fd.get('can_always_eat', False)]
    if 'minecraft:consumable' in c:
        e['use'] = c['minecraft:consumable'].get('consume_seconds', 1.6)
    if 'minecraft:consumable' in c and c['minecraft:consumable'].get('on_consume_effects'):
        e['oce'] = c['minecraft:consumable']['on_consume_effects']
    if 'minecraft:use_remainder' in c:
        e['rem'] = c['minecraft:use_remainder']['id']
    if 'minecraft:cooking_fuel' in c:
        cf = c['minecraft:cooking_fuel']
        e['fuel'] = {b: [eval_int(cf['burn_time'], b), eval_float(cf['speed_multiplier'], b)] for b in COOKERS}
    items['minecraft:' + f[:-5]] = e

tagdir = os.path.join(data, 'tags/item')
def load_tag(name, seen=()):
    vals = json.load(open(os.path.join(tagdir, name.split(':', 1)[1] + '.json')))['values']
    res = []
    for v in vals:
        if isinstance(v, dict):
            v = v['id']
        if v.startswith('#'):
            if v not in seen:
                res += load_tag(v[1:], seen + (v,))
        else:
            res.append(v)
    return res
tags = {}
for r, _, fs in os.walk(tagdir):
    for f in fs:
        n = 'minecraft:' + os.path.relpath(os.path.join(r, f), tagdir)[:-5].replace(os.sep, '/')
        tags[n] = sorted(set(load_tag(n)))

recipes = []
rdir = os.path.join(data, 'recipe')
for f in sorted(os.listdir(rdir)):
    if not f.endswith('.json'):
        continue
    d = json.load(open(os.path.join(rdir, f)))
    if d['type'] in ('minecraft:crafting_shaped', 'minecraft:crafting_shapeless', 'minecraft:crafting_transmute',
                     'minecraft:smelting', 'minecraft:blasting', 'minecraft:smoking'):
        d['id'] = 'minecraft:' + f[:-5]
        recipes.append(d)
with gzip.GzipFile(out, 'wb', mtime=0) as g:
    g.write(json.dumps({'items': items, 'tags': tags, 'recipes': recipes}, sort_keys=True, separators=(',', ':')).encode())
print(len(items), 'items', len(tags), 'tags', len(recipes), 'recipes')
