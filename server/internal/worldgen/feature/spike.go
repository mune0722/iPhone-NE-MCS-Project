package feature

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

func init() { featureTypes["spike"] = parseSpike }

// spike は SpikeFeature(アイススパイク)。
type spike struct {
	state               uint16
	canPlaceOn, canRepl BlockPredicate
}

func parseSpike(m map[string]any) Feature {
	return &spike{ParseState(m["state"]), ParseBlockPredicate(m["can_place_on"]), ParseBlockPredicate(m["can_replace"])}
}

func (s *spike) put(reg *Region, p Pos) {
	reg.SetBlock(p.X, p.Y, p.Z, s.state)
}

func (s *spike) Place(reg *Region, r Random, pos Pos) bool {
	air := func(p Pos) bool { return blockstate.States[reg.State(p.X, p.Y, p.Z)].Air }
	for air(pos) && pos.Y > MinY+2 {
		pos = pos.Below(1)
	}
	if !s.canPlaceOn.Test(reg, pos) {
		return false
	}
	pos = pos.Above(r.NextIntN(4))
	height := r.NextIntN(4) + 7
	width := height/4 + r.NextIntN(2)
	if width > 1 && r.NextIntN(60) == 0 {
		pos = pos.Above(10 + r.NextIntN(30))
	}
	for yy := int32(0); yy < height; yy++ {
		scale := float32(float32(1.0-float32(yy)/float32(height)) * float32(width))
		rad := int32(math.Ceil(float64(scale)))
		for dx := -rad; dx <= rad; dx++ {
			xr := float32(abs32(dx)) - 0.25
			for dz := -rad; dz <= rad; dz++ {
				zr := float32(abs32(dz)) - 0.25
				if (dx != 0 || dz != 0) && float32(xr*xr)+float32(zr*zr) > float32(scale*scale) {
					continue
				}
				if (dx == -rad || dx == rad || dz == -rad || dz == rad) && r.NextFloat() > 0.75 {
					continue
				}
				p := pos.Add(dx, yy, dz)
				if air(p) || s.canRepl.Test(reg, p) {
					s.put(reg, p)
				}
				if yy != 0 && rad > 1 {
					q := pos.Add(dx, -yy, dz)
					if air(q) || s.canRepl.Test(reg, q) {
						s.put(reg, q)
					}
				}
			}
		}
	}
	br := width - 1
	if br < 0 {
		br = 0
	} else if br > 1 {
		br = 1
	}
	for dx := -br; dx <= br; dx++ {
		for dz := -br; dz <= br; dz++ {
			p := pos.Add(dx, -1, dz)
			k := int32(50)
			if abs32(dx) == 1 && abs32(dz) == 1 {
				k = r.NextIntN(5)
			}
			for p.Y > 50 {
				cur := reg.State(p.X, p.Y, p.Z)
				if !(blockstate.States[cur].Air || s.canRepl.Test(reg, p) || cur == s.state) {
					break
				}
				s.put(reg, p)
				p = p.Below(1)
				k--
				if k <= 0 {
					p = p.Below(r.NextIntN(5) + 1)
					k = r.NextIntN(5)
				}
			}
		}
	}
	return true
}
