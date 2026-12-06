package feature

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"

func init() { featureTypes["vines"] = func(map[string]any) Feature { return vinesFeature{} } }

// vinesFeature は VinesFeature(空気の位置の、つる(vine)を付けられる最初の面にだけ置く)。
type vinesFeature struct{}

func (vinesFeature) Place(reg *Region, r Random, pos Pos) bool {
	if !blockstate.States[reg.State(pos.X, pos.Y, pos.Z)].Air {
		return false
	}
	// Direction.values() の順(下は飛ばす)
	for _, d := range [...]int{dirUp, dirNorth, dirSouth, dirWest, dirEast} {
		if !vineAcceptable(reg, pos.Rel(d), d) {
			continue
		}
		face := "up"
		if d != dirUp {
			face = vineFace[d]
		}
		id, _ := blockstate.ID("minecraft:vine", map[string]string{face: "true"})
		reg.SetBlock(pos.X, pos.Y, pos.Z, uint16(id))
		return true
	}
	return false
}
