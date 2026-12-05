# 26.3(プロトコル 777)の通信メモ

パケットの番号は `server/internal/vanilla`(公式 packets.json)を使う。形式は、この環境で動かしたバニラ 26.3 のサーバーに
`server/cmd/probe` でつないで実物を記録し、jar のクラス定義(フィールドの並びと使っているコーデック)で確かめたもの。

## 1.21.4 からの主な違い

| 項目 | 26.3 |
|---|---|
| ログイン完了 | `login_finished`(旧 login_success) |
| BitSet(光のマスクなど) | **バイト列**(VarInt 長さ + `BitSet.toByteArray()`、リトルエンディアン)。long 配列ではない |
| チャンクの区画 | `ブロック数 (short)` + **`液体の数 (short)`** + ブロック状態のパレット + バイオームのパレット。パレットのデータ部分は **long の個数を書かない**(1.21.5 から) |
| ハイトマップ | NBT ではなく `VarInt 個数` + (`種類 VarInt` + `long 配列(VarInt 長さ + long)`) の並び |
| `accept_teleportation` | `テレポートID VarInt` + **位置 x,y,z(double)と向き yaw,pitch(float)** |
| `login`(プレイ開始) | `…, spawnInfo, onlineMode(bool), enforcesSecureChat(bool)`。spawnInfo の次元の種類は VarInt のレジストリ番号 |
| `set_default_spawn_position` | `GlobalPos`(次元名 + 位置)+ yaw + pitch |
| `set_time` | `gameTime(long)` + **ワールドの時計の map**(時計ごとの状態) |
| 白リスト | 26.x のバニラは既定で白リストが有効(`white-list=false` にしないと入れない) |

## 参加の流れ(バニラ 26.3 が送ってくる順)

設定フェーズ: `custom_payload`(ブランド)→ `update_enabled_features` → `select_known_packs` →(クライアントが core を知っていると答える)→
`registry_data` × 32 → `update_tags` → `finish_configuration`

プレイ: `login` → `change_difficulty` → `player_abilities` → `set_held_slot` → `update_recipes` → `entity_event` → `commands` →
`recipe_book_settings` → `recipe_book_add` → `player_position` → `server_data` → `player_info_update` × 2 → `initialize_border` →
`set_time` → `set_default_spawn_position` → `game_event`(チャンク待ち開始)→ `ticking_state` → `ticking_step` →
`set_chunk_cache_center` → `post_effects` → `container_set_content` →(以降チャンクのバッチ、エンティティなど)

## 保存形式(Anvil)の 26.x での違い

- 場所: `world/dimensions/minecraft/overworld/region/r.X.Z.mca`(1.21 までは `world/region/`)
- ブロック状態のパレット: プロパティなしは名前の文字列だけ、ありは `{id, properties}`。
  NBT のリストに違う型が混ざると、文字列は `{"": 名前}` に包まれる(1.21.5 から)。旧形式は `{Name, Properties}`
