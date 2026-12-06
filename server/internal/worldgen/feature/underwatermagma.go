package feature

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"

func init() { featureTypes["underwater_magma"] = parseUnderwaterMagma }

type underwaterMagma struct {
	searchRange, radius int32
	prob                float32
}

func parseUnderwaterMagma(m map[string]any) Feature {
	return &underwaterMagma{int32(asFloat(m["floor_search_range"])), int32(asFloat(m["placement_radius_around_floor"])),
		float32(asFloat(m["placement_probability_per_valid_position"]))}
}

func isWaterState(s uint16) bool { return blockstate.States[s].Block == "minecraft:water" }

// visibleFromOutside は isVisibleFromOutside(その面の遮蔽形状が全面でない)。
func visibleFromOutside(reg *Region, p Pos, d int) bool {
	return blockstate.States[reg.State(p.X, p.Y, p.Z)].OccFaces[d] != 'F'
}

func (u *underwaterMagma) valid(reg *Region, p Pos) bool {
	s := reg.State(p.X, p.Y, p.Z)
	if isWaterState(s) || blockstate.States[s].Air {
		return false
	}
	if visibleFromOutside(reg, Pos{p.X, p.Y - 1, p.Z}, dirUp) {
		return false
	}
	for _, d := range horizontalDirs {
		if visibleFromOutside(reg, p.Rel(d), oppositeDir[d]) {
			return false
		}
	}
	return true
}

func (u *underwaterMagma) Place(reg *Region, r Random, pos Pos) bool {
	col, ok := scanColumn(reg, pos, u.searchRange, isWaterState, func(s uint16) bool { return !isWaterState(s) })
	if !ok || !col.floor.ok {
		return false
	}
	c := Pos{pos.X, col.floor.v, pos.Z}
	magma, _ := blockstate.ID("minecraft:magma_block", nil)
	n := 0
	// BlockPos.betweenClosedStream(box): x が最も速く、次に y、最後に z(遅延評価で 1 つずつ filter → filter → 設置)
	for z := c.Z - u.radius; z <= c.Z+u.radius; z++ {
		for y := c.Y - u.radius; y <= c.Y+u.radius; y++ {
			for x := c.X - u.radius; x <= c.X+u.radius; x++ {
				if !(r.NextFloat() < u.prob) {
					continue
				}
				p := Pos{x, y, z}
				if !u.valid(reg, p) {
					continue
				}
				reg.SetBlock(x, y, z, uint16(magma))
				n++
			}
		}
	}
	return n > 0
}
