// Package entity はアイテムエンティティ(ドロップしたアイテム)の動き。
// バニラの ItemEntity.tick と Entity.move(衝突)に合わせてある。
package entity

import "math"

// World はアイテムの動きに必要な世界の情報。座標はブロック座標。
type World interface {
	// Boxes はブロックの当たり判定(ブロック内の相対座標 minX,minY,minZ,maxX,maxY,maxZ)。
	Boxes(x, y, z int) [][6]float64
	// Friction はブロックの滑りやすさ(普通は 0.6)。
	Friction(x, y, z int) float64
	// Fluid はブロックの中の液体の種類(0 なし 1 水 2 溶岩)と、その高さ(0〜1)。
	Fluid(x, y, z int) (kind int, height float64)
}

// Stack はアイテムの山。
type Stack struct {
	Item   string
	Count  int
	Damage int    // minecraft:damage
	Ench   string // minecraft:enchantments("id=level" の昇順、server.stack.ench と同じ)
	Chg    string // minecraft:charged_projectiles(弩に装填した弾のアイテム名をコンマでつないだもの。空なら部品なし)
	Comp   string // その他の部品(NBT のバイト列。stack.comp と同じ)
}

const (
	Width  = 0.25
	Height = 0.25

	DefaultPickupDelay = 10
	Lifespan           = 6000
	NeverPickup        = 32767
)

// Item はアイテムエンティティ。
type Item struct {
	ID          int32
	UUID        [16]byte
	X, Y, Z     float64
	VX, VY, VZ  float64
	OnGround    bool
	HasImpulse  bool // 速度が大きく変わった(クライアントに速度を送り直す)
	Stack       Stack
	PickupDelay int
	Age         int
	TickCount   int
	Removed     bool
	MaxStack    int
}

// AABB は当たり判定の箱。
type AABB struct{ MinX, MinY, MinZ, MaxX, MaxY, MaxZ float64 }

func (i *Item) Box() AABB {
	return AABB{i.X - Width/2, i.Y, i.Z - Width/2, i.X + Width/2, i.Y + Height, i.Z + Width/2}
}

func (b AABB) move(dx, dy, dz float64) AABB {
	return AABB{b.MinX + dx, b.MinY + dy, b.MinZ + dz, b.MaxX + dx, b.MaxY + dy, b.MaxZ + dz}
}

func (b AABB) inflate(x, y, z float64) AABB {
	return AABB{b.MinX - x, b.MinY - y, b.MinZ - z, b.MaxX + x, b.MaxY + y, b.MaxZ + z}
}

// Intersects は 2 つの箱が重なるか(接しているだけは重ならない)。
func (b AABB) Intersects(o AABB) bool {
	return b.MinX < o.MaxX && b.MaxX > o.MinX && b.MinY < o.MaxY && b.MaxY > o.MinY && b.MinZ < o.MaxZ && b.MaxZ > o.MinZ
}

// Inflate は箱を各方向に広げる(プレイヤーの拾える範囲に使う)。
func (b AABB) Inflate(x, y, z float64) AABB { return b.inflate(x, y, z) }

const eps = 1.0e-7

func floorI(v float64) int { return int(math.Floor(v)) }

// shapes は箱 bb が動く範囲にあるブロックの当たり判定(世界座標)。
func shapes(w World, bb AABB) []AABB {
	var out []AABB
	for x := floorI(bb.MinX - eps); x <= floorI(bb.MaxX+eps); x++ {
		for y := floorI(bb.MinY - eps); y <= floorI(bb.MaxY+eps); y++ {
			for z := floorI(bb.MinZ - eps); z <= floorI(bb.MaxZ+eps); z++ {
				for _, b := range w.Boxes(x, y, z) {
					out = append(out, AABB{float64(x) + b[0], float64(y) + b[1], float64(z) + b[2], float64(x) + b[3], float64(y) + b[4], float64(z) + b[5]})
				}
			}
		}
	}
	return out
}

