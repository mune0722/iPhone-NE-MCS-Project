// Package registry は設定フェーズで送るデータ。
//
// config26.bin は、バニラ 26.3 のサーバーが「minecraft:core を知っている」クライアントに送ってくる
// update_enabled_features・registry_data(32 個)・update_tags を、server/cmd/probe で記録してそのまま並べたもの。
// 本物のクライアントとの食い違いが起きないように、バニラが送るものをそのまま使う。
package registry

import (
	_ "embed"
	"encoding/binary"
)

//go:embed config26.bin
var Config []byte

// commands は play の commands パケット(中身は先頭にパケット番号)。権限のレベルごとに
// バニラ 26.3 が送ったものをそのまま使う(見えるコマンドが違う)。レベル 1 は 0 と同じ木。
//
//go:embed commands26_lv0.bin
var commandsLv0 []byte

//go:embed commands26_lv2.bin
var commandsLv2 []byte

//go:embed commands26_lv3.bin
var commandsLv3 []byte

//go:embed commands26_lv4.bin
var commandsLv4 []byte

var commandsFrames [5][]byte // 枠(長さ VarInt + 中身)

func init() {
	trees := [5][]byte{commandsLv0, commandsLv0, commandsLv2, commandsLv3, commandsLv4}
	for lv, b := range trees {
		commandsFrames[lv] = append(binary.AppendUvarint(nil, uint64(len(b))), b...)
	}
}

// CommandsPacket は権限レベル(0〜4)に合わせた commands パケットの枠を返す。範囲外は端に寄せる。
func CommandsPacket(level int) []byte {
	return commandsFrames[min(max(level, 0), 4)]
}

// CommandsBody は権限レベルに合わせた commands パケットの中身(番号込み)。テスト用。
func CommandsBody(level int) []byte {
	return map[int][]byte{0: commandsLv0, 1: commandsLv0, 2: commandsLv2, 3: commandsLv3, 4: commandsLv4}[min(max(level, 0), 4)]
}

const (
	OverworldIndex = 0  // minecraft:dimension_type の minecraft:overworld
	PlainsIndex    = 41 // minecraft:worldgen/biome の minecraft:plains
)
