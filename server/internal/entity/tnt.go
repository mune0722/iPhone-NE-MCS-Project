package entity

import "math"

// 着火した TNT(PrimedTnt)の動き。バニラの tick と Entity.move に合わせてある。爆発・消える判定は呼び出し側。

// DefaultFuse は PrimedTnt.DEFAULT_FUSE_TIME。
const DefaultFuse = 80

// Tnt は着火した TNT のエンティティ(箱は落下ブロックと同じ 0.98 角)。
type Tnt struct {
	Falling
	Fuse  int
	Power float32
}

// NewTnt は PrimedTnt(level, x, y, z, owner):位置はそのまま(ブロックから出すときは呼び出し側が +0.5 する)。
// 初めの速度は、ランダムな向きに水平 0.02、上へ 0.2。
func NewTnt(id int32, x, y, z float64, rnd float64) *Tnt {
	d := rnd * math.Pi * 2
	t := &Tnt{Fuse: DefaultFuse, Power: 4.0}
	t.ID, t.X, t.Y, t.Z = id, x, y, z
	t.VX, t.VY, t.VZ = -math.Sin(d)*0.02, 0.2, -math.Cos(d)*0.02
	return t
}

// Step は PrimedTnt.tick の動きの部分:重力 0.04 → 移動 → 空気抵抗 0.98 → 地面なら (0.7, −0.5, 0.7) 倍 → 導火線 −1。
// 導火線が 0 以下になったら true(爆発する)。
func (t *Tnt) Step(w World) bool {
	t.Move(w, false) // applyGravity + move(PrimedTnt は落下ダメージを出さない)
	t.Drag()
	if t.OnGround {
		t.VX *= 0.7
		t.VY *= -0.5
		t.VZ *= 0.7
	}
	t.Fuse--
	return t.Fuse <= 0
}
