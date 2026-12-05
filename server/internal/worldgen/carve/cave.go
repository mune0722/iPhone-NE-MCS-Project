package carve

import (
	"encoding/json"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// cave は CaveWorldCarver。
type cave struct {
	probability float32
	y           hprov
	count       iprov
	thickness   fprov
	weird       bool
	roomVR      fprov
	hrm, vrm    fprov
	startVR     fprov
	floor       fprov
}

func loadCave(raw json.RawMessage) *cave {
	var o struct {
		Probability float32          `json:"probability"`
		Y           json.RawMessage  `json:"y"`
		Count       json.RawMessage  `json:"count"`
		Thickness   json.RawMessage  `json:"thickness"`
		Weird       bool             `json:"weird_thickness_bias"`
		RoomVR      json.RawMessage  `json:"room_vertical_radius_multiplier"`
		HRM         json.RawMessage  `json:"horizontal_radius_multiplier"`
		VRM         json.RawMessage  `json:"vertical_radius_multiplier"`
		StartVR     *json.RawMessage `json:"start_vertical_radius_multiplier"`
		Floor       json.RawMessage  `json:"floor_level"`
	}
	if err := json.Unmarshal(raw, &o); err != nil {
		panic(err)
	}
	c := &cave{
		probability: o.Probability, y: parseHeight(o.Y), count: parseInt(o.Count),
		thickness: parseFloat(o.Thickness), weird: o.Weird, roomVR: parseFloat(o.RoomVR),
		hrm: parseFloat(o.HRM), vrm: parseFloat(o.VRM), floor: parseFloat(o.Floor),
		startVR: fconst(1.0),
	}
	if o.StartVR != nil {
		c.startVR = parseFloat(*o.StartVR)
	}
	return c
}

func (c *cave) isStartChunk(r *rng.Legacy) bool { return r.NextFloat() <= c.probability }

// caveSkip は CaveWorldCarver.shouldSkip(dx, dy, dz, floorLevel)。
type caveSkip struct{ floor float64 }

func (s caveSkip) shouldSkip(dx, dy, dz float64, _ int32) bool {
	if dy <= s.floor {
		return true
	}
	return float64(float64(dx*dx)+float64(dy*dy))+float64(dz*dz) >= 1.0
}

func (c *cave) carve(r *rng.Legacy, target, src chunkPos, m *Mask) {
	n := c.count.sample(r)
	for k := int32(0); k < n; k++ {
		x := float64(src.blockX(r.NextIntN(16)))
		y := float64(c.y.sample(r))
		z := float64(src.blockZ(r.NextIntN(16)))
		hrm := float64(c.hrm.sample(r))
		vrm := float64(c.vrm.sample(r))
		svr := float64(c.startVR.sample(r))
		floor := float64(c.floor.sample(r))
		sk := caveSkip{floor}
		tunnels := int32(1)
		if r.NextIntN(4) == 0 {
			roomVR := float64(c.roomVR.sample(r))
			yScale := 1.0 + float32(r.NextFloat()*6.0)
			c.createRoom(target, x, y, z, yScale, roomVR, m, sk)
			tunnels += r.NextIntN(4)
		}
		for j := int32(0); j < tunnels; j++ {
			yaw := float32(r.NextFloat() * twoPiF)
			pitch := float32(r.NextFloat()-0.5) / 4.0
			thickness := c.getThickness(r)
			length := tunnelLen - r.NextIntN(tunnelLen/4)
			c.createTunnel(target, r.NextLong(), x, y, z, hrm, vrm, thickness, yaw, pitch, 0, int32(length), svr, m, sk)
		}
	}
}

func (c *cave) getThickness(r *rng.Legacy) float32 {
	f := c.thickness.sample(r)
	if c.weird && r.NextIntN(10) == 0 {
		a := r.NextFloat()
		b := r.NextFloat()
		f = float32(f * float32(float32(float32(a*b)*3.0)+1.0))
	}
	return f
}

func (c *cave) createRoom(t chunkPos, x, y, z float64, yScale float32, roomVR float64, m *Mask, sk skipper) {
	d := 1.5 + float64(float32(mthSin(halfPiD)*yScale))
	e := d * roomVR
	carveEllipsoid(t, x+1.0, y, z, d, e, m, sk)
}

func (c *cave) createTunnel(t chunkPos, seed int64, x, y, z, hrm, vrm float64, thickness, yaw, pitch float32,
	startStep, steps int32, yScale float64, m *Mask, sk skipper) {
	r := rng.NewLegacy(seed)
	split := r.NextIntN(steps/2) + steps/4
	steep := r.NextIntN(6) == 0
	var yawAccel, pitchAccel float32
	for step := startStep; step < steps; step++ {
		sinv := mthSin(float64(float32(float32(piF*float32(step)) / float32(steps))))
		hr := 1.5 + float64(float32(sinv*thickness))
		vr := hr * yScale
		cp := mthCos(float64(pitch))
		x += float64(float32(mthCos(float64(yaw)) * cp))
		y += float64(mthSin(float64(pitch)))
		z += float64(float32(mthSin(float64(yaw)) * cp))
		if steep {
			pitch = float32(pitch * 0.92)
		} else {
			pitch = float32(pitch * 0.7)
		}
		pitch = pitch + float32(pitchAccel*0.1)
		yaw = yaw + float32(yawAccel*0.1)
		pitchAccel = float32(pitchAccel * 0.9)
		yawAccel = float32(yawAccel * 0.75)
		a, b, cc := r.NextFloat(), r.NextFloat(), r.NextFloat()
		pitchAccel = pitchAccel + float32(float32(float32(a-b)*cc)*2.0)
		a, b, cc = r.NextFloat(), r.NextFloat(), r.NextFloat()
		yawAccel = yawAccel + float32(float32(float32(a-b)*cc)*4.0)
		if step == split && thickness > 1.0 {
			s1 := r.NextLong()
			f1 := float32(r.NextFloat()*0.5) + 0.5
			c.createTunnel(t, s1, x, y, z, hrm, vrm, f1, yaw-halfPiF, pitch/3.0, step, steps, 1.0, m, sk)
			s2 := r.NextLong()
			f2 := float32(r.NextFloat()*0.5) + 0.5
			c.createTunnel(t, s2, x, y, z, hrm, vrm, f2, yaw+halfPiF, pitch/3.0, step, steps, 1.0, m, sk)
			return
		}
		if r.NextIntN(4) == 0 {
			continue
		}
		if !canReach(t, x, z, step, steps, thickness) {
			return
		}
		carveEllipsoid(t, x, y, z, float64(hr*hrm), float64(vr*vrm), m, sk)
	}
}
