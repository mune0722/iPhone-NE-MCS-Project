package main

import (
	"fmt"
	"math/rand"
	"strings"
)

// scenario はバニラとこちらの両方に同じ順で流すコマンドと、比べる時刻(tick)。
// 座標は原点 (ox, oy, oz) からの相対で書き、cmds が絶対座標のコマンド文字列にする。
// 使えるコマンドは setblock と fill だけ(両方が同じ意味で実行できるもの)。
type scenario struct {
	name  string
	build func(g *gen)
	steps []int // 比べる時刻(ここまでの合計 tick)
}

// gen はコマンドを集める。座標は原点を足して絶対にする。
type gen struct {
	ox, oy, oz int
	cmds       []string
	rng        *rand.Rand
}

func (g *gen) set(x, y, z int, block string) {
	g.cmds = append(g.cmds, fmt.Sprintf("setblock %d %d %d %s", g.ox+x, g.oy+y, g.oz+z, block))
}

func (g *gen) fill(x1, y1, z1, x2, y2, z2 int, block string) {
	g.cmds = append(g.cmds, fmt.Sprintf("fill %d %d %d %d %d %d %s", g.ox+x1, g.oy+y1, g.oz+z1, g.ox+x2, g.oy+y2, g.oz+z2, block))
}

// 検査する範囲(原点からの相対)
const (
	halfX  = 20
	halfZ  = 20
	minRel = -1 // 原点より下 1 段(床)
	maxRel = 24 // 上
)

// 共通の準備:床を石にして、上を空気にする。
func (g *gen) prepare() {
	g.fill(-halfX, -1, -halfZ, halfX, -1, halfZ, "stone")
	// /fill は 32768 ブロックまで。高さで分ける。
	g.fill(-halfX, 0, -halfZ, halfX, 11, halfZ, "air")
	g.fill(-halfX, 12, -halfZ, halfX, maxRel, halfZ, "air")
}

var longSteps = []int{1, 4, 5, 6, 9, 10, 11, 15, 16, 20, 25, 30, 40, 60, 100, 200, 400, 800}

