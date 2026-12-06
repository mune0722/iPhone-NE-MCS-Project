#!/usr/bin/env python3
"""モブの動きの答え合わせ用データを、本物のバニラサーバー(RCON)から取る。

使い方:
  1. バニラのサーバーを enable-rcon=true, rcon.port=25901, rcon.password=x で起動する(フラットでなく虚空でよい)。
  2. RCON_PORT=25901 python3 tools/mob-oracle/record.py server/internal/mob/testdata/oracle_fall.json

(0,63,0) に石を 1 個置き、/tick step 1 を 1 回ずつ進めて、各 tick の Pos・Motion・OnGround・Health・fall_distance を記録する。
"""
import json, os, re, socket, struct, sys, time

PORT = int(os.environ.get('RCON_PORT', '25901'))


def pkt(i, t, b):
    d = struct.pack('<ii', i, t) + b.encode() + b'\0\0'
    return struct.pack('<i', len(d)) + d


s = socket.create_connection(('127.0.0.1', PORT))
s.sendall(pkt(1, 3, 'x'))


def recv():
    n = struct.unpack('<i', s.recv(4))[0]
    d = b''
    while len(d) < n:
        d += s.recv(n - len(d))
    return d[8:-2].decode()


recv()


def cmd(c):
    s.sendall(pkt(2, 2, c))
    return recv()


def num(txt):
    return [float(x) for x in re.findall(r'(-?[0-9.]+(?:E-?[0-9]+)?)[dfb]', txt.split('data: ')[-1])]


def snap(tag):
    pos = num(cmd('data get entity @e[tag=%s,limit=1] Pos' % tag))
    mot = num(cmd('data get entity @e[tag=%s,limit=1] Motion' % tag))
    og = num(cmd('data get entity @e[tag=%s,limit=1] OnGround' % tag))
    hp = num(cmd('data get entity @e[tag=%s,limit=1] Health' % tag))
    fd = num(cmd('data get entity @e[tag=%s,limit=1] fall_distance' % tag))
    return {'pos': pos, 'motion': mot, 'ground': bool(og[0]) if og else None, 'health': hp[0] if hp else None, 'fall': fd[0] if fd else None}


def scenario(name, summon, ticks):
    cmd('kill @e[type=!player]')
    time.sleep(0.2)
    cmd('forceload add 0 0')
    cmd('setblock 0 63 0 minecraft:stone')
    cmd('tick freeze')
    cmd(summon)
    time.sleep(0.4)
    out = []
    for i in range(ticks):
        cmd('tick step 1')
        time.sleep(0.12)
        out.append(snap('t'))
    return {'name': name, 'summon': summon, 'ticks': out}


res = []
res.append(scenario('fall6', 'summon minecraft:pig 0.5 70 0.5 {Tags:[t],NoAI:0b}', 14))
res.append(scenario('fall3', 'summon minecraft:cow 0.5 67.5 0.5 {Tags:[t]}', 10))
res.append(scenario('jump_motion', 'summon minecraft:sheep 0.5 64 0.5 {Tags:[t],Motion:[0.0,0.42,0.0]}', 30))
json.dump(res, open(sys.argv[1], 'w'), indent=1)
