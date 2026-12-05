// Package registry は設定フェーズで送るデータ。
//
// config26.bin は、バニラ 26.3 のサーバーが「minecraft:core を知っている」クライアントに送ってくる
// update_enabled_features・registry_data(32 個)・update_tags を、server/cmd/probe で記録してそのまま並べたもの。
// 本物のクライアントとの食い違いが起きないように、バニラが送るものをそのまま使う。
package registry

import (
	_ "embed"
	"encoding/binary"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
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

// Entries は config26.bin の registry_data から、レジストリごとの登録順(=クライアント側の番号)を取り出したもの。
// 例: Entries["minecraft:worldgen/biome"]["minecraft:plains"] == 41。
var Entries = map[string]map[string]int32{}

func init() {
	b := Config
	for len(b) > 0 {
		n, k := binary.Uvarint(b)
		if k <= 0 || int(n) > len(b)-k {
			return
		}
		pkt := b[k : k+int(n)]
		b = b[k+int(n):]
		id, k2 := binary.Uvarint(pkt)
		if int32(id) != registryDataID() {
			continue
		}
		parseRegistryData(pkt[k2:])
	}
}

func readStr(b []byte) (string, []byte, bool) {
	n, k := binary.Uvarint(b)
	if k <= 0 || int(n) > len(b)-k {
		return "", nil, false
	}
	return string(b[k : k+int(n)]), b[k+int(n):], true
}

func parseRegistryData(b []byte) {
	reg, b, ok := readStr(b)
	if !ok {
		return
	}
	cnt, k := binary.Uvarint(b)
	b = b[k:]
	m := map[string]int32{}
	for i := 0; i < int(cnt); i++ {
		var name string
		name, b, ok = readStr(b)
		if !ok || len(b) == 0 {
			return
		}
		has := b[0] != 0
		b = b[1:]
		m[name] = int32(i)
		if has {
			// known pack(core)を使うので中身は送られていない前提。来たら以降は読めないので止める。
			Entries[reg] = m
			return
		}
	}
	Entries[reg] = m
}

func registryDataID() int32 { return vanilla.Packet("configuration", "clientbound", "registry_data") }

// BiomeID はバイオーム名(minecraft:plains)のクライアント側の番号。知らない名前は plains。
func BiomeID(name string) int32 {
	if v, ok := Entries["minecraft:worldgen/biome"][name]; ok {
		return v
	}
	return PlainsIndex
}
