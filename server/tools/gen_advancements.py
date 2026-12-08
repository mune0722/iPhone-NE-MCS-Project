#!/usr/bin/env python3
"""ジャーの data/minecraft/advancement から advancements.json.gz を作る(使い方: gen_advancements.py <server.jar> <出力>)。"""
import gzip, json, sys, zipfile

jar, out = sys.argv[1], sys.argv[2]
z = zipfile.ZipFile(jar)
pre = 'data/minecraft/advancement/'
res = []
for n in sorted(z.namelist()):
    if not n.startswith(pre) or not n.endswith('.json'):
        continue
    d = json.loads(z.read(n))
    id_ = 'minecraft:' + n[len(pre):-5]
    a = {'id': id_}
    if 'parent' in d:
        a['parent'] = d['parent']
    if 'display' in d:
        a['display'] = d['display']
    a['criteria'] = d['criteria']
    a['order'] = list(d['criteria'].keys())
    a['requirements'] = d.get('requirements') or [[k] for k in d['criteria']]
    if 'rewards' in d:
        a['rewards'] = d['rewards']
    a['telemetry'] = bool(d.get('sends_telemetry_event', False))
    res.append(a)
with gzip.open(out, 'wt', encoding='utf-8') as f:
    json.dump(res, f, separators=(',', ':'), ensure_ascii=False)
print(len(res))
