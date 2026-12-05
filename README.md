# iPhone-NE-MCS-Project

iPhone 12 mini(A14)の Neural Engine に、Minecraft Java 版サーバーの処理を無理やり載せる技術検証。

## 考え方

ワールドを `[1, Y, Z, X]` のテンソルとして持ち、1tick ぶんの処理を **1つの Core ML モデル**にする。
CPU は通信とモデルの呼び出しだけを担当し、ワールドの計算は NPU に任せる。

| 処理 | NPU でのやり方 |
|---|---|
| ブロックID → 性質 | one-hot × 1x1畳み込み(表引き) |
| ブロックライト / スカイライト | 減衰付き最大値伝播を15回(6近傍) |
| スカイライトの縦方向 | 倍々シフトの累積和 |
| レッドストーン(ダスト・ランプ) | ダスト上だけの最大値伝播 |
| 水の流れ | 上からの落下と、支えのある水平拡散(1tick分) |
| 小麦の成長 | CPU からもらった乱数との比較を算術で |
| 経路探索 | プレイヤーからの距離場(12近傍の最大値伝播) |

使う演算は slice / concat / max / relu / 四則演算 / 1x1 conv だけ。if 文はマスクの掛け算に置き換え、比較演算も使わない。
入出力はすべて 0〜255 の整数(uint8)なので、fp16 でも誤差が出ない。

## iPhone に入れる(Mac 不要)

1. GitHub の Releases から `NEServer.ipa` をダウンロードする(「最新ビルド」は main に push するたびに更新されます)
2. Windows の [Sideloadly](https://sideloadly.io/) に `NEServer.ipa` をドラッグし、自分の Apple ID で署名して iPhone に入れる
3. iPhone の 設定 → 一般 → VPN とデバイス管理 で自分の Apple ID を信頼する
4. アプリで「起動」→ 表示された `IP:25565` に、同じネットワークの PC の Minecraft Java 版 1.21.4 から接続する

無料の Apple ID の場合、7日ごとに Sideloadly で入れ直しが必要です。

## 構成

| 場所 | 中身 |
|---|---|
| `npumc/` | tick モデル(PyTorch → Core ML)と答え合わせ用の参照実装 |
| `server/` | Go 製のサーバー本体(プロトコル 769)。`internal/engine` に CPU 版エンジン |
| `server/mobile/` | iOS から呼ぶ入口(gomobile)。Swift が `TickEngine` を実装して Core ML で計算 |
| `ios/` | SwiftUI のアプリ(ダッシュボード・ログ) |
| `tools/bot_test.js` | mineflayer のボットで接続・ブロック操作・チャットを確認 |

PC で確認するとき: `cd server && go run ./cmd/mcs`(CPU 版エンジンで起動)

## モデルの作り方(Mac 不要)

```
pip install -r requirements.txt
python -m tests.test_equivalence     # 普通の実装(BFS)と全セル一致するか確認
python -m tools.export_coreml        # build/Tick_64x48x48.mlpackage を作る
```

## 簡略化しているところ

- 水は「落ちる」「支えのある所で横に広がる」だけ。穴に向かって流れる挙動はなし
- レッドストーンダストは水平方向のみ。隣接するランプはすべて点灯扱い
- 経路の距離場は 32 ブロックまで
- ブロックの種類は検証用の14種類

## 進め方

1. テンソル版の tick モデル + 答え合わせ ✅
2. Go 製サーバー + iOS アプリ(NE / GPU / CPU の切り替えと比較)✅
3. 簡略化している処理をバニラ準拠に置き換える ← 次
4. エンティティ・アイテムなども NPU に移す
