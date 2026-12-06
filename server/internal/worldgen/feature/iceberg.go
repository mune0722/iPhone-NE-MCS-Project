package feature

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

func init() {
	featureTypes["iceberg"] = func(m map[string]any) Feature { return &iceberg{ParseState(m["state"])} }
}

// iceberg は IcebergFeature(氷山)。
type iceberg struct{ state uint16 }

func f32(x float32) float32 { return x }

func ceilF32(f float32) int32 { return int32(math.Ceil(float64(f))) }

func sq(x int32) float32 { return float32(float64(x) * float64(x)) }

func (ib *iceberg) is(reg *Region, p Pos, name string) bool {
	return blockstate.States[reg.State(p.X, p.Y, p.Z)].Block == name
}

func isIcebergState(s uint16) bool {
	b := blockstate.States[s].Block
	return b == "minecraft:packed_ice" || b == "minecraft:snow_block" || b == "minecraft:blue_ice"
}

func mustID(name string) uint16 {
	id, ok := blockstate.ID(name, nil)
	if !ok {
		panic("feature: 未知のブロック " + name)
	}
	return uint16(id)
}

func (ib *iceberg) Place(reg *Region, r Random, origin Pos) bool {
	origin = Pos{origin.X, SeaLevel, origin.Z}
	snowOnTop := r.NextDouble() > 0.7
	angle := float64(r.NextDouble()*2.0) * math.Pi
	a := 11 - r.NextIntN(5)
	shape := 3 + r.NextIntN(3)
	ellipse := r.NextDouble() > 0.7
	var height int32
	if ellipse {
		height = r.NextIntN(6) + 6
	} else {
		height = r.NextIntN(15) + 3
	}
	if !ellipse && r.NextDouble() > 0.9 {
		height += r.NextIntN(19) + 7
	}
	depth := min(height+r.NextIntN(11), 18)
	c := min(height+r.NextIntN(7)-r.NextIntN(5), 11)
	big := int32(11)
	if ellipse {
		big = a
	}
	for x := -big; x < big; x++ {
		for z := -big; z < big; z++ {
			for y := int32(0); y < height; y++ {
				var rad int32
				if ellipse {
					rad = radiusEllipse(y, height, c)
				} else {
					rad = radiusRound(r, y, height, c)
				}
				if !ellipse && x >= rad {
					continue
				}
				ib.block(reg, r, origin, height, x, y, z, rad, big, ellipse, shape, angle, snowOnTop)
			}
		}
	}
	ib.smooth(reg, origin, c, height, ellipse, a)
	for x := -big; x < big; x++ {
		for z := -big; z < big; z++ {
			for y := int32(-1); y > -depth; y-- {
				var rad int32
				if ellipse {
					rad = ceilF32(float32(float32(big) * float32(1.0-float32(float32(float64(y)*float64(y))/float32(float32(depth)*8.0)))))
				} else {
					rad = big
				}
				steep := radiusSteep(r, -y, depth, c)
				if x >= steep {
					continue
				}
				ib.block(reg, r, origin, depth, x, y, z, steep, rad, ellipse, shape, angle, snowOnTop)
			}
		}
	}
	var cut bool
	if ellipse {
		cut = r.NextDouble() > 0.1
	} else {
		cut = r.NextDouble() > 0.7
	}
	if cut {
		ib.cutOut(r, reg, c, height, origin, ellipse, a, angle, shape)
	}
	return true
}

func (ib *iceberg) cutOut(r Random, reg *Region, a3, a4 int32, origin Pos, ellipse bool, a7 int32, angle float64, a10 int32) {
	xs, zs := int32(1), int32(1)
	if r.NextBoolean() {
		xs = -1
	}
	if r.NextBoolean() {
		zs = -1
	}
	v13 := r.NextIntN(max(a3/2-2, 1))
	if r.NextBoolean() {
		v13 = a3/2 + 1 - r.NextIntN(max(a3-a3/2-1, 1))
	}
	v14 := r.NextIntN(max(a3/2-2, 1))
	if r.NextBoolean() {
		v14 = a3/2 + 1 - r.NextIntN(max(a3-a3/2-1, 1))
	}
	if ellipse {
		v13 = r.NextIntN(max(a7-5, 1))
		v14 = v13
	}
	shapePos := Pos{xs * v13, 0, zs * v14}
	var ang float64
	if ellipse {
		ang = angle + math.Pi/2
	} else {
		ang = float64(r.NextDouble()*2.0) * math.Pi
	}
	for y := int32(0); y < a4-3; y++ {
		rad := radiusRound(r, y, a4, a3)
		ib.carve(rad, y, origin, reg, false, ang, shapePos, a7, a10)
	}
	for y := int32(-1); y > -a4+r.NextIntN(5); y-- {
		rad := radiusSteep(r, -y, a4, a3)
		ib.carve(rad, y, origin, reg, true, ang, shapePos, a7, a10)
	}
}

func (ib *iceberg) carve(a1, y int32, origin Pos, reg *Region, water bool, angle float64, shapePos Pos, a9, a10 int32) {
	v11 := a1 + 1 + a9/3
	v12 := min(a1-3, 3) + a10/2 - 1
	for x := -v11; x < v11; x++ {
		for z := -v11; z < v11; z++ {
			d := signedDistEllipse(x, z, shapePos, v11, v12, angle)
			if d >= 0 {
				continue
			}
			p := origin.Add(x, y, z)
			s := reg.State(p.X, p.Y, p.Z)
			if isIcebergState(s) || blockstate.States[s].Block == "minecraft:snow_block" {
				if water {
					reg.SetBlock(p.X, p.Y, p.Z, mustID("minecraft:water"))
				} else {
					reg.SetBlock(p.X, p.Y, p.Z, airID)
					up := p.Above(1)
					if ib.is(reg, up, "minecraft:snow") {
						reg.SetBlock(up.X, up.Y, up.Z, airID)
					}
				}
			}
		}
	}
}

