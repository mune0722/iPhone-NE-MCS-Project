package mob

import (
	"math"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// flatWorld は y<=63 が石で、その上が空気の世界。
type flatWorld struct {
	stone, air uint16
	extra      map[[3]int]uint16
	time       int64
}

func newFlat() *flatWorld {
	s, _ := blockstate.ID("minecraft:stone", nil)
	a, _ := blockstate.ID("minecraft:air", nil)
	return &flatWorld{stone: uint16(s), air: uint16(a), extra: map[[3]int]uint16{}}
}

func (w *flatWorld) State(x, y, z int) (uint16, bool) {
	if v, ok := w.extra[[3]int{x, y, z}]; ok {
		return v, true
	}
	if y <= 63 {
		return w.stone, true
	}
	return w.air, true
}
func (w *flatWorld) GameTime() int64 { return w.time }

type nullSink struct{}

func (nullSink) DamageEvent(*Mob, DamageSource)       {}
func (nullSink) EntityEvent(*Mob, int8)               {}
func (nullSink) Sound(*Mob, string, float32, float32) {}
func (nullSink) Died(*Mob, DamageSource)              {}

func newPig(w World) *Mob {
	m := New(Pig, w, 1, 1)
	m.S = nullSink{}
	return m
}

// 空中で落ちる量: 毎 tick vy = (vy - 0.08) * 0.98(travelInAir の式)。
func TestFall(t *testing.T) {
	w := newFlat()
	m := newPig(w)
	m.SetPos(0.5, 70, 0.5)
	y, vy := 70.0, 0.0
	for i := 0; i < 40; i++ {
		m.Tick()
		// 期待値: move は現在の vy(前の tick の値)で動き、そのあと vy = (vy - 0.08) * 0.98
		ny := y + vy
		if ny < 64 {
			ny = 64
		}
		if math.Abs(m.Y-ny) > 1e-12 {
			t.Fatalf("tick %d: y=%v want %v", i, m.Y, ny)
		}
		if m.OnGround {
			break
		}
		y = ny
		vy = (vy - 0.08) * float64(float32(0.98))
		if math.Abs(m.VY-vy) > 1e-12 {
			t.Fatalf("tick %d: vy=%v want %v", i, m.VY, vy)
		}
	}
	if !m.OnGround || m.Y != 64 {
		t.Fatalf("着地していない y=%v ground=%v", m.Y, m.OnGround)
	}
}

// 段差(0.6 以下)は自動で上る。1 ブロックは上れない。
func TestStepUp(t *testing.T) {
	w := newFlat()
	m := newPig(w)
	m.SetPos(0.5, 64, 0.5)
	m.OnGround = true
	slab, _ := blockstate.ID("minecraft:stone_slab", map[string]string{"type": "bottom", "waterlogged": "false"})
	w.extra[[3]int{2, 64, 0}] = uint16(slab)
	top := 0.0
	for i := 0; i < 20; i++ {
		m.MoveSelf(Vec3{0.2, -0.0784, 0})
		top = math.Max(top, m.Y)
	}
	if top != 64.5 {
		t.Fatalf("半ブロックを上れなかった top=%v", top)
	}
	m2 := newPig(w)
	m2.SetPos(0.5, 64, 0.5)
	m2.OnGround = true
	w.extra[[3]int{2, 64, 0}] = w.stone
	for i := 0; i < 20; i++ {
		m2.MoveSelf(Vec3{0.2, -0.0784, 0})
	}
	if m2.Y != 64 || m2.X > 1.56 {
		t.Fatalf("1 ブロックを上ってしまった x=%v y=%v", m2.X, m2.Y)
	}
}
