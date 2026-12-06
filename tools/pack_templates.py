"""サーバー jar の data/minecraft/structure/ 以下の構造物テンプレート(.nbt)を 1 つの zip(無圧縮)にまとめる。
使い方: python3 tools/pack_templates.py /home/claude/vanilla/versions/26.3/server-26.3.jar server/internal/worldgen/structure/templates.zip
キーは "village/plains/town_centers/plains_fountain_01" のような .nbt を除いた相対パス。中身は元ファイルの gzip NBT そのまま。
"""
import sys, zipfile

jar, out = sys.argv[1], sys.argv[2]
pre = "data/minecraft/structure/"
n = 0
with zipfile.ZipFile(jar) as z, zipfile.ZipFile(out, "w", zipfile.ZIP_STORED) as o:
    for i in sorted(z.infolist(), key=lambda i: i.filename):
        if i.filename.startswith(pre) and i.filename.endswith(".nbt"):
            zi = zipfile.ZipInfo(i.filename[len(pre):-4], (1980, 1, 1, 0, 0, 0))
            o.writestr(zi, z.read(i))
            n += 1
print(n, "templates")
