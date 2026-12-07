#!/usr/bin/env python3
"""commands.txt の各コマンドをバニラサーバーに RCON で送り、返ってきた文言を記録する。
使い方: python3 record.py <rcon port> > ../../server/internal/server/testdata/command_oracle.txt"""
import sys, json, time
from rcon import R
r = R(int(sys.argv[1]))
for line in open(__file__.rsplit('/', 1)[0] + '/commands.txt' if '/' in __file__ else 'commands.txt'):
    c = line.rstrip('\n')
    if not c:
        continue
    print(json.dumps({"cmd": c, "out": r.cmd(c)}, ensure_ascii=False))
    if c.startswith("forceload add"):
        time.sleep(3)  # チャンクとエンティティの区画が読み込まれる(ticking になる)まで待つ
