package mob

import "testing"

// 平地で豚が歩き回る(RandomStroll)・恋の相手に近づいて子どもが生まれる(Breed)。
func TestStrollWanders(t *testing.T) {
	w := &testWorld{flatWorld: newFlat()}
	m := newPig(w)
	m.SetPos(0.5, 64, 0.5)
	m.OnGround = true
	for i := 0; i < 3000; i++ {
		w.time++
		m.Tick()
	}
	if m.DistanceToSqr(0.5, 64, 0.5) < 1 {
		t.Fatalf("3000 tick たっても動かない: (%.2f,%.2f,%.2f)", m.X, m.Y, m.Z)
	}
}

type testWorld struct {
	*flatWorld
	mobs  []*Mob
	child []*Mob
}

func (w *testWorld) MobsIn(b AABB) []*Mob {
	var out []*Mob
	for _, m := range w.mobs {
		if m.Box().Intersects(b) {
			out = append(out, m)
		}
	}
	return out
}

func (w *testWorld) AddChild(t *Type, x, y, z float64) *Mob {
	c := New(t, w, int32(100+len(w.child)), 7)
	c.SetPos(x, y, z)
	w.child = append(w.child, c)
	return c
}

func TestBreed(t *testing.T) {
	w := &testWorld{flatWorld: newFlat()}
	a := newPig(w)
	a.ID = 1
	b := New(Pig, w, 2, 2)
	b.S = nullSink{}
	a.SetPos(0.5, 64, 0.5)
	b.SetPos(3.5, 64, 0.5)
	a.OnGround, b.OnGround = true, true
	w.mobs = []*Mob{a, b}
	a.SetInLove(0)
	b.SetInLove(0)
	for i := 0; i < 400 && len(w.child) == 0; i++ {
		w.time++
		a.Tick()
		b.Tick()
	}
	if len(w.child) != 1 {
		t.Fatalf("子どもが生まれない a=(%.2f,%.2f) b=(%.2f,%.2f) love=%d,%d", a.X, a.Z, b.X, b.Z, a.LoveTime, b.LoveTime)
	}
	if !w.child[0].IsBaby() || a.IsInLove() || a.Age != 6000 {
		t.Fatalf("状態が違う baby=%v love=%v age=%d", w.child[0].IsBaby(), a.IsInLove(), a.Age)
	}
}

// Players は mob.PlayerSource(近くに 1 人いる。いないと noActionTime が溜まり、散歩しなくなる)。
func (w *testWorld) Players() []PlayerInfo {
	return []PlayerInfo{{ID: 900, X: 0, Y: 64, Z: 20, EyeY: 65.62, Alive: true, Visibility: 1}}
}
