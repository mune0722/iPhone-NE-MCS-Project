package carve

import (
	"encoding/json"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// canyon は CanyonWorldCarver。
type canyon struct {
	probability float32
	y           hprov
	vertRot     fprov
	// Shape
	distanceFactor, thickness, hrFactor, yScale fprov
	widthSmoothness                             int32
	vrDefault, vrCenter                         float32
}

func loadCanyon(raw json.RawMessage) *canyon {
	var o struct {
		Probability float32         `json:"probability"`
		Y           json.RawMessage `json:"y"`
		VertRot     json.RawMessage `json:"vertical_rotation"`
		Shape       struct {
			DistanceFactor json.RawMessage `json:"distance_factor"`
			Thickness      json.RawMessage `json:"thickness"`
			Smoothness     int32           `json:"width_smoothness"`
			HRFactor       json.RawMessage `json:"horizontal_radius_factor"`
			VRDefault      float32         `json:"vertical_radius_default_factor"`
			VRCenter       float32         `json:"vertical_radius_center_factor"`
			YScale         json.RawMessage `json:"y_scale"`
		} `json:"shape"`
	}
	if err := json.Unmarshal(raw, &o); err != nil {
		panic(err)
	}
	return &canyon{
		probability: o.Probability, y: parseHeight(o.Y), vertRot: parseFloat(o.VertRot),
		distanceFactor: parseFloat(o.Shape.DistanceFactor), thickness: parseFloat(o.Shape.Thickness),
		hrFactor: parseFloat(o.Shape.HRFactor), yScale: parseFloat(o.Shape.YScale),
		widthSmoothness: o.Shape.Smoothness, vrDefault: o.Shape.VRDefault, vrCenter: o.Shape.VRCenter,
	}
}

func (c *canyon) isStartChunk(r *rng.Legacy) bool { return r.NextFloat() <= c.probability }

// canyonSkip は CanyonWorldCarver.shouldSkip(幅の係数つき)。
type canyonSkip struct{ factors []float32 }

func (s canyonSkip) shouldSkip(dx, dy, dz float64, y int32) bool {
	i := y - MinGenY
	v := float64(float64(float64(dx*dx)+float64(dz*dz))*float64(s.factors[i-1])) + float64(float64(dy*dy)/6.0)
	return v >= 1.0
}

func (c *canyon) carve(r *rng.Legacy, target, src chunkPos, m *Mask) {
	x := float64(src.blockX(r.NextIntN(16)))
	yInt := c.y.sample(r)
	z := float64(src.blockZ(r.NextIntN(16)))
	yaw := float32(r.NextFloat() * twoPiF)
	pitch := c.vertRot.sample(r)
	yScale := float64(c.yScale.sample(r))
	thickness := c.thickness.sample(r)
	steps := d2i(float64(float32(float32(tunnelLen) * c.distanceFactor.sample(r))))
	c.doCarve(target, r.NextLong(), x, float64(yInt), z, thickness, yaw, pitch, 0, steps, yScale, m)
}

func (c *canyon) initWidthFactors(r *rng.Legacy) []float32 {
	f := make([]float32, GenDepth)
	v := float32(1.0)
	for i := range f {
		if i == 0 || r.NextIntN(c.widthSmoothness) == 0 {
			a := r.NextFloat()
			b := r.NextFloat()
			v = 1.0 + float32(a*b)
		}
		f[i] = float32(v * v)
	}
	return f
}

func (c *canyon) updateVerticalRadius(r *rng.Legacy, vr float64, steps, step float32) float64 {
	f := 1.0 - float32(absf(0.5-float32(step/steps))*2.0)
	g := c.vrDefault + float32(c.vrCenter*f)
	rb := float32(r.NextFloat()*float32(float32(1.0)-float32(0.75))) + float32(0.75)
	return float64(float64(g)*vr) * float64(rb)
}

func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	if v == 0 {
		return 0
	}
	return v
}

func (c *canyon) doCarve(t chunkPos, seed int64, x, y, z float64, thickness, yaw, pitch float32,
	startStep, steps int32, yScale float64, m *Mask) {
	r := rng.NewLegacy(seed)
	sk := canyonSkip{c.initWidthFactors(r)}
	var yawAccel, pitchAccel float32
	for step := startStep; step < steps; step++ {
		sinv := mthSin(float64(float32(float32(float32(step)*piF) / float32(steps))))
		hr := 1.5 + float64(float32(sinv*thickness))
		vr := hr * yScale
		hr = hr * float64(c.hrFactor.sample(r))
		vr = c.updateVerticalRadius(r, vr, float32(steps), float32(step))
		cp := mthCos(float64(pitch))
		sp := mthSin(float64(pitch))
		x += float64(float32(mthCos(float64(yaw)) * cp))
		y += float64(sp)
		z += float64(float32(mthSin(float64(yaw)) * cp))
		pitch = float32(pitch * 0.7)
		pitch = pitch + float32(pitchAccel*0.05)
		yaw = yaw + float32(yawAccel*0.05)
		pitchAccel = float32(pitchAccel * 0.8)
		yawAccel = float32(yawAccel * 0.5)
		a, b, cc := r.NextFloat(), r.NextFloat(), r.NextFloat()
		pitchAccel = pitchAccel + float32(float32(float32(a-b)*cc)*2.0)
		a, b, cc = r.NextFloat(), r.NextFloat(), r.NextFloat()
		yawAccel = yawAccel + float32(float32(float32(a-b)*cc)*4.0)
		if r.NextIntN(4) == 0 {
			continue
		}
		if !canReach(t, x, z, step, steps, thickness) {
			return
		}
		carveEllipsoid(t, x, y, z, hr, vr, m, sk)
	}
}
