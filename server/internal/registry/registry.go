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

// Tags はバニラ 1.21.4 のタグ一式(tools/gen_tags.js で作ったもの)。
//
//go:embed tags.bin
var Tags []byte

const (
	OverworldIndex = 0
	PlainsIndex    = 39
)
