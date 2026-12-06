package feature

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"

func init() {
	featureTypes["bamboo"] = parseBamboo
	featureTypes["block_blob"] = parseBlockBlob
}

// ---- bamboo ----

type bamboo struct{ prob float32 }

func parseBamboo(m map[string]any) Feature { return bamboo{float32(asFloat(m["probability"]))} }

func bambooState(leaves, stage string) uint16 {
	id, _ := blockstate.ID("minecraft:bamboo", map[string]string{"age": "1", "leaves": leaves, "stage": stage})
	return uint16(id)
}

func (b bamboo) Place(reg *Region, r Random, origin Pos) bool {
	trunk, finalLarge, topLarge, topSmall := bambooState("none", "0"), bambooState("large", "1"), bambooState("large", "0"), bambooState("small", "0")
	count := 0
	pos := origin
	empty := func(p Pos) bool { return blockstate.States[reg.State(p.X, p.Y, p.Z)].Air }
	if empty(pos) {
		below := reg.State(pos.X, pos.Y-1, pos.Z)
		if BlockTag("supports_bamboo")[below] {
			height := r.NextIntN(12) + 5
			if r.NextFloat() < b.prob {
				rad := r.NextIntN(4) + 1
				for x := origin.X - rad; x <= origin.X+rad; x++ {
					for z := origin.Z - rad; z <= origin.Z+rad; z++ {
						dx, dz := x-origin.X, z-origin.Z
						if dx*dx+dz*dz > rad*rad {
							continue
						}
						y := reg.Height(WorldSurface, x, z) - 1
						if BlockTag("beneath_bamboo_podzol_replaceable")[reg.State(x, y, z)] {
							pod, _ := blockstate.ID("minecraft:podzol", nil)
							reg.SetBlock(x, y, z, uint16(pod))
						}
					}
				}
			}
			for i := int32(0); i < height && empty(pos); i++ {
				reg.SetBlock(pos.X, pos.Y, pos.Z, trunk)
				pos = pos.Above(1)
			}
			if pos.Y-origin.Y >= 3 {
				reg.SetBlock(pos.X, pos.Y, pos.Z, finalLarge)
				pos = pos.Below(1)
				reg.SetBlock(pos.X, pos.Y, pos.Z, topLarge)
				pos = pos.Below(1)
				reg.SetBlock(pos.X, pos.Y, pos.Z, topSmall)
			}
			count++
		}
	}
	return count > 0
}

// ---- block_blob(森の岩) ----

type blockBlob struct {
	state      uint16
	canPlaceOn BlockPredicate
}

func parseBlockBlob(m map[string]any) Feature {
	return &blockBlob{uint16(ParseState(m["state"])), ParseBlockPredicate(m["can_place_on"])}
}

func (b *blockBlob) Place(reg *Region, r Random, pos Pos) bool {
	for pos.Y > MinY+3 {
		if b.canPlaceOn.Test(reg, pos.Below(1)) {
			break
		}
		pos = pos.Below(1)
	}
	if pos.Y <= MinY+3 {
		return false
	}
	for i := 0; i < 3; i++ {
		dx, dy, dz := r.NextIntN(2), r.NextIntN(2), r.NextIntN(2)
		// (float)(dx+dy+dz) * 0.333f + 0.5f(積和にならないよう、積を float32 に丸める)
		prod := float32(float32(dx+dy+dz) * 0.333)
		f := prod + 0.5
		lim := float64(float32(f * f))
		for z := pos.Z - dz; z <= pos.Z+dz; z++ {
			for y := pos.Y - dy; y <= pos.Y+dy; y++ {
				for x := pos.X - dx; x <= pos.X+dx; x++ {
					ex, ey, ez := float64(x-pos.X), float64(y-pos.Y), float64(z-pos.Z)
					if ex*ex+ey*ey+ez*ez <= lim {
						reg.SetBlock(x, y, z, b.state)
					}
				}
			}
		}
		a := r.NextIntN(2)
		b2 := r.NextIntN(2)
		c := r.NextIntN(2)
		pos = pos.Add(-1+a, -b2, -1+c)
	}
	return true
}
