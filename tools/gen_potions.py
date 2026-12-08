#!/usr/bin/env python3
"""javap -c -p net.minecraft.world.item.alchemy.Potions の出力(1 つ目の引数のファイル)から、
ポーションごとの効果 [効果, 持続 tick, 強さ] の一覧を JSON(2 つ目の引数)に書く。Mojang のコードそのものは含めない。"""
import re, json, sys
t = open(sys.argv[1]).read()
lines = t[t.index('static {};'):].split('\n')
res = {}
cur = None
i = 0
while i < len(lines):
    l = lines[i]
    m = re.search(r'Field PotionIds\.(\w+):', l)
    if m:
        cur = 'minecraft:' + m.group(1).lower()
        res.setdefault(cur, [])
    m = re.search(r'Field MobEffects\.(\w+):LHolder', l)
    if m and cur:
        j = i + 1
        vals = []
        while 'invokespecial' not in lines[j]:
            mm = re.search(r':\s+(?:sipush|bipush|ldc|ldc_w)\s+(?:#\d+\s+// int )?(-?\d+)', lines[j])
            if mm:
                vals.append(int(mm.group(1)))
            else:
                mm = re.search(r'iconst_(\d)', lines[j])
                if mm:
                    vals.append(int(mm.group(1)))
            j += 1
        res[cur].append(['minecraft:' + m.group(1).lower(), vals[0] if vals else 0, vals[1] if len(vals) > 1 else 0])
        i = j
    i += 1
json.dump(res, open(sys.argv[2], 'w'), sort_keys=True)
print(len(res))
