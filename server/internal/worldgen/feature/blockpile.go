package feature

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"

func init() {
	featureTypes["block_pile"] = func(m map[string]any) Feature { return blockPile{parseStateProvider(m["state_provider"])} }
}

// blockPile は BlockPileFeature(干し草・かぼちゃなどの小さな山)。
type blockPile struct{ provider stateProvider }

func (b blockPile) Place(reg *Region, r Random, origin Pos) bool {
	if origin.Y < MinY+5 {
		return false
	}
	xr := 2 + r.NextIntN(2)
	zr := 2 + r.NextIntN(2)
	for z := origin.Z - zr; z <= origin.Z+zr; z++ {
		for y := origin.Y; y <= origin.Y+1; y++ {
			for x := origin.X - xr; x <= origin.X+xr; x++ {
				dx, dz := origin.X-x, origin.Z-z
				lim := float32(r.NextFloat()*10.0) - float32(r.NextFloat()*6.0)
				if float32(dx*dx+dz*dz) <= lim {
					b.tryPlace(reg, r, Pos{x, y, z})
				} else if float64(r.NextFloat()) < 0.031 {
					b.tryPlace(reg, r, Pos{x, y, z})
				}
			}
		}
	}
	return true
}

func (b blockPile) mayPlaceOn(reg *Region, p Pos, r Random) bool {
	below := reg.State(p.X, p.Y-1, p.Z)
	if blockstate.States[below].Block == "minecraft:dirt_path" {
		return r.NextBoolean()
	}
	return blockstate.States[below].Sturdy[dirUp] == '1'
}

func (b blockPile) tryPlace(reg *Region, r Random, p Pos) {
	if blockstate.States[reg.State(p.X, p.Y, p.Z)].Air && b.mayPlaceOn(reg, p, r) {
		s, _ := b.provider.state(reg, r, p)
		reg.SetBlock(p.X, p.Y, p.Z, s)
	}
}
