package feature

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"

func init() { featureTypes["blue_ice"] = func(map[string]any) Feature { return blueIce{} } }

// blueIce は BlueIceFeature(氷山の下の青い氷)。
type blueIce struct{}

func (blueIce) Place(reg *Region, r Random, pos Pos) bool {
	if pos.Y > SeaLevel-1 {
		return false
	}
	name := func(p Pos) string { return blockstate.States[reg.State(p.X, p.Y, p.Z)].Block }
	if name(pos) != "minecraft:water" && name(pos.Below(1)) != "minecraft:water" {
		return false
	}
	found := false
	for _, d := range [...]int{dirUp, dirNorth, dirSouth, dirWest, dirEast} {
		if name(pos.Rel(d)) == "minecraft:packed_ice" {
			found = true
			break
		}
	}
	if !found {
		return false
	}
	ice, _ := blockstate.ID("minecraft:blue_ice", nil)
	reg.SetBlock(pos.X, pos.Y, pos.Z, uint16(ice))
	for i := 0; i < 200; i++ {
		y := r.NextIntN(5) - r.NextIntN(6)
		k := int32(3)
		if y < 2 {
			k += y / 2
		}
		if k < 1 {
			continue
		}
		dx := r.NextIntN(k) - r.NextIntN(k)
		dz := r.NextIntN(k) - r.NextIntN(k)
		p := pos.Add(dx, y, dz)
		s := &blockstate.States[reg.State(p.X, p.Y, p.Z)]
		switch {
		case s.Air, s.Block == "minecraft:water", s.Block == "minecraft:packed_ice", s.Block == "minecraft:ice":
		default:
			continue
		}
		for d := 0; d < 6; d++ {
			if name(p.Rel(d)) == "minecraft:blue_ice" {
				reg.SetBlock(p.X, p.Y, p.Z, uint16(ice))
				break
			}
		}
	}
	return true
}