// collideAxis は箱 bb を軸方向に d だけ動かしたとき、形 s にぶつからずに動ける量。
func collideAxis(axis int, bb AABB, s []AABB, d float64) float64 {
	if math.Abs(d) < eps {
		return 0
	}
	lo := [3]float64{bb.MinX, bb.MinY, bb.MinZ}
	hi := [3]float64{bb.MaxX, bb.MaxY, bb.MaxZ}
	for _, b := range s {
		blo := [3]float64{b.MinX, b.MinY, b.MinZ}
		bhi := [3]float64{b.MaxX, b.MaxY, b.MaxZ}
		overlap := true
		for k := 0; k < 3; k++ {
			if k != axis && !(lo[k] < bhi[k]-eps && hi[k] > blo[k]+eps) {
				overlap = false
			}
		}
		if !overlap {
			continue
		}
		if d > 0 {
			if gap := blo[axis] - hi[axis]; gap >= -eps && gap < d {
				d = gap
			}
		} else {
			if gap := bhi[axis] - lo[axis]; gap <= eps && gap > d {
				d = gap
			}
		}
		if math.Abs(d) < eps {
			return 0
		}
	}
	return d
}

// collide は Entity.collide(段差なし)。
func collide(w World, bb AABB, mx, my, mz float64) (float64, float64, float64) {
	if mx == 0 && my == 0 && mz == 0 {
		return 0, 0, 0
	}
	// 動く範囲全体の箱
	region := AABB{math.Min(bb.MinX, bb.MinX+mx), math.Min(bb.MinY, bb.MinY+my), math.Min(bb.MinZ, bb.MinZ+mz),
		math.Max(bb.MaxX, bb.MaxX+mx), math.Max(bb.MaxY, bb.MaxY+my), math.Max(bb.MaxZ, bb.MaxZ+mz)}
	s := shapes(w, region)
	if len(s) == 0 {
		return mx, my, mz
	}
	if my != 0 {
		my = collideAxis(1, bb, s, my)
		if my != 0 {
			bb = bb.move(0, my, 0)
		}
	}
	zFirst := math.Abs(mx) < math.Abs(mz)
	if zFirst && mz != 0 {
		mz = collideAxis(2, bb, s, mz)
		if mz != 0 {
			bb = bb.move(0, 0, mz)
		}
	}
	if mx != 0 {
		mx = collideAxis(0, bb, s, mx)
		if !zFirst && mx != 0 {
			bb = bb.move(mx, 0, 0)
		} else if mx != 0 {
			bb = bb.move(mx, 0, 0)
		}
	}
	if !zFirst && mz != 0 {
		mz = collideAxis(2, bb, s, mz)
	}
	return mx, my, mz
}

// move は Entity.move(MoverType.SELF)。
func (i *Item) move(w World, mx, my, mz float64) {
	cx, cy, cz := collide(w, i.Box(), mx, my, mz)
	d := cx*cx + cy*cy + cz*cz
	if d > 1.0e-7 || mx*mx+my*my+mz*mz-d < 1.0e-7 {
		i.X += cx
		i.Y += cy
		i.Z += cz
	}
	if mx != cx {
		i.VX = 0
	}
	if mz != cz {
		i.VZ = 0
	}
	i.OnGround = my < 0 && my != cy
	if my != cy {
		i.VY = 0 // 着地(粘液ブロックなどの跳ね返りは未対応)
	}
}

// fluidHeight は箱が液体につかっている高さ(Entity.updateFluidHeightAndDoFluidPushing)。流れで押される分は未対応。
func (i *Item) fluidHeight(w World, kind int) float64 {
	bb := i.Box().inflate(-0.001, -0.001, -0.001)
	h := 0.0
	for x := floorI(bb.MinX); x <= floorI(math.Ceil(bb.MaxX))-1; x++ {
		for y := floorI(bb.MinY); y <= floorI(math.Ceil(bb.MaxY))-1; y++ {
			for z := floorI(bb.MinZ); z <= floorI(math.Ceil(bb.MaxZ))-1; z++ {
				k, fh := w.Fluid(x, y, z)
				if k != kind {
					continue
				}
				if top := float64(y) + fh; top >= bb.MinY {
					h = math.Max(h, top-bb.MinY)
				}
			}
		}
	}
	return h
}

