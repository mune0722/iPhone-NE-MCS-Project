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

// Commands は play の commands パケット(中身は先頭にパケット番号。バニラ 26.3 が送ったものをそのまま)。
// 入力補完とコマンドの一覧のための木。
//
//go:embed commands26.bin
var Commands []byte

// CommandsPacket は Commands の枠(長さ VarInt + 中身)。そのまま送る。
var CommandsPacket []byte

func init() {
	CommandsPacket = append(binary.AppendUvarint(nil, uint64(len(Commands))), Commands...)
}

const (
	OverworldIndex = 0  // minecraft:dimension_type の minecraft:overworld
	PlainsIndex    = 41 // minecraft:worldgen/biome の minecraft:plains
)
