package feature

import "math"

func init() {
	featureTypes["scattered_ore"] = func(m map[string]any) Feature { return &scatteredOre{*parseOre(m).(*oreFeature)} }
}

// scatteredOre は ScatteredOreFeature(古代の残骸など。起点の周りに 1 つずつばらまく)。
type scatteredOre struct{ oreFeature }

func (s *scatteredOre) axis(r Random, spread int32) int32 {
	a := r.NextFloat()
	b := r.NextFloat()
	v := float32(float32(a-b) * float32(spread))
	return int32(math.Floor(float64(v) + 0.5))
}

func (s *scatteredOre) Place(reg *Region, r Random, origin Pos) bool {
	n := r.NextIntN(s.size + 1)
	for i := int32(0); i < n; i++ {
		spread := i
		if spread > 7 {
			spread = 7
		}
		dx := s.axis(r, spread)
		dy := s.axis(r, spread)
		dz := s.axis(r, spread)
		p := origin.Add(dx, dy, dz)
		cur := reg.State(p.X, p.Y, p.Z)
		for k := range s.targets {
			t := &s.targets[k]
			if s.canPlaceOre(reg, cur, r, t, p) {
				reg.SetBlock(p.X, p.Y, p.Z, t.state)
				break
			}
		}
	}
	return true
}
