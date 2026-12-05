#!/bin/bash
# パケットクラスのフィールドと、STREAM_CODEC が参照するコーデックの並びを表示する(形式を調べる用)
J=/usr/lib/jvm/java-25-openjdk-amd64/bin
for c in "$@"; do
  echo "=== $c"
  $J/javap -p -cp "$(cat /tmp/cp.txt)" "$c" 2>/dev/null | grep -E "^  private final|^  private |public static final .*STREAM_CODEC" | grep -v "static final org\|LOGGER" | sed 's/^  //'
  $J/javap -p -c -cp "$(cat /tmp/cp.txt)" "$c" 2>/dev/null | grep -E "getstatic|invokevirtual .*FriendlyByteBuf\.(write|read)|invokestatic .*(ByteBufCodecs|StreamCodec)\." | grep -oE "(Field|Method) [^ ]+" | grep -vE "LOGGER" | awk '{print "    " $2}' | uniq | head -60
done
