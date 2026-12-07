package server

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
)

// POI の種類ごとのブロック(PoiTypes の登録を javap で確認。home はベッドの頭側だけ)。
var poiOfBlock = func() map[string]string {
	m := map[string]string{
		"minecraft:blast_furnace": "minecraft:armorer", "minecraft:smoker": "minecraft:butcher",
		"minecraft:cartography_table": "minecraft:cartographer", "minecraft:brewing_stand": "minecraft:cleric",
		"minecraft:composter": "minecraft:farmer", "minecraft:barrel": "minecraft:fisherman",
		"minecraft:fletching_table": "minecraft:fletcher",
		"minecraft:cauldron":        "minecraft:leatherworker", "minecraft:lava_cauldron": "minecraft:leatherworker",
		"minecraft:water_cauldron": "minecraft:leatherworker", "minecraft:powder_snow_cauldron": "minecraft:leatherworker",
		"minecraft:lectern": "minecraft:librarian", "minecraft:stonecutter": "minecraft:mason", "minecraft:loom": "minecraft:shepherd",
		"minecraft:smithing_table": "minecraft:toolsmith", "minecraft:grindstone": "minecraft:weaponsmith",
		"minecraft:bell": "minecraft:meeting", "minecraft:beehive": "minecraft:beehive", "minecraft:bee_nest": "minecraft:bee_nest",
		"minecraft:nether_portal": "minecraft:nether_portal", "minecraft:lodestone": "minecraft:lodestone",
		"minecraft:test_instance_block": "minecraft:test_instance",
	}
	for _, c := range []string{"white", "orange", "magenta", "light_blue", "yellow", "lime", "pink", "gray", "light_gray", "cyan", "purple", "blue", "brown", "green", "red", "black"} {
		m["minecraft:"+c+"_bed"] = "minecraft:home"
	}
	for _, w := range []string{"", "exposed_", "weathered_", "oxidized_", "waxed_", "waxed_exposed_", "waxed_weathered_", "waxed_oxidized_"} {
		m["minecraft:"+w+"lightning_rod"] = "minecraft:lightning_rod"
	}
	return m
}()

// poiType はその状態が POI ならその種類(PoiTypes.forState)。
func poiType(st *blockstate.State) string {
	t, ok := poiOfBlock[st.Block]
	if !ok {
		return ""
	}
	if t == "minecraft:home" && st.Props["part"] != "head" {
		return ""
	}
	return t
}

// LocatePoi は PoiManager.findClosestWithType(ANY)の代わり。読み込み済みのチャンクだけを調べる
// (バニラは保存済みの poi 領域も引く)。距離は半径の円(distSqr <= r²)で、最も近いものを選ぶ。
func (c cmdWorld) LocatePoi(match func(string) bool, px, py, pz, radius int) (int, int, int, string, bool) {
	bestD := math.Inf(1)
	var bx, by, bz int
	var bt string
	found := false
	r2 := float64(radius) * float64(radius)
	for cz := (pz - radius) >> 4; cz <= (pz+radius)>>4; cz++ {
		for cx := (px - radius) >> 4; cx <= (px+radius)>>4; cx++ {
			col := c.s.level.Peek(cx, cz)
			if col == nil {
				continue
			}
			for si, s := range col.Sections {
				if s == nil || s.NonAir == 0 {
					continue
				}
				for i, v := range s.States {
					if v == 0 {
						continue
					}
					st := &blockstate.States[v]
					t := poiType(st)
					if t == "" || !match(t) {
						continue
					}
					x, y, z := cx<<4+i&15, chunk.MinY+si<<4+i>>8, cz<<4+(i>>4)&15
					dx, dy, dz := float64(x-px), float64(y-py), float64(z-pz)
					d := dx*dx + dy*dy + dz*dz
					if d > r2 || d > bestD || d == bestD && y >= by {
						continue
					}
					bestD, bx, by, bz, bt, found = d, x, y, z, t, true
				}
			}
		}
	}
	return bx, by, bz, bt, found
}
