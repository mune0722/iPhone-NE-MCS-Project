# バニラのデータの取り出し方

Mojang の `server.jar`(26.3)から、公式の機能とバニラのコードを使ってデータだけを取り出す。jar やコードそのものはリポジトリに入れない。

必要なもの: Java 25(JDK)

```
# 1. 公式のデータ生成機能(ブロック・アイテム・レジストリ・パケットの番号)
java -DbundlerMainClass=net.minecraft.data.Main -jar server.jar --reports --output gen

# 2. 状態ごとの性質(光・固さ・当たり判定など)。上の実行で libraries/ と versions/ が展開される
CP=$(find $PWD/libraries -name "*.jar" | tr '\n' ':')$PWD/versions/26.3/server-26.3.jar
javac -cp "$CP" -d out DumpStates.java
java -cp "out:$CP" DumpStates states.json.gz facetable.json.gz   # 2つ目は光の遮りの面の形の表
cp states.json.gz facetable.json.gz <リポジトリ>/server/internal/blockstate/
```
