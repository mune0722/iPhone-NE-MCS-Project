package mob

import "testing"

type fakeHand struct {
	item  string
	used  int
	dmg   int
	filld string
}

func (f *fakeHand) ID() int32                   { return 900 }
func (f *fakeHand) Held(int) string             { return f.item }
func (f *fakeHand) UsePlayerItem(int)           { f.used++ }
func (f *fakeHand) ReplaceHeld(_ int, s string) { f.filld = s }
func (f *fakeHand) DamageHeld(_ int, n int)     { f.dmg += n }

type spawnWorld struct {
	*testWorld
	items []string
}

func (w *spawnWorld) SpawnItem(x, y, z float64, item string, n int) { w.items = append(w.items, item) }

func TestInteractFeedAndShearAndMilk(t *testing.T) {
	w := &spawnWorld{testWorld: &testWorld{flatWorld: newFlat()}}
	pig := newPig(w)
	h := &fakeHand{item: "minecraft:carrot"}
	if !pig.MobInteract(h, 0) || !pig.IsInLove() || h.used != 1 {
		t.Fatal("餌で恋にならない")
	}
	if pig.MobInteract(h, 0) {
		t.Fatal("恋のあいだは二度目の餌を受けない")
	}
	baby := newPig(w)
	baby.SetAge(-24000)
	if !baby.MobInteract(h, 0) || baby.Age <= -24000 {
		t.Fatalf("子どもが育たない age=%d", baby.Age)
	}
	sh := New(Sheep, w, 2, 3)
	sh.S = nullSink{}
	sh.SetPos(0.5, 64, 0.5)
	hs := &fakeHand{item: "minecraft:shears"}
	if !sh.MobInteract(hs, 0) || hs.dmg != 1 || len(w.items) != 1 || w.items[0] != "minecraft:white_wool" {
		t.Fatalf("毛刈り: %v dmg=%d", w.items, hs.dmg)
	}
	if sh.MobInteract(hs, 0) {
		t.Fatal("刈った羊をもう一度刈れてしまう")
	}
	cow := New(Cow, w, 3, 4)
	cow.S = nullSink{}
	hb := &fakeHand{item: "minecraft:bucket"}
	if !cow.MobInteract(hb, 0) || hb.filld != "minecraft:milk_bucket" {
		t.Fatal("乳搾り")
	}
}

func TestChickenEgg(t *testing.T) {
	w := &spawnWorld{testWorld: &testWorld{flatWorld: newFlat()}}
	c := New(Chicken, w, 1, 9)
	c.S = nullSink{}
	c.SetPos(0.5, 64, 0.5)
	c.OnGround = true
	for i := 0; i < 12100 && len(w.items) == 0; i++ {
		w.time++
		c.Tick()
	}
	if len(w.items) != 1 || w.items[0] != "minecraft:egg" {
		t.Fatalf("卵を産まない: %v", w.items)
	}
}

// 羊の子の色は親の色を混ぜる(赤+黄=橙、白+黒=灰)。レシピがなければどちらかの親の色。
func TestSheepMixedColor(t *testing.T) {
	w := &testWorld{flatWorld: newFlat()}
	a := New(Sheep, w, 1, 1)
	a.S = nullSink{}
	for _, c := range []struct{ x, y, want string }{{"red", "yellow", "orange"}, {"black", "white", "gray"}, {"white", "red", "pink"}} {
		if g := a.mixedColor(c.x, c.y); g != c.want {
			t.Fatal(c, g)
		}
	}
	if g := a.mixedColor("lime", "lime"); g != "lime" {
		t.Fatal(g)
	}
}
