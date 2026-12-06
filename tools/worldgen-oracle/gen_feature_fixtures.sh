#!/bin/sh
# 地物の fixture を作る。使い方: sh tools/worldgen-oracle/gen_feature_fixtures.sh   (/tmp/cp.txt と /tmp/nob に FeatureOracle をコンパイル済みであること)
#   javac -nowarn -d /tmp/nob -cp "$(cat /tmp/cp.txt)" tools/worldgen-oracle/FeatureOracle.java
OUT=server/internal/worldgen/feature/testdata
ORES=$(python3 - <<'PY'
import json, os
base = "/home/claude/vanilla/gen-data/data/minecraft/worldgen"
names = []
for f in sorted(os.listdir(base + "/placed_feature")):
    d = json.load(open(base + "/placed_feature/" + f))
    ft = d["feature"]
    if isinstance(ft, str):
        p = base + "/feature/" + ft.replace("minecraft:", "") + ".json"
        t = json.load(open(p))["type"]
    else:
        t = ft["type"]
    if t == "minecraft:ore":
        names.append(f[:-5])
print(",".join(names))
PY
)
run() { # name seed mode cx cz ...
  name=$1; shift
  (cd /tmp/nob && java -XX:+UnlockDiagnosticVMOptions -XX:-UseLibmIntrinsic -cp "$(cat /tmp/cp.txt):." FeatureOracle "$@" 2>&1) | python3 tools/worldgen-oracle/feature_rle.py > $OUT/feature_$name.txt.gz
}
mkdir -p $OUT
run 12345_ore 12345 "$ORES" 0 0 3 -2 -9 7 20 20
run 777_ore 777 "$ORES" 5 5 -4 12 30 -17
run 31337_ore 31337 "$ORES" 0 0 11 -6 -20 -20

# ore 以外で実装済みの地物(testdata/feature_simple.names)。陸の対象チャンク(平原・森・花の森・砂漠・サバンナ・ジャングルなど)を選ぶ。
SIMPLE=$(tr '\n' ',' < $OUT/feature_simple.names | sed 's/,$//')
run 777_simple 777 "$SIMPLE" 24 0 48 12 48 24 0 12 -36 -24 -24 -48
run 99_simple 99 "$SIMPLE" 36 36 -12 12 -12 0 -24 0 48 -48
run 12345_simple 12345 "$SIMPLE" 36 36 -24 24 -36 24 -36 -36
