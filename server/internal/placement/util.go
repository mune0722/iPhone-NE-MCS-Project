package placement

import (
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// overlay は元の世界の上に変更を重ねる(元は書き換えない)。
type overlay struct {
	base World
	m    map[[3]int]uint16
	log  [][3]int // 変更の順
}

func newOverlay(w World) *overlay { return &overlay{base: w, m: map[[3]int]uint16{}} }

func (o *overlay) Get(x, y, z int) uint16 {
	if v, ok := o.m[[3]int{x, y, z}]; ok {
		return v
	}
	return o.base.Get(x, y, z)
}

func (o *overlay) set(x, y, z int, s uint16) {
	k := [3]int{x, y, z}
	if _, ok := o.m[k]; !ok {
		o.log = append(o.log, k)
	}
	o.m[k] = s
}

func (o *overlay) at(p [3]int) uint16 { return o.Get(p[0], p[1], p[2]) }

func rel(p [3]int, d int) [3]int {
	return [3]int{p[0] + Offsets[d][0], p[1] + Offsets[d][1], p[2] + Offsets[d][2]}
}

func bname(s uint16) string { return strings.TrimPrefix(st(s).Block, "minecraft:") }

func prop(s uint16, k string) string { return st(s).Props[k] }

func hasProp(s uint16, k string) bool { _, ok := st(s).Props[k]; return ok }

func with(s uint16, k, v string) uint16 {
	n, ok := blockstate.With(int32(s), k, v)
	if !ok {
		return s
	}
	return uint16(n)
}

func withDir(s uint16, k string, d int) uint16 { return with(s, k, dirNames[d]) }

func dirOf(v string) int {
	for i, n := range dirNames {
		if n == v {
			return i
		}
	}
	return -1
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func defaultOf(name string) (uint16, bool) {
	b, ok := blockstate.Blocks["minecraft:"+name]
	if !ok {
		return 0, false
	}
	return uint16(b.Default), true
}

func sameBlock(a, b uint16) bool { return st(a).Block == st(b).Block }

func isWaterSource(s uint16) bool {
	f := st(s).Fluid
	return f != nil && f.Type == "minecraft:water" && f.Source
}

func isAir(s uint16) bool { return st(s).Air }

// sturdy は面 d(その状態の d 側の面)が丸ごと支えになるか。
func sturdy(s uint16, d int) bool {
	x := st(s).Sturdy
	return len(x) == 6 && x[d] == '1'
}

func fullBlock(s uint16) bool { return st(s).FullCollision }

// itemBlocks はアイテム名から、置かれうるブロック名の一覧。
var itemBlocks = func() map[string][]string {
	m := map[string][]string{}
	for i := range blockstate.States {
		s := &blockstate.States[i]
		if i > 0 && blockstate.States[i-1].Block == s.Block {
			continue
		}
		if s.Item == "" || s.Item == "minecraft:air" {
			continue
		}
		m[s.Item] = append(m[s.Item], strings.TrimPrefix(s.Block, "minecraft:"))
	}
	return m
}()

// BlockName はブロックの名前(minecraft: なし)。
func BlockName(s uint16) string { return bname(s) }

// BlockInTag は state のブロックがタグ(名前空間なし)に入っているか。
func BlockInTag(tagName string, s uint16) bool { return tags[tagName][bname(s)] }

// BlockResistance は Block.getExplosionResistance(名前空間つきでも可)。
func BlockResistance(name string) float32 {
	if len(name) > 10 && name[:10] == "minecraft:" {
		name = name[10:]
	}
	return blockResistance[name]
}
