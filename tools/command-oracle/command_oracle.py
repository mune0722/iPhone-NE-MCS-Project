#!/usr/bin/env python3
"""コマンドの答え合わせ用データを、本物のバニラサーバー(RCON)から取る。

使い方:
  1. バニラのサーバーを enable-rcon=true・rcon.password=test・level-seed=1・オフラインモード・
     pause-when-empty-seconds=-1・difficulty=easy で、プレイヤーなしのまま起動しておく。
  2. RCON_PORT=25730 python3 tools/command-oracle/command_oracle.py \
       server/internal/command/testdata/command_oracle.json

inputs.json の各行を上から順に送り、RCON の返答(文言と「ここ」の行をつなげた平文)をそのまま記録する。
Go 側(server/internal/command/oracle_test.go)が同じ順に実行して平文を比べる。
"""
import json, os, socket, struct, sys

PORT = int(os.environ.get('RCON_PORT', '25730'))


def pkt(i, t, b):
    d = struct.pack('<ii', i, t) + b.encode() + b'\0\0'
    return struct.pack('<i', len(d)) + d


class Rcon:
    def __init__(self):
        self.s = socket.create_connection(('127.0.0.1', PORT))
        self.s.sendall(pkt(1, 3, 'test'))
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


def main():
    here = os.path.dirname(os.path.abspath(__file__))
    inputs = json.load(open(os.path.join(here, 'inputs.json')))
    r = Rcon()
    out = []
    for c in inputs:
        try:
            out.append({'cmd': c, 'out': r.cmd(c)})
        except Exception as e:
            print('FAIL', repr(c), e); raise
    json.dump(out, open(sys.argv[1], 'w'), ensure_ascii=False, indent=1)
    print(len(out), 'commands')


main()
