#!/usr/bin/env python3
"""AquiferOracle の出力(標準入力)を、列ごとの区間符号化(文字+連続数)にして gzip し標準出力へ。
使い方: java ... AquiferOracle 12345 0 0 ... | grep '^[#ASWLaswl]' | python3 aquifer_rle.py > aquifer_12345.txt.gz"""
import gzip, itertools, sys

out = []
for line in sys.stdin.read().splitlines():
    if line.startswith('#'):
        out.append(line)
    else:
        out.append(''.join(c + str(len(list(g))) for c, g in itertools.groupby(line)))
sys.stdout.buffer.write(gzip.compress(('\n'.join(out) + '\n').encode(), 9, mtime=0))
