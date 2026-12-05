"""バニラのデータから道具の規則(minecraft:tool コンポーネント)と、規則が参照するブロックタグを展開して埋め込み用にまとめる。

  python3 tools/gen_tools.py /home/claude/vanilla/gen server/internal/item/tools.json.gz
入力: <gen>/reports/minecraft/components/item/*.json と gen-data の tags/block(同じ親ディレクトリの gen-data)
"""
import gzip, json, os, sys

gen, out = sys.argv[1], sys.argv[2]
tagdir = os.path.join(os.path.dirname(gen.rstrip('/')), 'gen-data/data/minecraft/tags/block')

def load_tag(name, seen=()):
    p = os.path.join(tagdir, name.split(':', 1)[1] + '.json')
    vals = json.load(open(p))['values']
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

tools, tags = {}, {}
cdir = os.path.join(gen, 'reports/minecraft/components/item')
for f in sorted(os.listdir(cdir)):
    comp = json.load(open(os.path.join(cdir, f)))['components']
    t = comp.get('minecraft:tool')
    if not t:
        continue
    rules = []
    for r in t.get('rules', []):
        b = r['blocks']
        blocks = b if isinstance(b, list) else [b]
        ref = []
        for x in blocks:
            if x.startswith('#'):
                tags.setdefault(x[1:], sorted(set(load_tag(x[1:]))))
            ref.append(x)
        rules.append({'blocks': ref, 'correct': r.get('correct_for_drops'), 'speed': r.get('speed')})
    tools['minecraft:' + f[:-5]] = {'rules': rules, 'default_speed': t.get('default_mining_speed', 1.0)}
with gzip.GzipFile(out, 'wb', mtime=0) as g:
    g.write(json.dumps({'tools': tools, 'tags': tags}, sort_keys=True, separators=(',', ':')).encode())
print(len(tools), 'tools', len(tags), 'tags')