// Tick は ItemEntity.tick の 1 回分。merge は近くの同じアイテムとの合体(呼ぶ側が相手を探す)。
// 戻り値: 合体の判定をする tick なら true。
func (i *Item) Tick(w World) (mergeNow bool) {
	if i.Stack.Count <= 0 {
		i.Removed = true
		return false
	}
	i.TickCount++
	if i.PickupDelay > 0 && i.PickupDelay != NeverPickup {
		i.PickupDelay--
	}
	ox, oy, oz := i.X, i.Y, i.Z
	pvx, pvy, pvz := i.VX, i.VY, i.VZ
	switch {
	case i.fluidHeight(w, 1) > 0.1: // 水の中
		i.VX *= float64(float32(0.99))
		if i.VY < 0.06 {
			i.VY += float64(float32(5.0e-4))
		}
		i.VZ *= float64(float32(0.99))
	case i.fluidHeight(w, 2) > 0.1: // 溶岩の中
		i.VX *= float64(float32(0.95))
		if i.VY < 0.06 {
			i.VY += float64(float32(5.0e-4))
		}
		i.VZ *= float64(float32(0.95))
	default:
		i.VY -= 0.04
	}
	if !i.OnGround || i.VX*i.VX+i.VZ*i.VZ > float64(float32(1.0e-5)) || (i.TickCount+int(i.ID))%4 == 0 {
		i.move(w, i.VX, i.VY, i.VZ)
		friction := float64(float32(0.98))
		if i.OnGround {
			friction = float64(float32(w.Friction(floorI(i.X), floorI(i.Y-0.500001), floorI(i.Z))) * float32(0.98))
		}
		i.VX *= friction
		i.VY *= 0.98
		i.VZ *= friction
		if i.OnGround && i.VY < 0 {
			i.VY *= -0.5
		}
	}
	moved := floorI(ox) != floorI(i.X) || floorI(oy) != floorI(i.Y) || floorI(oz) != floorI(i.Z)
	every := 40
	if moved {
		every = 2
	}
	if i.TickCount%every == 0 && i.mergable() {
		mergeNow = true
	}
	if i.Age != -32768 {
		i.Age++
	}
	dx, dy, dz := i.VX-pvx, i.VY-pvy, i.VZ-pvz
	if dx*dx+dy*dy+dz*dz > 0.01 {
		i.HasImpulse = true
	}
	if i.Age >= Lifespan {
		i.Removed = true
	}
	return mergeNow
}

func (i *Item) mergable() bool {
	return i.PickupDelay != NeverPickup && i.Age != -32768 && i.Age < Lifespan && i.Stack.Count < i.MaxStack
}

// Mergable は合体できる状態か。
func (i *Item) Mergable() bool { return !i.Removed && i.mergable() }

// TryMerge は近くの同じアイテム o と合体する(ItemEntity.tryToMerge)。
// 数の多い方に少ない方が入る。入りきらなかった分は残る。
func (i *Item) TryMerge(o *Item) {
	if i == o || i.Removed || o.Removed || i.Stack.Item != o.Stack.Item || i.Stack.Damage != o.Stack.Damage || i.Stack.Ench != o.Stack.Ench || i.Stack.Chg != o.Stack.Chg || i.Stack.Comp != o.Stack.Comp || !o.mergable() || i.Stack.Count+o.Stack.Count > i.MaxStack {
		return
	}
	if o.Stack.Count < i.Stack.Count {
		merge(i, o)
	} else {
		merge(o, i)
	}
}

// merge は from の分を to に足す。
func merge(to, from *Item) {
	n := min(from.Stack.Count, to.MaxStack-to.Stack.Count)
	if n <= 0 {
		return
	}
	to.Stack.Count += n
	from.Stack.Count -= n
	to.PickupDelay = max(to.PickupDelay, from.PickupDelay)
	to.Age = min(to.Age, from.Age)
	if from.Stack.Count <= 0 {
		from.Removed = true
	}
}
