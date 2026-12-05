package fluid

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// mapWorld は、y<0 が石、それより上が空気の平らな世界(変更は map に持つ)。
type mapWorld struct{ m map[[3]int]uint16 }

func newMapWorld() *mapWorld { return &mapWorld{m: map[[3]int]uint16{}} }

func (w *mapWorld) Get(x, y, z int) uint16 {
	if v, ok := w.m[[3]int{x, y, z}]; ok {
		return v
	}
	if y < 0 {
		return idStone
	}
	return idAir
}
func (w *mapWorld) Set(x, y, z int, v uint16) { w.m[[3]int{x, y, z}] = v }

func run(e *Engine, n int) {
	for i := 0; i < n; i++ {
		e.Tick()
	}
}

func TestWaterSpreadsSevenBlocks(t *testing.T) {
	w := newMapWorld()
	e := New(w)
	e.SetBlock(0, 0, 0, idWater0)
	run(e, 100)
	for dx := -9; dx <= 9; dx++ {
		f := FluidOf(w.Get(dx, 0, 0))
		d := dx
		if d < 0 {
			d = -d
		}
		switch {
		case d == 0:
			if !f.Source {
				t.Fatal("水源が消えた")
			}
		case d <= 7:
			if f.Kind != Water || int(f.Amount) != 8-d {
				t.Fatalf("x=%d: %+v", dx, f)
			}
		default:
			if !f.Empty() {
				t.Fatalf("x=%d: 届きすぎ %+v", dx, f)
			}
		}
	}
	if e.Pending() != 0 {
		t.Fatalf("予約が残っている: %d", e.Pending())
	}
}

func TestWaterRemovedDrains(t *testing.T) {
	w := newMapWorld()
	e := New(w)
	e.SetBlock(0, 0, 0, idWater0)
	run(e, 100)
	e.SetBlock(0, 0, 0, idAir)
	run(e, 1000)
	for dx := -9; dx <= 9; dx++ {
		if f := FluidOf(w.Get(dx, 0, 0)); !f.Empty() {
			t.Fatalf("x=%d に水が残っている: %+v", dx, f)
		}
	}
}

func TestInfiniteWater(t *testing.T) {
	w := newMapWorld()
	e := New(w)
	// 2つの水源の間(石の上)に空きがある → 水源になる
	e.SetBlock(0, 0, 0, idWater0)
	e.SetBlock(2, 0, 0, idWater0)
	run(e, 50)
	if f := FluidOf(w.Get(1, 0, 0)); !f.Source {
		t.Fatalf("無限水源にならない: %+v", f)
	}
}

func TestLavaRadius(t *testing.T) {
	w := newMapWorld()
	e := New(w)
	e.SetBlock(0, 0, 0, idLava0)
	run(e, 400)
	for dx := 1; dx <= 5; dx++ {
		f := FluidOf(w.Get(dx, 0, 0))
		if dx <= 3 && (f.Kind != Lava || int(f.Amount) != 8-2*dx) {
			t.Fatalf("x=%d: %+v", dx, f)
		}
		if dx > 3 && !f.Empty() {
			t.Fatalf("x=%d: %+v", dx, f)
		}
	}
}

func TestLavaMeetsWater(t *testing.T) {
	w := newMapWorld()
	e := New(w)
	e.SetBlock(0, 0, 0, idLava0)
	e.SetBlock(1, 0, 0, idWater0) // 隣は水源 → 溶岩源は黒曜石
	run(e, 10)
	if w.Get(0, 0, 0) != idObsidian {
		t.Fatalf("黒曜石にならない: %v", blockstate.States[w.Get(0, 0, 0)].Block)
	}
}

func TestSlopeSearch(t *testing.T) {
	// 穴(下が空洞)に向かう方向だけに流れる
	w := newMapWorld()
	e := New(w)
	w.Set(3, -1, 0, idAir) // 水源から東へ 3 の床に穴
	e.SetBlock(0, 0, 0, idWater0)
	run(e, 60)
	if FluidOf(w.Get(-1, 0, 0)).Kind != Water && true {
		// 西は穴から遠いので流れない
	}
	if f := FluidOf(w.Get(-1, 0, 0)); !f.Empty() {
		t.Fatalf("穴と反対(西)にも流れた: %+v", f)
	}
	if f := FluidOf(w.Get(3, -1, 0)); f.Kind != Water {
		t.Fatalf("穴に水が落ちない: %+v", f)
	}
}
