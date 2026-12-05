package entity

import "math"

// Orb は経験値オーブ(ExperienceOrb)。大きさ 0.5×0.5、重力 0.03、空気抵抗 0.98。
type Orb struct {
	ID         int32
	UUID       [16]byte
	X, Y, Z    float64
	VX, VY, VZ float64
	OnGround   bool
	Value      int
	Count      int
	Age        int
	TickCount  int
	Removed    bool
	HasImpulse bool
}

const OrbSize = 0.5

func (o *Orb) Box() AABB {
	return AABB{o.X - OrbSize/2, o.Y, o.Z - OrbSize/2, o.X + OrbSize/2, o.Y + OrbSize, o.Z + OrbSize/2}
}

// ExperienceValue は ExperienceOrb.getExperienceValue(1 個のオーブに入れる量)。
func ExperienceValue(n int) int {
	for _, v := range []int{2477, 1237, 617, 307, 149, 73, 37, 17, 7, 3} {
		if n >= v {
			return v
		}
	}
	return 1
}

// CanMerge は ExperienceOrb.canMerge(orb, id, value)。
func (o *Orb) CanMerge(id int32, value int) bool {
	return !o.Removed && (o.ID-id)%40 == 0 && o.Value == value
}

// Merge は ExperienceOrb.merge(o に other をまとめる)。
func (o *Orb) Merge(other *Orb) {
	o.Count += other.Count
	o.Age = min(o.Age, other.Age)
	other.Removed = true
}

func (o *Orb) move(w World, mx, my, mz float64) (vertBelow bool) {
	cx, cy, cz := collide(w, o.Box(), mx, my, mz)
	d := cx*cx + cy*cy + cz*cz
	if d > 1.0e-7 || mx*mx+my*my+mz*mz-d < 1.0e-7 {
		o.X += cx
		o.Y += cy
		o.Z += cz
	}
	if mx != cx {
		o.VX = 0
	}
	if mz != cz {
		o.VZ = 0
	}
	o.OnGround = my < 0 && my != cy
	if my != cy {
		o.VY = 0
	}
	return my < 0 && my != cy
}

func (o *Orb) eyeInWater(w World) bool {
	eye := o.Y + OrbSize*0.85 - float64(float32(0.11111111)) // getEyeHeight は高さ×0.85
	x, y, z := floorI(o.X), floorI(eye), floorI(o.Z)
	k, h := w.Fluid(x, y, z)
	return k == 1 && float64(y)+h > eye
}

// Tick は ExperienceOrb.tick。follow は追いかけるプレイヤーの目の高さの半分の位置(いなければ ok=false)。
// rnd は溶岩で跳ねるときの乱数(nextFloat)。scanMerge が true の tick に、呼ぶ側が近くのオーブとまとめる。
func (o *Orb) Tick(w World, follow func() (px, py, pz float64, ok bool), rnd func() float32) (scanMerge bool) {
	pvx, pvy, pvz := o.VX, o.VY, o.VZ
	o.TickCount++
	stuck := len(shapes(w, o.Box())) > 0 && boxesHit(o.Box(), shapes(w, o.Box()))
	if o.eyeInWater(w) {
		o.VX *= 0.9900000095367432
		o.VY = math.Min(o.VY+5.000000237487257e-4, 0.05999999865889549)
		o.VZ *= 0.9900000095367432
	} else if !stuck {
		o.VY -= 0.03
	}
	if k, _ := w.Fluid(floorI(o.X), floorI(o.Y), floorI(o.Z)); k == 2 {
		o.VX = float64((rnd() - rnd()) * 0.2)
		o.VY = 0.20000000298023224
		o.VZ = float64((rnd() - rnd()) * 0.2)
	}
	if o.TickCount%20 == 1 {
		scanMerge = true
	}
	if px, py, pz, ok := follow(); ok {
		dx, dy, dz := px-o.X, py-o.Y, pz-o.Z
		l2 := dx*dx + dy*dy + dz*dz
		f := 1 - math.Sqrt(l2)/8
		if l := math.Sqrt(l2); l >= 1.0e-5 {
			s := f * f * 0.1
			o.VX += dx / l * s
			o.VY += dy / l * s
			o.VZ += dz / l * s
		}
	}
	// 埋まっているときの押し出し(moveTowardsClosestSpace)は未対応
	vy := o.VY
	below := o.move(w, o.VX, o.VY, o.VZ)
	drag := 0.98
	if o.OnGround {
		drag = float64(float32(w.Friction(floorI(o.X), floorI(o.Y-0.999999), floorI(o.Z))) * 0.98)
	}
	o.VX *= drag
	o.VY *= drag
	o.VZ *= drag
	if below && vy < -0.03 {
		o.VY = -vy * 0.4
	}
	o.Age++
	if o.Age >= 6000 {
		o.Removed = true
	}
	dx, dy, dz := o.VX-pvx, o.VY-pvy, o.VZ-pvz
	if dx*dx+dy*dy+dz*dz > 0.01 {
		o.HasImpulse = true
	}
	return scanMerge
}

func boxesHit(b AABB, s []AABB) bool {
	for _, x := range s {
		if b.Intersects(x) {
			return true
		}
	}
	return false
}