func scenarios() []scenario {
	return []scenario{
		{"water_source", func(g *gen) { g.set(0, 0, 0, "water") }, longSteps},
		{"water_source_ledge", func(g *gen) {
			g.fill(-3, 0, -3, 3, 1, 3, "stone")
			g.set(0, 2, 0, "water")
		}, longSteps},
		{"water_hole_near", func(g *gen) {
			g.set(3, -1, 0, "air") // 3 先の床に穴
			g.fill(3, -1, 0, 3, -1, 0, "air")
			g.set(0, 0, 0, "water")
		}, longSteps},
		{"water_hole_two", func(g *gen) {
			g.set(3, -1, 0, "air")
			g.set(-2, -1, 1, "air")
			g.set(0, 0, 0, "water")
		}, longSteps},
		{"water_hole_far", func(g *gen) {
			g.set(6, -1, 0, "air")
			g.set(0, 0, 0, "water")
		}, longSteps},
		{"water_corridor", func(g *gen) {
			// 壁で作った回廊の先に穴
			g.fill(-5, 0, -2, 8, 1, 2, "stone")
			g.fill(-4, 0, 0, 7, 1, 0, "air")
			g.fill(7, 0, 0, 7, 0, 2, "air")
			g.fill(7, 0, 2, 3, 0, 2, "air")
			g.set(3, -1, 2, "air")
			g.set(-4, 0, 0, "water")
		}, longSteps},
		{"water_infinite", func(g *gen) {
			g.set(0, 0, 0, "water")
			g.set(2, 0, 0, "water")
		}, longSteps},
		{"water_infinite_hole_below", func(g *gen) {
			g.set(1, -1, 0, "air")
			g.set(0, 0, 0, "water")
			g.set(2, 0, 0, "water")
		}, longSteps},
		{"water_pool", func(g *gen) {
			g.fill(-3, 0, -3, 3, 0, 3, "stone")
			g.fill(-2, 0, -2, 2, 0, 2, "air")
			g.fill(-2, 0, -2, 2, 0, -2, "water")
		}, longSteps},
		{"water_remove_source", func(g *gen) {
			g.set(0, 0, 0, "water")
			g.cmds = append(g.cmds, "#wait 100")
			g.set(0, 0, 0, "air")
		}, []int{1, 5, 100, 101, 105, 106, 110, 120, 150, 200, 300, 500, 800}},
		{"water_remove_one_of_two", func(g *gen) {
			g.set(0, 0, 0, "water")
			g.set(1, 0, 0, "water")
			g.cmds = append(g.cmds, "#wait 100")
			g.set(0, 0, 0, "air")
		}, []int{100, 101, 105, 110, 150, 200, 300, 500, 800}},
		{"water_fall_column", func(g *gen) {
			g.fill(-6, 0, -6, 6, 0, 6, "stone")
			g.fill(0, 0, 0, 0, 0, 0, "air")
			g.set(0, 10, 0, "water")
		}, longSteps},
		{"water_ceiling", func(g *gen) {
			g.fill(-4, 3, -4, 4, 3, 4, "stone")
			g.set(0, 2, 0, "water")
			g.set(0, 0, 0, "water")
		}, longSteps},
		{"water_block_below_replaced", func(g *gen) {
			g.set(0, 0, 0, "water")
			g.cmds = append(g.cmds, "#wait 100")
			g.set(2, 0, 0, "stone")
			g.set(0, 0, 0, "air")
		}, []int{100, 101, 110, 200, 400, 800}},
		{"water_three_sources_side", func(g *gen) {
			g.set(0, 0, 0, "water")
			g.set(1, 0, 0, "water")
			g.set(-1, 0, 0, "water")
			g.set(0, 0, 1, "water")
			g.set(0, -1, 0, "air")
		}, longSteps},
		{"water_gallery_shapes", func(g *gen) {
			// 形のあるブロックが水の通り道にある(周りは空気。隣どうしで形が変わらないよう間を空ける)
			blocks := []string{
				"oak_slab[type=bottom]", "oak_slab[type=top]", "oak_slab[type=double]",
				"oak_stairs[facing=north,half=bottom,shape=straight]", "oak_stairs[facing=east,half=top,shape=straight]",
				"glass", "glass_pane", "iron_bars", "oak_fence", "oak_fence_gate[facing=north]",
				"oak_trapdoor[facing=north,half=bottom,open=false]", "oak_trapdoor[facing=east,half=top,open=true]",
				"white_carpet", "torch", "oak_sign[rotation=0]", "ladder[facing=north]", "snow[layers=3]",
				"cobblestone_wall", "chest[facing=north,type=single]", "lantern[hanging=false]", "sea_pickle[pickles=2]",
				"short_grass", "oak_pressure_plate", "stone_button[face=floor,facing=north]", "rail[shape=north_south]",
				// 置いた直後に周りを見て形・生存が変わるもの(竹・サボテン・葉の距離など)は設置の担当で確かめるので入れない
				"cobweb", "farmland[moisture=3]",
			}
			for i, b := range blocks {
				x := -6 + (i%6)*3
				z := -10 + (i/6)*4
				g.set(x, 0, z, b)
			}
			g.set(-9, 0, -10, "water")
			g.set(-9, 0, -6, "water")
			g.set(-9, 0, -2, "water")
			g.set(-9, 0, 2, "water")
			g.set(-9, 0, 6, "water")
		}, longSteps},
		{"water_gallery_doors", func(g *gen) {
			g.set(2, 0, 0, "oak_door[facing=east,half=lower,hinge=left,open=false]")
			g.set(2, 1, 0, "oak_door[facing=east,half=upper,hinge=left,open=false]")
			g.set(2, 0, 4, "oak_door[facing=east,half=lower,hinge=left,open=true]")
			g.set(2, 1, 4, "oak_door[facing=east,half=upper,hinge=left,open=true]")
			g.set(0, 0, 0, "water")
			g.set(0, 0, 4, "water")
		}, longSteps},
		{"water_waterlog", func(g *gen) {
			// 水源2つにはさまれたハーフブロック・階段は水張りになる(下が固体なので水源化)
			g.set(0, 0, 0, "water")
			g.set(1, 0, 0, "oak_slab[type=bottom]")
			g.set(2, 0, 0, "water")
			g.set(0, 0, 4, "water")
			g.set(1, 0, 4, "oak_stairs[facing=east,half=bottom,shape=straight]")
			g.set(2, 0, 4, "water")
			g.set(0, 0, 8, "water")
			g.set(1, 0, 8, "oak_slab[type=top]")
			g.set(2, 0, 8, "water")
			g.set(0, 0, 12, "water")
			g.set(1, 0, 12, "oak_trapdoor[facing=north,half=bottom,open=false]")
			g.set(2, 0, 12, "water")
			g.set(5, 0, -4, "water")
			g.set(6, 0, -4, "kelp[age=0]")
			g.set(7, 0, -4, "water")
			g.set(5, 0, -8, "water")
			g.set(6, 0, -8, "seagrass")
			g.set(7, 0, -8, "water")
		}, longSteps},
		{"lava_source", func(g *gen) { g.set(0, 0, 0, "lava") }, longSteps},
		{"lava_ledge", func(g *gen) {
			g.fill(-3, 0, -3, 3, 1, 3, "stone")
			g.set(0, 2, 0, "lava")
		}, longSteps},
		{"lava_hole", func(g *gen) {
			g.set(2, -1, 0, "air")
			g.set(0, 0, 0, "lava")
		}, longSteps},
		{"lava_remove_source", func(g *gen) {
			g.set(0, 0, 0, "lava")
			g.cmds = append(g.cmds, "#wait 300")
			g.set(0, 0, 0, "air")
		}, []int{100, 300, 301, 330, 360, 400, 500, 700, 1000, 1500}},
		{"lava_water_flows_meet", func(g *gen) {
			g.set(0, 0, 0, "lava")
			g.set(6, 0, 0, "water")
		}, longSteps},
		{"lava_water_adjacent", func(g *gen) {
			g.set(0, 0, 0, "lava")
			g.set(1, 0, 0, "water")
		}, longSteps},
		{"lava_water_above", func(g *gen) {
			g.set(0, 0, 0, "lava")
			g.set(0, 1, 0, "water")
		}, longSteps},
		{"lava_water_below", func(g *gen) {
			g.set(0, 1, 0, "lava")
			g.set(0, 0, 0, "water")
		}, longSteps},
		{"lava_falls_into_water", func(g *gen) {
			g.fill(-3, 0, -3, 3, 0, 3, "stone")
			g.fill(-2, 0, -2, 2, 0, 2, "water")
			g.fill(0, 1, 0, 0, 2, 0, "stone")
			g.set(0, 3, 0, "lava")
		}, longSteps},
		{"water_falls_into_lava", func(g *gen) {
			g.fill(-3, 0, -3, 3, 0, 3, "stone")
			g.fill(-2, 0, -2, 2, 0, 2, "lava")
			g.fill(0, 1, 0, 0, 2, 0, "stone")
			g.set(0, 3, 0, "water")
		}, longSteps},
		{"lava_flowing_meets_water_source", func(g *gen) {
			g.set(0, 0, 0, "lava")
			g.set(3, 0, 0, "water")
		}, longSteps},
		{"lava_soulsoil_blueice", func(g *gen) {
			g.set(0, -1, 0, "soul_soil")
			g.set(1, 0, 0, "blue_ice")
			g.set(0, 0, 0, "lava")
		}, longSteps},
		{"lava_infinite_no", func(g *gen) {
			g.set(0, 0, 0, "lava")
			g.set(2, 0, 0, "lava")
		}, longSteps},
		{"mixed_pools", func(g *gen) {
			g.set(-8, 0, 0, "water")
			g.set(8, 0, 0, "lava")
			g.set(0, 0, -8, "water")
			g.set(0, 0, 8, "lava")
			g.set(0, 0, 0, "water")
		}, longSteps},
		// --- レッドストーン(総監督の検証用) ---
		{"rs_piston_push", func(g *gen) {
			g.set(0, 0, 0, "piston[facing=east]")
			g.set(1, 0, 0, "stone")
			g.set(2, 0, 0, "dirt")
			g.set(-1, 0, 0, "redstone_block")
		}, rsSteps},
		{"rs_sticky_retract", func(g *gen) {
			g.set(0, 0, 0, "sticky_piston[facing=east]")
			g.set(1, 0, 0, "stone")
			g.set(-1, 0, 0, "redstone_block")
			g.set(-1, 0, 2, "stone")
		}, rsSteps},
		{"rs_piston_slime", func(g *gen) {
			g.set(0, 0, 0, "sticky_piston[facing=up]")
			g.fill(-1, 1, -1, 1, 1, 1, "slime_block")
			g.set(0, 2, 0, "stone")
			g.set(1, 2, 0, "oak_planks")
			g.set(0, 0, 1, "lever[face=floor,facing=north,powered=true]")
		}, rsSteps},
		{"rs_torch_clock", func(g *gen) {
			g.set(0, 0, 0, "stone")
			g.set(1, 0, 0, "redstone_wall_torch[facing=east]")
			g.set(2, 0, 0, "redstone_wire")
			g.set(2, 0, 1, "repeater[facing=north,delay=1]")
			g.set(1, 0, 1, "redstone_wire")
			g.set(0, 0, 1, "redstone_wire")
			g.set(-1, 0, 0, "redstone_lamp")
		}, rsSteps},
		{"rs_repeater_line", func(g *gen) {
			g.set(-1, 0, 0, "lever[face=floor,facing=east,powered=true]")
			g.set(0, 0, 0, "repeater[facing=west,delay=4]")
			g.set(1, 0, 0, "redstone_wire")
			g.set(2, 0, 0, "repeater[facing=west,delay=2]")
			g.set(3, 0, 0, "redstone_lamp")
			g.set(4, 0, 0, "piston[facing=east]")
			g.set(5, 0, 0, "stone")
		}, rsSteps},
		{"rs_comparator", func(g *gen) {
			g.set(-1, 0, 0, "redstone_block")
			g.set(0, 0, 0, "comparator[facing=west,mode=subtract]")
			g.set(0, 0, 1, "redstone_wire")
			g.set(1, 0, 1, "redstone_torch")
			g.set(1, 0, 0, "redstone_wire")
			g.set(2, 0, 0, "redstone_lamp")
		}, rsSteps},
		{"rs_observer", func(g *gen) {
			g.set(0, 0, 0, "observer[facing=east]")
			g.set(-1, 0, 0, "redstone_lamp")
			g.set(1, 0, 0, "stone")
			g.set(1, 0, 0, "dirt")
		}, rsSteps},
	}
}

