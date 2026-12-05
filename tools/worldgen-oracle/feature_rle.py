#!/usr/bin/env python3
"""FeatureOracle の出力(標準入力)を、列ごとの区間符号化("番号:連続数")にして gzip し標準出力へ。
H 行(高さ地図)・P 行・# 行はそのまま。JVM の警告行が混ざるので、行の形を厳密に絞る。
使い方: java ... FeatureOracle 12345 ore_iron_upper 0 0 ... | python3 feature_rle.py > feature_12345_ore.txt.gz"""
import gzip, itertools, re, sys

pat = re.compile(r'^(# -?\d+ -?\d+|P \d+ \S+|H [A-Z_]+( -?\d+)+|[0-9]+( [0-9]+)*)$')
out = []
for line in sys.stdin.read().splitlines():
    if not pat.match(line):
        continue
    if line[0] in '#PH' and line[1] == ' ':
        out.append(line)
    else:
        v = line.split(' ')
        out.append(' '.join('%s:%d' % (k, len(list(g))) for k, g in itertools.groupby(v)))
sys.stdout.buffer.write(gzip.compress(('\n'.join(out) + '\n').encode(), 9, mtime=0))