func (ib *iceberg) block(reg *Region, r Random, origin Pos, height, x, y, z, rad, a int32, ellipse bool, shape int32, angle float64, snow bool) {
	var d float64
	if ellipse {
		d = signedDistEllipse(x, z, Pos{}, a, ellipseC(y, height, shape), angle)
	} else {
		d = signedDistCircle(x, z, rad, r)
	}
	if d >= 0 {
		return
	}
	p := origin.Add(x, y, z)
	var thr float64
	if ellipse {
		thr = -0.5
	} else {
		thr = float64(-6 - r.NextIntN(3))
	}
	if d > thr && r.NextDouble() > 0.9 {
		return
	}
	ib.setBlock(reg, r, p, height-y, height, ellipse, snow)
}

func (ib *iceberg) setBlock(reg *Region, r Random, p Pos, a4, a5 int32, ellipse, snow bool) {
	s := reg.State(p.X, p.Y, p.Z)
	st := &blockstate.States[s]
	if !(st.Air || st.Block == "minecraft:snow_block" || st.Block == "minecraft:ice" || st.Block == "minecraft:water") {
		return
	}
	ok := !ellipse || r.NextDouble() > 0.05
	v11 := int32(2)
	if ellipse {
		v11 = 3
	}
	if snow && st.Block != "minecraft:water" && float64(a4) <= float64(r.NextIntN(max(1, a5/v11)))+float64(a5)*0.6 && ok {
		reg.SetBlock(p.X, p.Y, p.Z, mustID("minecraft:snow_block"))
	} else {
		reg.SetBlock(p.X, p.Y, p.Z, ib.state)
	}
}

func ellipseC(y, height, c int32) int32 {
	v := c
	if y > 0 && height-y <= 3 {
		v = c - (4 - (height - y))
	}
	return v
}

func signedDistCircle(x, z, rad int32, r Random) float64 {
	cl := r.NextFloat()
	if cl < 0.2 {
		cl = 0.2
	} else if cl > 0.8 {
		cl = 0.8
	}
	v := float32(float32(10.0*cl) / float32(rad))
	return float64(v) + float64(x)*float64(x) + float64(z)*float64(z) - float64(rad)*float64(rad)
}

func signedDistEllipse(x, z int32, p Pos, a, b int32, angle float64) float64 {
	cs, sn := rng.StrictCos(angle), rng.StrictSin(angle)
	dx, dz := float64(x-p.X), float64(z-p.Z)
	u := (float64(dx*cs) - float64(dz*sn)) / float64(a)
	v := (float64(dx*sn) + float64(dz*cs)) / float64(b)
	return float64(u*u) + float64(v*v) - 1.0
}

func radiusRound(r Random, y, height, c int32) int32 {
	v5 := float32(3.5 - r.NextFloat())
	v6 := float32(float32(1.0-float32(sq(y)/float32(float32(height)*v5))) * float32(c))
	if height > 15+r.NextIntN(5) {
		v7 := y
		if y < 3+r.NextIntN(6) {
			v7 = y / 2
		}
		v6 = float32(float32(1.0-float32(float32(v7)/float32(float32(float32(height)*v5)*0.4))) * float32(c))
	}
	return ceilF32(v6 / 2.0)
}

func radiusEllipse(y, height, c int32) int32 {
	v := float32(float32(1.0-float32(sq(y)/float32(float32(height)*1.0))) * float32(c))
	return ceilF32(v / 2.0)
}

func radiusSteep(r Random, y, height, c int32) int32 {
	v5 := float32(1.0 + float32(r.NextFloat()/2.0))
	v6 := float32(float32(1.0-float32(float32(y)/float32(float32(height)*v5))) * float32(c))
	return ceilF32(v6 / 2.0)
}

func (ib *iceberg) smooth(reg *Region, origin Pos, a3, a4 int32, ellipse bool, a6 int32) {
	rad := a3 / 2
	if ellipse {
		rad = a6
	}
	for x := -rad; x <= rad; x++ {
		for z := -rad; z <= rad; z++ {
			for y := int32(0); y <= a4; y++ {
				p := origin.Add(x, y, z)
				s := reg.State(p.X, p.Y, p.Z)
				if !(isIcebergState(s) || blockstate.States[s].Block == "minecraft:snow") {
					continue
				}
				below := reg.State(p.X, p.Y-1, p.Z)
				if blockstate.States[below].Air {
					reg.SetBlock(p.X, p.Y, p.Z, airID)
					reg.SetBlock(p.X, p.Y+1, p.Z, airID)
				} else if isIcebergState(s) {
					n := 0
					for _, d := range [...]int{dirWest, dirEast, dirNorth, dirSouth} {
						q := p.Rel(d)
						if !isIcebergState(reg.State(q.X, q.Y, q.Z)) {
							n++
						}
					}
					if n >= 3 {
						reg.SetBlock(p.X, p.Y, p.Z, airID)
					}
				}
			}
		}
	}
}
