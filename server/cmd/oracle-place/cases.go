package main

import (
	"fmt"
	"math/rand"
	"os"
	"sort"
	"strconv"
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
	case suite == "conn":
		return conn()
	case suite == "rs":
		return rs()
	case strings.HasPrefix(suite, "file:"):
		return fileCases(suite[5:])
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

// conn は、周りのブロックによって形が変わるもの(つながり・階段の角・ドアの蝶番・ハーフ)を、周りをランダムに変えて調べる。
func conn() []Case {
	rnd := rand.New(rand.NewSource(1))
	var out []Case
	pick := func(p []string) string { return p[rnd.Intn(len(p))] }
	dirs := []string{"north", "east", "south", "west"}
	stairPool := func() string {
		sh := []string{"straight", "straight", "inner_left", "outer_right"}
		return fmt.Sprintf("minecraft:oak_stairs[facing=%s,half=%s,shape=%s]", pick(dirs), pick([]string{"bottom", "top"}), pick(sh))
	}
	solid := []string{"minecraft:stone", "minecraft:glass", "minecraft:oak_leaves", "minecraft:pumpkin", "minecraft:oak_slab[type=bottom]", "minecraft:oak_slab[type=top]", "minecraft:chest[facing=north]"}
	type spec struct {
		item string
		pool func() string
		n    int
	}
	specs := []spec{
		{"minecraft:oak_fence", func() string {
			return pick([]string{"air", "minecraft:stone", "minecraft:oak_fence", "minecraft:nether_brick_fence", "minecraft:oak_fence_gate[facing=north]", "minecraft:oak_fence_gate[facing=east]", "minecraft:glass", "minecraft:oak_leaves", "minecraft:pumpkin", "minecraft:oak_slab[type=bottom]", "minecraft:oak_stairs[facing=north]", "minecraft:iron_bars", "minecraft:cobblestone_wall"})
		}, 120},
		{"minecraft:nether_brick_fence", func() string {
			return pick([]string{"air", "minecraft:stone", "minecraft:oak_fence", "minecraft:nether_brick_fence", "minecraft:spruce_fence_gate[facing=south]", "minecraft:glass"})
		}, 40},
		{"minecraft:glass_pane", func() string {
			return pick([]string{"air", "minecraft:stone", "minecraft:glass_pane", "minecraft:iron_bars", "minecraft:cobblestone_wall", "minecraft:glass", "minecraft:oak_leaves", "minecraft:oak_fence", "minecraft:oak_slab[type=bottom]", "minecraft:oak_stairs[facing=north]"})
		}, 100},
		{"minecraft:iron_bars", func() string {
			return pick([]string{"air", "minecraft:stone", "minecraft:glass_pane", "minecraft:iron_bars", "minecraft:cobblestone_wall", "minecraft:oak_fence"})
		}, 60},
		{"minecraft:cobblestone_wall", func() string {
			return pick([]string{"air", "minecraft:stone", "minecraft:cobblestone_wall", "minecraft:mossy_cobblestone_wall", "minecraft:glass_pane", "minecraft:oak_fence_gate[facing=north]", "minecraft:oak_fence_gate[facing=east]", "minecraft:glass", "minecraft:oak_leaves", "minecraft:oak_slab[type=bottom]", "minecraft:oak_stairs[facing=east]", "minecraft:oak_fence"})
		}, 160},
		{"minecraft:oak_stairs", stairPool, 160},
		{"minecraft:oak_door", func() string {
			return pick([]string{"air", "minecraft:stone", "minecraft:oak_door[facing=north,half=lower,hinge=left]", "minecraft:oak_door[facing=east,half=lower,hinge=right]", "minecraft:oak_door[facing=south,half=lower,hinge=left]", "minecraft:oak_door[facing=west,half=lower,hinge=right]", "minecraft:oak_slab[type=bottom]", "minecraft:glass"})
		}, 120},
		{"minecraft:chest", func() string {
			return pick([]string{"air", "minecraft:stone", "minecraft:chest[facing=north,type=single]", "minecraft:chest[facing=east,type=single]", "minecraft:chest[facing=south,type=single]", "minecraft:chest[facing=west,type=single]", "minecraft:trapped_chest[facing=north]", "minecraft:ender_chest[facing=north]"})
		}, 80},
		{"minecraft:trapped_chest", func() string {
			return pick([]string{"air", "minecraft:chest[facing=north]", "minecraft:trapped_chest[facing=north]", "minecraft:trapped_chest[facing=east]"})
		}, 30},
		{"minecraft:oak_slab", func() string { return pick(solid) }, 30},
		{"minecraft:redstone", func() string {
			return pick([]string{"air", "minecraft:stone", "minecraft:redstone_wire[north=side,east=side,south=side,west=side]", "minecraft:redstone_block", "minecraft:lever", "minecraft:oak_slab[type=top]", "minecraft:repeater[facing=north]", "minecraft:redstone_torch", "minecraft:observer[facing=north]"})
		}, 120},
		{"minecraft:rail", func() string {
			return pick([]string{"air", "minecraft:stone", "minecraft:rail[shape=north_south]", "minecraft:rail[shape=east_west]", "minecraft:powered_rail[shape=north_south]", "minecraft:rail[shape=ascending_east]"})
		}, 60},
		{"minecraft:glow_lichen", func() string { return pick([]string{"air", "minecraft:stone", "minecraft:glow_lichen[north=true]"}) }, 10},
		{"minecraft:tripwire_hook", func() string { return pick([]string{"air", "minecraft:stone", "minecraft:tripwire"}) }, 10},
	}
	for _, sp := range specs {
		for i := 0; i < sp.n; i++ {
			setup := []Block{{X: -2, Y: 0, Z: -2, X2: 2, Y2: 0, Z2: 2, State: "minecraft:stone", Fill: true}}
			for _, o := range [][3]int{{1, 1, 0}, {-1, 1, 0}, {0, 1, 1}, {0, 1, -1}} {
				if s := sp.pool(); s != "air" {
					setup = append(setup, Block{X: o[0], Y: o[1], Z: o[2], State: s})
				}
			}
			// 上や、1段上の隣
			if rnd.Intn(3) == 0 {
				if s := pick(append([]string{"minecraft:stone", "minecraft:torch", "minecraft:oak_slab[type=bottom]", "minecraft:cobblestone_wall", "minecraft:oak_sign[rotation=0]", "minecraft:glass_pane"}, solid...)); true {
					setup = append(setup, Block{X: 0, Y: 2, Z: 0, State: s})
				}
			}
			y := yaws[rnd.Intn(len(yaws))]
			cu := cursorsFor(1)[rnd.Intn(4)]
			out = append(out, Case{Item: sp.item, Setup: setup, Click: [3]int{0, 0, 0}, Face: 1, Cursor: cu, Yaw: y, Pitch: 0})
		}
	}
	// 同じブロックをクリックして重ねる(ハーフ・雪・ろうそく など)
	for _, it := range []string{"oak_slab", "snow", "white_candle", "sea_pickle", "turtle_egg", "pink_petals", "oak_stairs"} {
		var bases []string
		switch it {
		case "oak_slab":
			bases = []string{"minecraft:oak_slab[type=bottom]", "minecraft:oak_slab[type=top]", "minecraft:oak_slab[type=double]", "minecraft:oak_slab[type=bottom,waterlogged=true]"}
		case "snow":
			bases = []string{"minecraft:snow[layers=1]", "minecraft:snow[layers=4]", "minecraft:snow[layers=7]", "minecraft:snow[layers=8]"}
		case "white_candle":
			bases = []string{"minecraft:white_candle[candles=1]", "minecraft:white_candle[candles=3]", "minecraft:white_candle[candles=4]", "minecraft:red_candle[candles=2]"}
		case "sea_pickle":
			bases = []string{"minecraft:sea_pickle[pickles=1]", "minecraft:sea_pickle[pickles=4]"}
		case "turtle_egg":
			bases = []string{"minecraft:turtle_egg[eggs=1]", "minecraft:turtle_egg[eggs=4]"}
		case "pink_petals":
			bases = []string{"minecraft:pink_petals[flower_amount=1,facing=north]", "minecraft:pink_petals[flower_amount=4,facing=east]"}
		case "oak_stairs":
			bases = []string{"minecraft:oak_stairs[facing=north]", "minecraft:short_grass", "minecraft:water[level=0]", "minecraft:lava[level=0]", "minecraft:snow[layers=1]", "minecraft:snow[layers=3]"}
		}
		for _, b := range bases {
			setup := []Block{{X: -2, Y: -1, Z: -2, X2: 2, Y2: -1, Z2: 2, State: "minecraft:stone", Fill: true}, blk(0, 0, 0, b)}
			for _, f := range []int{0, 1, 2, 3, 4, 5} {
				for _, y := range []float32{0, 90} {
					for _, sn := range []bool{false, true} {
						for _, cu := range cursorsFor(f)[:4:4] {
							out = append(out, Case{Item: "minecraft:" + it, Setup: setup, Click: [3]int{0, 0, 0}, Face: f, Cursor: cu, Yaw: y, Sneak: sn})
						}
					}
				}
			}
		}
	}
	return out
}

// rs は、レッドストーン回路まわり(粉・トーチ・リピーター・ランプ・ドア類・観察者・動力レールなど)を、
// 周りに信号源や回路部品をランダムに置いて調べる。
func rs() []Case {
	rnd := rand.New(rand.NewSource(7))
	var out []Case
	pick := func(p []string) string { return p[rnd.Intn(len(p))] }
	dirs := []string{"north", "east", "south", "west"}
	d4 := func() string { return pick(dirs) }
	pool := func() string {
		switch rnd.Intn(18) {
		case 0, 1:
			return "air"
		case 2:
			return "minecraft:stone"
		case 3:
			return "minecraft:redstone_block"
		case 4:
			return "minecraft:redstone_wire[north=side,east=side,south=side,west=side,power=" + fmt.Sprint(rnd.Intn(16)) + "]"
		case 5:
			return "minecraft:redstone_torch[lit=" + pick([]string{"true", "false"}) + "]"
		case 6:
			return "minecraft:redstone_wall_torch[facing=" + d4() + ",lit=" + pick([]string{"true", "false"}) + "]"
		case 7:
			return "minecraft:repeater[facing=" + d4() + ",powered=" + pick([]string{"true", "false"}) + ",delay=" + fmt.Sprint(1+rnd.Intn(4)) + "]"
		case 8:
			return "minecraft:observer[facing=" + d4() + ",powered=" + pick([]string{"true", "false"}) + "]"
		case 9:
			return "minecraft:lever[face=floor,facing=" + d4() + ",powered=" + pick([]string{"true", "false"}) + "]"
		case 10:
			return "minecraft:stone_button[face=floor,facing=" + d4() + ",powered=" + pick([]string{"true", "false"}) + "]"
		case 11:
			return "minecraft:redstone_lamp[lit=" + pick([]string{"true", "false"}) + "]"
		case 12:
			return "minecraft:powered_rail[shape=north_south,powered=" + pick([]string{"true", "false"}) + "]"
		case 13:
			return "minecraft:oak_door[facing=" + d4() + ",half=lower,hinge=left,open=false,powered=false]"
		case 14:
			return "minecraft:oak_slab[type=top]"
		case 15:
			return "minecraft:glass"
		case 16:
			return "minecraft:stone_pressure_plate[powered=" + pick([]string{"true", "false"}) + "]"
		default:
			return "minecraft:target"
		}
	}
	items := []struct {
		item string
		n    int
	}{
		{"minecraft:redstone", 300}, {"minecraft:redstone_torch", 150}, {"minecraft:repeater", 150}, {"minecraft:observer", 100},
		{"minecraft:redstone_lamp", 100}, {"minecraft:oak_door", 100}, {"minecraft:oak_trapdoor", 80}, {"minecraft:oak_fence_gate", 80},
		{"minecraft:powered_rail", 100}, {"minecraft:note_block", 40}, {"minecraft:dispenser", 40}, {"minecraft:redstone_block", 100},
		{"minecraft:lever", 60}, {"minecraft:stone_button", 60}, {"minecraft:stone", 150},
	}
	for _, sp := range items {
		for i := 0; i < sp.n; i++ {
			setup := []Block{{X: -2, Y: 0, Z: -2, X2: 2, Y2: 0, Z2: 2, State: "minecraft:stone", Fill: true}}
			for _, o := range [][3]int{{1, 1, 0}, {-1, 1, 0}, {0, 1, 1}, {0, 1, -1}, {1, 1, 1}, {-1, 1, -1}} {
				if s := pool(); s != "air" {
					setup = append(setup, Block{X: o[0], Y: o[1], Z: o[2], State: s})
				}
			}
			if rnd.Intn(2) == 0 {
				if s := pool(); s != "air" {
					setup = append(setup, Block{X: 0, Y: 2, Z: 0, State: s})
				}
			}
			y := yaws[rnd.Intn(len(yaws))]
			cu := cursorsFor(1)[rnd.Intn(4)]
			out = append(out, Case{Item: sp.item, Setup: setup, Click: [3]int{0, 0, 0}, Face: 1, Cursor: cu, Yaw: y, Pitch: 0})
		}
	}
	return out
}

// fileCases は、手で書いた場面を読む。1行1件で「アイテム;yaw;x,y,z 状態;x,y,z 状態;...」(床は自動で y=0 に石)。
func fileCases(path string) []Case {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []Case
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, ";")
		yaw, _ := strconv.ParseFloat(f[1], 32)
		setup := []Block{{X: -2, Y: 0, Z: -2, X2: 2, Y2: 0, Z2: 2, State: "minecraft:stone", Fill: true}}
		for _, p := range f[2:] {
			var x, y, z int
			var st string
			i := strings.Index(p, " ")
			fmt.Sscanf(p[:i], "%d,%d,%d", &x, &y, &z)
			st = p[i+1:]
			setup = append(setup, Block{X: x, Y: y, Z: z, State: st})
		}
		out = append(out, Case{Item: f[0], Setup: setup, Click: [3]int{0, 0, 0}, Face: 1, Cursor: [3]float64{0.75, 1, 0.75}, Yaw: float32(yaw)})
	}
	return out
}
