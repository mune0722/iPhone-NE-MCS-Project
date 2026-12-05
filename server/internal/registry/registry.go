// Package registry は設定フェーズで送るデータ。
//
// config26.bin は、バニラ 26.3 のサーバーが「minecraft:core を知っている」クライアントに送ってくる
// update_enabled_features・registry_data(32 個)・update_tags を、server/cmd/probe で記録してそのまま並べたもの。
// 本物のクライアントとの食い違いが起きないように、バニラが送るものをそのまま使う。
package registry

import _ "embed"

//go:embed config26.bin
var Config []byte

const (
	OverworldIndex = 0  // minecraft:dimension_type の minecraft:overworld
	PlainsIndex    = 41 // minecraft:worldgen/biome の minecraft:plains
)
