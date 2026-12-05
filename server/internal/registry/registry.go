// Package registry は設定フェーズで送る registry_data(tools/gen_registry.js で作ったもの)。
package registry

import _ "embed"

// Full はデータ込み(バニラ以外のクライアント向け)。
//
//go:embed registry_full.bin
var Full []byte

// IDsOnly は ID だけ(クライアントが minecraft:core を知っている場合)。
//
//go:embed registry_ids.bin
var IDsOnly []byte

const (
	OverworldIndex = 0
	PlainsIndex    = 39
)
