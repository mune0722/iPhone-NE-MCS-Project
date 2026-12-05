// Package vanilla はバニラ 26.3 の公式データ生成機能(--reports)から取り出した一覧。
// レジストリ(アイテムなど)の番号と、パケットの番号。
package vanilla

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"io"
)

const (
	Version         = "26.3"
	ProtocolVersion = 777
)

//go:embed registries.json.gz
var registriesRaw []byte

//go:embed packets.json.gz
var packetsRaw []byte

// Registries は レジストリ名 → (要素名 → 番号)。例: Registries["minecraft:item"]["minecraft:stone"]
var Registries map[string]map[string]int32

// Packets は 段階 → 向き → パケット名 → 番号。例: Packets["play"]["clientbound"]["minecraft:login"]
var Packets map[string]map[string]map[string]int32

func gunzip(b []byte) []byte {
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		panic(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		panic(err)
	}
	return out
}

func init() {
	var regs map[string]struct {
		Entries map[string]struct {
			ProtocolID int32 `json:"protocol_id"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(gunzip(registriesRaw), &regs); err != nil {
		panic(err)
	}
	Registries = map[string]map[string]int32{}
	for name, r := range regs {
		m := map[string]int32{}
		for k, e := range r.Entries {
			m[k] = e.ProtocolID
		}
		Registries[name] = m
	}
	var pk map[string]map[string]map[string]struct {
		ProtocolID int32 `json:"protocol_id"`
	}
	if err := json.Unmarshal(gunzip(packetsRaw), &pk); err != nil {
		panic(err)
	}
	Packets = map[string]map[string]map[string]int32{}
	for phase, dirs := range pk {
		Packets[phase] = map[string]map[string]int32{}
		for dir, list := range dirs {
			m := map[string]int32{}
			for name, p := range list {
				m[name] = p.ProtocolID
			}
			Packets[phase][dir] = m
		}
	}
}

// Packet はパケット番号を返す。見つからなければ panic(起動時に気づけるように)。
func Packet(phase, dir, name string) int32 {
	id, ok := Packets[phase][dir]["minecraft:"+name]
	if !ok {
		panic("パケットが見つからない: " + phase + "/" + dir + "/" + name)
	}
	return id
}
