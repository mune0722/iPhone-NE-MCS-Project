#!/usr/bin/env python3
"""かまど類の答え合わせ用データを、本物のバニラサーバー(RCON)から取る。

使い方:
  1. バニラのサーバーを RCON 有効(enable-rcon=true, rcon.port, rcon.password=x)・
     pause-when-empty-seconds=-1 で起動しておく(作業ディレクトリは何でもよい)。
  2. RCON_PORT=25720 python3 tools/furnace-oracle/furnace_oracle.py server/internal/server/testdata/furnace_oracle.json

/tick freeze と /tick step 1 で 1 tick ずつ進め、各 tick の後に /data get block で
lit_time_remaining・lit_total_time・cooking_time_spent・cooking_total_time・speed_multiplier・Items・RecipesUsed と
ブロックの lit を記録する。シナリオは「初期の中身」「途中での操作」を構造化して持つので、Go 側のテストが同じ操作を再現する。
"""
import json, os, re, socket, struct, sys, time

PORT = int(os.environ.get('RCON_PORT', '25720'))
POS = (0, 200, 0)


def pkt(i, t, b):
    d = struct.pack('<ii', i, t) + b.encode() + b'\0\0'
    return struct.pack('<i', len(d)) + d


class Rcon:
    def __init__(self):
        self.s = socket.create_connection(('127.0.0.1', PORT))
        self.s.sendall(pkt(1, 3, 'x'))
        self.recv()

    def recv(self):
        n = struct.unpack('<i', self.s.recv(4))[0]
        d = b''
        while len(d) < n:
            d += self.s.recv(n - len(d))
        return d[8:-2].decode()

    def cmd(self, c):
        self.s.sendall(pkt(2, 2, c))
        return self.recv()


# --- SNBT(/data get の出力)の読み取り ---
def parse_snbt(s):
    pos = 0

    def ws():
        nonlocal pos
        while s[pos] in ' \n\t':
            pos += 1

    def val():
        nonlocal pos
        ws()
        c = s[pos]
        if c == '{':
            pos += 1
            o = {}
            ws()
            if s[pos] == '}':
                pos += 1
                return o
            while True:
                ws()
                m = re.compile(r'[A-Za-z0-9_.+\-]+|"[^"]*"').match(s, pos)
                k = m.group(0).strip('"')
                pos = m.end()
                ws()
                assert s[pos] == ':'
                pos += 1
                o[k] = val()
                ws()
                if s[pos] == ',':
                    pos += 1
                    continue
                assert s[pos] == '}', s[pos:pos + 30]
                pos += 1
                return o
        if c == '[':
            pos += 1
            l = []
            ws()
            if s[pos] == ']':
                pos += 1
                return l
            while True:
                l.append(val())
                ws()
                if s[pos] == ',':
                    pos += 1
                    continue
                assert s[pos] == ']'
                pos += 1
                return l
        if c == '"':
            m = re.compile(r'"((?:[^"\\]|\\.)*)"').match(s, pos)
            pos = m.end()
            return m.group(1)
        m = re.compile(r'-?\d+(?:\.\d+)?(?:[bBsSlLfFdD])?|true|false').match(s, pos)
        pos = m.end()
        t = m.group(0)
        if t in ('true', 'false'):
            return t == 'true'
        if t[-1] in 'fFdD' or '.' in t:
            return float(t.rstrip('fFdD'))
        return int(t.rstrip('bBsSlL'))
    return val()


def pos_s(p=POS):
    return '%d %d %d' % p


def read_state(r, p=POS, kind='minecraft:furnace'):
    out = r.cmd('data get block ' + pos_s(p))
    d = parse_snbt(out[out.index('{'):])
    items = {}
    for it in d.get('Items', []):
        items[it['Slot']] = [it['id'], it['count']]
    lit = r.cmd('execute if block %s %s[lit=true]' % (pos_s(p), kind)).startswith('Test passed')
    return {
        'lit_time_remaining': d['lit_time_remaining'],
        'lit_total_time': d['lit_total_time'],
        'cooking_time_spent': d['cooking_time_spent'],
        'cooking_total_time': d['cooking_total_time'],
        'speed_multiplier': d['speed_multiplier'],
        'items': {str(k): v for k, v in sorted(items.items())},
        'used': d.get('RecipesUsed', {}),
        'lit': lit,
    }


