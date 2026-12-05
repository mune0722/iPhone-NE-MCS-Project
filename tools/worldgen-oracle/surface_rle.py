#!/usr/bin/env python3
"""SurfaceOracle の出力(標準入力)を、列ごとの区間符号化("番号:連続数")にして gzip し標準出力へ。
JVM の警告行が混ざるので、行の形を厳密に絞る。
使い方: java ... SurfaceOracle 12345 0 0 ... | python3 surface_rle.py > surface_12345.txt.gz"""
import gzip, itertools, re, sys

pat = re.compile(r'^(# -?\d+ -?\d+|P \d+ \S+|S -?\d+ -?\d+ -?\d+|[0-9]+( [0-9]+)*)$')
out = []
for line in sys.stdin.read().splitlines():
    if not pat.match(line):
        continue
    if line[0] in '#PS' and line[1] == ' ':
        out.append(line)
    else:
        v = line.split(' ')
        out.append(' '.join('%s:%d' % (k, len(list(g))) for k, g in itertools.groupby(v)))
sys.stdout.buffer.write(gzip.compress(('\n'.join(out) + '\n').encode(), 9, mtime=0))