var rsSteps = []int{1, 2, 3, 4, 5, 6, 8, 10, 12, 15, 20, 30, 40}

// fuzzScenario は、ランダムな地形と水源・溶岩源を置く。同じ seed なら同じ配置。
func fuzzScenario(seed int64) scenario {
	return scenario{name: fmt.Sprintf("fuzz_%d", seed), steps: []int{5, 30, 100, 300, 800}, build: func(g *gen) {
		r := rand.New(rand.NewSource(seed))
		g.rng = r
		palette := []string{"stone", "stone", "stone", "stone", "dirt", "glass", "oak_slab[type=bottom]", "oak_slab[type=top]",
			"oak_stairs[facing=north,half=bottom]", "oak_stairs[facing=south,half=top]", "oak_stairs[facing=east,half=bottom]",
			"oak_fence", "iron_bars", "oak_trapdoor[open=false,half=top]", "oak_trapdoor[open=true,facing=east]",
			"white_carpet", "torch", "snow[layers=2]", "cobblestone_wall", "oak_fence_gate[facing=east]", "short_grass", "sea_pickle",
			"ladder[facing=east]", "oak_sign[rotation=4]", "rail"}
		w := 7 + r.Intn(5)
		h := 4 + r.Intn(4)
		fillP := 0.25 + r.Float64()*0.2
		for y := 0; y < h; y++ {
			for z := -w; z <= w; z++ {
				for x := -w; x <= w; x++ {
					if r.Float64() < fillP*(1.2-float64(y)/float64(h)) {
						g.set(x, y, z, palette[r.Intn(len(palette))])
					}
				}
			}
		}
		// 床に穴
		for i := 0; i < 4+r.Intn(6); i++ {
			g.set(r.Intn(2*w+1)-w, -1, r.Intn(2*w+1)-w, "air")
		}
		for i := 0; i < 1+r.Intn(3); i++ {
			blk := "water"
			if r.Intn(4) == 0 {
				blk = "lava"
			}
			g.set(r.Intn(2*w+1)-w, r.Intn(h+1), r.Intn(2*w+1)-w, blk)
		}
	}}
}

func isWait(c string) (int, bool) {
	if strings.HasPrefix(c, "#wait ") {
		var n int
		fmt.Sscanf(c, "#wait %d", &n)
		return n, true
	}
	return 0, false
}