def gametime(r):
    return int(re.search(r'(\d+)', r.cmd('time query gametime')).group(1))


def step(r):
    g = gametime(r)
    r.cmd('tick step 1')
    while gametime(r) == g:
        time.sleep(0.002)


def apply(r, op, p=POS):
    if op['op'] == 'set':
        item = op.get('id') or 'minecraft:air'
        r.cmd('item replace block %s container.%d with %s %d' % (pos_s(p), op['slot'], item, max(op.get('count', 1), 1)))
    elif op['op'] == 'merge':
        body = ','.join('%s:%s' % (k, ('%sf' % v) if isinstance(v, float) else v) for k, v in op['nbt'].items())
        r.cmd('data merge block %s {%s}' % (pos_s(p), body))
    else:
        raise Exception(op)


def setup_block(r, kind, lit=False, p=POS):
    r.cmd('setblock %s minecraft:air' % pos_s(p))
    r.cmd('setblock %s %s[facing=north,lit=%s]' % (pos_s(p), kind, 'true' if lit else 'false'))


def run(r, sc):
    setup_block(r, sc['kind'], sc.get('lit', False))
    for op in sc.get('setup', []):
        apply(r, op)
    states = [read_state(r, kind=sc['kind'])]
    for t in range(sc['ticks']):
        for op in sc.get('actions', {}).get(str(t), []):
            apply(r, op)
        step(r)
        states.append(read_state(r, kind=sc['kind']))
    return states


def S(slot, id, count=1):
    return {'op': 'set', 'slot': slot, 'id': id, 'count': count}


def scenarios():
    F, K, B = 'minecraft:furnace', 'minecraft:smoker', 'minecraft:blast_furnace'
    L = []

    def add(name, kind, setup, ticks, actions=None, lit=False):
        L.append({'name': name, 'kind': kind, 'setup': setup, 'ticks': ticks, 'actions': actions or {}, 'lit': lit})
    add('furnace_iron5_coal', F, [S(0, 'minecraft:raw_iron', 5), S(1, 'minecraft:coal', 1)], 1100)
    add('blast_iron5_coal', B, [S(0, 'minecraft:raw_iron', 5), S(1, 'minecraft:coal', 1)], 560)
    add('smoker_beef3_coal', K, [S(0, 'minecraft:beef', 3), S(1, 'minecraft:coal', 2)], 330)
    add('furnace_iron3_sticks', F, [S(0, 'minecraft:raw_iron', 3), S(1, 'minecraft:stick', 8)], 700)
    add('blast_iron3_sticks', B, [S(0, 'minecraft:raw_iron', 3), S(1, 'minecraft:stick', 8)], 380)
    add('furnace_cooldown', F, [S(0, 'minecraft:raw_iron', 1), S(1, 'minecraft:stick', 1)], 260,
        {'150': [S(1, 'minecraft:coal', 1)]})
    add('smoker_cooldown', K, [S(0, 'minecraft:beef', 1), S(1, 'minecraft:stick', 1)], 160,
        {'80': [S(1, 'minecraft:coal', 1)]})
    add('furnace_lava', F, [S(0, 'minecraft:raw_iron', 3), S(1, 'minecraft:lava_bucket', 1)], 110,
        {'50': [S(0, 'minecraft:air', 0)], '60': [S(0, 'minecraft:raw_iron', 2)]})
    add('furnace_blocked_full', F, [S(0, 'minecraft:raw_iron', 2), S(1, 'minecraft:coal', 1), S(2, 'minecraft:iron_ingot', 64)], 30)
    add('furnace_blocked_63', F, [S(0, 'minecraft:raw_iron', 3), S(1, 'minecraft:coal', 1), S(2, 'minecraft:iron_ingot', 63)], 450)
    add('furnace_blocked_other', F, [S(0, 'minecraft:raw_iron', 2), S(1, 'minecraft:coal', 1), S(2, 'minecraft:gold_ingot', 5)], 30)
    add('furnace_sponge_bucket', F, [S(0, 'minecraft:wet_sponge', 2), S(1, 'minecraft:coal', 1)], 450,
        {'3': [S(1, 'minecraft:bucket', 1)]})
    add('furnace_swap_input', F, [S(0, 'minecraft:raw_iron', 2), S(1, 'minecraft:coal', 1)], 260,
        {'50': [S(0, 'minecraft:raw_gold', 2)], '100': [S(0, 'minecraft:raw_gold', 3)], '150': [S(0, 'minecraft:air', 0)], '160': [S(0, 'minecraft:raw_gold', 1)]})
    add('smoker_swap_input', K, [S(0, 'minecraft:beef', 2), S(1, 'minecraft:coal', 1)], 140,
        {'20': [S(0, 'minecraft:chicken', 2)], '60': [S(0, 'minecraft:stick', 1)], '80': [S(0, 'minecraft:potato', 1)]})
    add('furnace_no_recipe_lit', F, [S(0, 'minecraft:dirt', 4), S(1, 'minecraft:coal', 1)], 20,
        {'3': [S(0, 'minecraft:raw_iron', 1)], '10': [S(0, 'minecraft:dirt', 1)]})
    add('furnace_resume', F, [S(0, 'minecraft:raw_iron', 2), S(1, 'minecraft:coal', 1),
                              {'op': 'merge', 'nbt': {'cooking_time_spent': 120, 'cooking_total_time': 200}}], 120)
    add('blast_resume_lit', B, [S(0, 'minecraft:raw_iron', 2), S(1, 'minecraft:coal', 1),
                                {'op': 'merge', 'nbt': {'cooking_time_spent': 60, 'cooking_total_time': 200, 'lit_time_remaining': 30, 'lit_total_time': 800, 'speed_multiplier': 2.0}}], 120, lit=True)
    add('furnace_charcoal_log', F, [S(0, 'minecraft:oak_log', 3), S(1, 'minecraft:coal', 1)], 620)
    add('furnace_coal_block', F, [S(0, 'minecraft:raw_iron', 1), S(1, 'minecraft:coal_block', 1)], 30)
    add('furnace_dried_kelp_block', F, [S(0, 'minecraft:raw_iron', 1), S(1, 'minecraft:dried_kelp_block', 1)], 5)
    add('blast_dried_kelp_block', B, [S(0, 'minecraft:raw_iron', 1), S(1, 'minecraft:dried_kelp_block', 1)], 5)
    return L


