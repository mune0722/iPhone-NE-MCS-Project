package feature

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"

func init() {
	featureTypes["lake"] = parseLake
}

// lake は LakeFeature(溶岩・水の池)。
type lake struct {
	fluid, barrier         stateProvider
	canPlace               BlockPredicate
	canReplaceAir, canBarr BlockPredicate
}

func parseLake(m map[string]any) Feature {
	return &lake{parseStateProvider(m["fluid"]), parseStateProvider(m["barrier"]), ParseBlockPredicate(m["can_place_feature"]),
		ParseBlockPredicate(m["can_replace_with_air_or_fluid"]), ParseBlockPredicate(m["can_replace_with_barrier"])}
}

func (l *lake) Place(reg *Region, r Random, origin Pos) bool {
	if origin.Y <= MinY+4 {
		return false
	}
	pos := origin.Add(-8, -4, -8)
	var grid [2048]bool
	at := func(x, z, y int) int { return (x*16+z)*8 + y }
	n := r.NextIntN(4) + 4
	for i := int32(0); i < n; i++ {
		a := float64(r.NextDouble()*6.0) + 3.0
		b := float64(r.NextDouble()*4.0) + 2.0
		c := float64(r.NextDouble()*6.0) + 3.0
		xp := float64(r.NextDouble()*(16.0-a-2.0)) + 1.0 + a/2.0
		yp := float64(r.NextDouble()*(8.0-b-4.0)) + 2.0 + b/2.0
		zp := float64(r.NextDouble()*(16.0-c-2.0)) + 1.0 + c/2.0
		for x := 1; x < 15; x++ {
			for z := 1; z < 15; z++ {
				for y := 1; y < 7; y++ {
					dx := (float64(x) - xp) / (a / 2.0)
					dy := (float64(y) - yp) / (b / 2.0)
					dz := (float64(z) - zp) / (c / 2.0)
					d := float64(dx*dx) + float64(dy*dy)
					d = d + float64(dz*dz)
					if d < 1.0 {
						grid[at(x, z, y)] = true
					}
				}
			}
		}
	}
	fluid, _ := l.fluid.state(reg, r, origin)
	edge := func(x, z, y int) bool {
		if grid[at(x, z, y)] {
			return false
		}
		return (x < 15 && grid[at(x+1, z, y)]) || (x > 0 && grid[at(x-1, z, y)]) ||
			(z < 15 && grid[at(x, z+1, y)]) || (z > 0 && grid[at(x, z-1, y)]) ||
			(y < 7 && grid[at(x, z, y+1)]) || (y > 0 && grid[at(x, z, y-1)])
	}
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 0; y < 8; y++ {
				if !edge(x, z, y) {
					continue
				}
				p := pos.Add(int32(x), int32(y), int32(z))
				s := reg.State(p.X, p.Y, p.Z)
				st := &blockstate.States[s]
				if y >= 4 && st.Liquid {
					return false
				}
				if y < 4 && !st.Solid && s != fluid {
					return false
				}
				if !l.canPlace.Test(reg, p) {
					return false
				}
			}
		}
	}
	ca, _ := blockstate.ID("minecraft:cave_air", nil) // LakeFeature.AIR = CAVE_AIR
	air := uint16(ca)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 0; y < 8; y++ {
				if !grid[at(x, z, y)] {
					continue
				}
				p := pos.Add(int32(x), int32(y), int32(z))
				if !l.canReplaceAir.Test(reg, p) {
					continue
				}
				if y >= 4 {
					reg.SetBlock(p.X, p.Y, p.Z, air)
				} else {
					reg.SetBlock(p.X, p.Y, p.Z, fluid)
				}
			}
		}
	}
	barrier, _ := l.barrier.state(reg, r, origin)
	if !blockstate.States[barrier].Air {
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				for y := 0; y < 8; y++ {
					if !edge(x, z, y) {
						continue
					}
					if y >= 4 && r.NextIntN(2) == 0 {
						continue
					}
					p := pos.Add(int32(x), int32(y), int32(z))
					s := reg.State(p.X, p.Y, p.Z)
					if blockstate.States[s].Solid && l.canBarr.Test(reg, p) {
						reg.SetBlock(p.X, p.Y, p.Z, barrier)
					}
				}
			}
		}
	}
	if blockstate.States[fluid].Fluid != nil && blockstate.States[fluid].Block == "minecraft:water" {
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				p := pos.Add(int32(x), 4, int32(z))
				cl := climateOf(reg.Biome(p.X, p.Y, p.Z))
				if shouldFreeze(reg, cl, p) && l.canReplaceAir.Test(reg, p) {
					ice, _ := blockstate.ID("minecraft:ice", nil)
					reg.SetBlock(p.X, p.Y, p.Z, uint16(ice))
				}
			}
		}
	}
	return true
}
