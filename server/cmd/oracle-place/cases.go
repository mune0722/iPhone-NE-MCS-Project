package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

var yaws = []float32{0, 45, 90, 135, 180, -135, -90, -45}
var pitches = []float32{0, 60, -60, 90, -90}

// cursorFor は面ごとに、その面の上のカーソル位置を返す(4通り)。
func cursorsFor(face int) [][3]float64 {
	var out [][3]float64
	for _, a := range []float64{0.25, 0.75} {
		for _, b := range []float64{0.25, 0.75} {
			switch face {
			case 0:
				out = append(out, [3]float64{a, 0, b})
			case 1:
				out = append(out, [3]float64{a, 1, b})
			case 2:
				out = append(out, [3]float64{a, b, 0})
			case 3:
				out = append(out, [3]float64{a, b, 1})
			case 4:
				out = append(out, [3]float64{0, b, a})
			case 5:
				out = append(out, [3]float64{1, b, a})
			}
		}
	}
	return out
}

func blk(x, y, z int, s string) Block { return Block{X: x, Y: y, Z: z, State: s} }

// 場面
func floorScene(base string) []Block {
	return []Block{{X: -2, Y: -1, Z: -2, X2: 2, Y2: -1, Z2: 2, State: "minecraft:stone", Fill: true}, blk(0, 0, 0, base)}
}

func airScene(base string) []Block { return []Block{blk(0, 0, 0, base)} }

// itemBlocks はアイテムごとに、置かれうるブロックの名前を返す。
func itemBlocks() map[string][]string {
	m := map[string][]string{}
	for i := range blockstate.States {
		s := &blockstate.States[i]
		if i > 0 && blockstate.States[i-1].Block == s.Block {
			continue
		}
		if s.Item == "" || s.Item == "minecraft:air" {
			continue
		}
		m[s.Item] = append(m[s.Item], s.Block)
	}
	return m
}

type genOpt struct {
	faces   []int
	yaws    []float32
	pitches []float32
	cursors func(face int) [][3]float64
}

var fullOpt = genOpt{faces: []int{0, 1, 2, 3, 4, 5}, yaws: yaws, pitches: pitches, cursors: cursorsFor}
var smallOpt = genOpt{
	faces: []int{0, 1, 2, 3, 4, 5}, yaws: []float32{0, 90, 180, -90}, pitches: []float32{0, 60, -60},
	cursors: func(face int) [][3]float64 { c := cursorsFor(face); return [][3]float64{c[0], c[3]} },
}

func add(out *[]Case, item string, setup []Block, click [3]int, o genOpt) {
	for _, f := range o.faces {
		for _, y := range o.yaws {
			for _, p := range o.pitches {
				for _, cu := range o.cursors(f) {
					*out = append(*out, Case{Item: item, Setup: setup, Click: click, Face: f, Cursor: cu, Yaw: y, Pitch: p})
				}
			}
		}
	}
}

var prefixWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields("white orange magenta light_blue yellow lime pink gray light_gray cyan purple blue brown green red black " +
		"oak spruce birch jungle acacia dark_oak mangrove cherry pale_oak bamboo crimson warped " +
		"waxed exposed weathered oxidized") {
		prefixWords[w] = true
	}
}

// classOf はブロック名を種類にまとめる(色・木・銅の段階を除いた最後の単語など)。
func classOf(block string) string {
	n := strings.TrimPrefix(block, "minecraft:")
	parts := strings.Split(n, "_")
	return parts[len(parts)-1]
}

func signature(block string) string {
	b := blockstate.Blocks[block]
	return strings.Join(b.Props, ",")
}

func ceilingScene(base string) []Block {
	return []Block{{X: -2, Y: 1, Z: -2, X2: 2, Y2: 1, Z2: 2, State: "minecraft:stone", Fill: true}, blk(0, 1, 0, base)}
}

// broad は全アイテムを種類ごとに代表だけ丁寧に、他は少なめに調べる。
func broad() []Case {
	var out []Case
	ib := itemBlocks()
	var names []string
	for k := range ib {
		names = append(names, k)
	}
	sort.Strings(names)
	seen := map[string]bool{}
	big := genOpt{faces: []int{1, 2, 3, 4, 5}, yaws: []float32{0, 90, 180, -90}, pitches: []float32{0, 60, -60},
		cursors: func(face int) [][3]float64 { c := cursorsFor(face); return [][3]float64{c[0], c[3]} }}
	tiny := genOpt{faces: []int{1, 2, 5}, yaws: []float32{0, 90}, pitches: []float32{0},
		cursors: func(face int) [][3]float64 { return [][3]float64{cursorsFor(face)[0]} }}
	up := genOpt{faces: []int{0}, yaws: []float32{0, 90, 180, -90}, pitches: []float32{0, 60},
		cursors: func(face int) [][3]float64 { return [][3]float64{cursorsFor(face)[0]} }}
	for _, it := range names {
		blocks := ib[it]
		key := classOf(blocks[0]) + "|" + signature(blocks[0])
		o := tiny
		if !seen[key] {
			seen[key] = true
			o = big
		}
		add(&out, it, floorScene("minecraft:stone"), [3]int{0, 0, 0}, o)
		add(&out, it, ceilingScene("minecraft:stone"), [3]int{0, 1, 0}, up)
		if o.faces != nil && len(o.yaws) > 2 {
			add(&out, it, airScene("minecraft:stone"), [3]int{0, 0, 0}, tiny)
		}
	}
	return out
}

// GenCases は suite に応じたケースの一覧を作る。
func GenCases(suite string) []Case {
	var out []Case
	items := vanilla.Registries["minecraft:item"]
	_ = items
	ib := itemBlocks()
	var names []string
	for k := range ib {
		names = append(names, k)
	}
	sort.Strings(names)
	switch {
	case suite == "broad":
		return broad()
	case strings.HasPrefix(suite, "items:"):
		for _, n := range strings.Split(suite[6:], ",") {
			it := "minecraft:" + n
			add(&out, it, floorScene("minecraft:stone"), [3]int{0, 0, 0}, fullOpt)
			add(&out, it, airScene("minecraft:stone"), [3]int{0, 0, 0}, smallOpt)
			add(&out, it, airScene("minecraft:stone")[:0:0], [3]int{0, 0, 0}, genOpt{})
		}
	}
	_ = fmt.Sprint
	return out
}