def sweep_fuels(r, fuels):
    out = {}
    for kind, inp in (('minecraft:furnace', 'minecraft:raw_iron'), ('minecraft:smoker', 'minecraft:beef'), ('minecraft:blast_furnace', 'minecraft:raw_iron')):
        res = {}
        for f in fuels:
            setup_block(r, kind)
            apply(r, S(0, inp, 1))
            apply(r, S(1, f, 1))
            step(r)
            st = read_state(r, kind=kind)
            res[f] = [st['lit_time_remaining'], st['lit_total_time'], st['speed_multiplier'], st['items'].get('1')]
        out[kind] = res
    return out


def sweep_recipes(r, inputs):
    out = {}
    for kind in ('minecraft:furnace', 'minecraft:smoker', 'minecraft:blast_furnace'):
        res = {}
        for it in inputs:
            setup_block(r, kind)
            apply(r, S(0, it, 1))
            apply(r, S(1, 'minecraft:coal', 1))
            apply(r, {'op': 'merge', 'nbt': {'cooking_time_spent': 198}})
            st0 = read_state(r, kind=kind)
            for _ in range(3):
                step(r)
            st = read_state(r, kind=kind)
            res[it] = {'total': st0['cooking_total_time'], 'items': st['items'], 'used': st['used'],
                       'spent': st['cooking_time_spent']}
        out[kind] = res
    return out


def main():
    out = sys.argv[1]
    r = Rcon()
    r.cmd('forceload add 0 0')
    r.cmd('tick freeze')
    data = {'scenarios': [], 'fuels': None, 'recipes': None}
    for sc in scenarios():
        t = time.time()
        sc['states'] = run(r, sc)
        data['scenarios'].append(sc)
        print(sc['name'], len(sc['states']), '%.1fs' % (time.time() - t), flush=True)
    items = json.load(open(os.path.join(os.path.dirname(__file__), 'inputs.json')))
    data['fuels'] = sweep_fuels(r, items['fuels'])
    print('fuels', flush=True)
    data['recipes'] = sweep_recipes(r, items['inputs'])
    print('recipes', flush=True)
    r.cmd('setblock %s minecraft:air' % pos_s())
    os.makedirs(os.path.dirname(out), exist_ok=True)
    json.dump(data, open(out, 'w'), sort_keys=True, separators=(',', ':'))


if __name__ == '__main__':
    main()
