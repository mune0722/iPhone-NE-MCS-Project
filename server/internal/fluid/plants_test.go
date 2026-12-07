package fluid

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// ピッチャープラントは明るければ育ち、age 3 で 2 段になる。
func TestPitcherCropGrows(t *testing.T) {
	w := newMapWorld()
	e := randomTickSetup(w)
	w.Set(0, 0, 0, bs(t, "farmland", map[string]string{"moisture": "7"}))
	w.Set(1, 0, 0, bs(t, "water", map[string]string{"level": "0"}))
	w.Set(0, 1, 0, bs(t, "pitcher_crop", map[string]string{"age": "0", "half": "lower"}))
	run(e, 600)
	if prop(w.Get(0, 1, 0), "age") != "4" || prop(w.Get(0, 2, 0), "half") != "upper" || prop(w.Get(0, 2, 0), "age") != "4" {
		t.Fatalf("lower=%v upper=%v", blockstate.Format(int32(w.Get(0, 1, 0))), blockstate.Format(int32(w.Get(0, 2, 0))))
	}
}

// 開いたアイブロッサムは昼(時計 0)になると閉じ、近くの花も遅れて閉じる。
func TestEyeblossomCloses(t *testing.T) {
	w := newMapWorld()
	e := randomTickSetup(w)
	e.ClockTicks = func() int64 { return 1000 }
	w.Set(0, 0, 0, bs(t, "grass_block", map[string]string{"snowy": "false"}))
	w.Set(0, 1, 0, bs(t, "open_eyeblossom", nil))
	w.Set(2, 1, 0, bs(t, "open_eyeblossom", nil))
	var snd []string
	e.OnSound = func(name string, x, y, z int, v, p float32) { snd = append(snd, name) }
	run(e, 200)
	if n := blockstate.States[w.Get(0, 1, 0)].Block; n != "minecraft:closed_eyeblossom" {
		t.Fatal(n)
	}
	if n := blockstate.States[w.Get(2, 1, 0)].Block; n != "minecraft:closed_eyeblossom" {
		t.Fatal(n)
	}
	if len(snd) == 0 {
		t.Fatal("音が鳴らない")
	}
}

// 割れる卵は明け方の砂の上で hatch が進み、最後に消える。
func TestTurtleEggHatches(t *testing.T) {
	w := newMapWorld()
	e := randomTickSetup(w)
	e.ClockTicks = func() int64 { return 21100 }
	w.Set(0, 0, 0, bs(t, "sand", nil))
	w.Set(0, 1, 0, bs(t, "turtle_egg", map[string]string{"eggs": "1", "hatch": "0"}))
	run(e, 100)
	if n := blockstate.States[w.Get(0, 1, 0)].Block; n != "minecraft:air" {
		t.Fatal(n)
	}
}

// 硫黄ブロックから垂れるとげは、ランダムティックで下へ伸びる(最大 2 つ分)。
func TestSulfurSpikeGrowsDown(t *testing.T) {
	w := newMapWorld()
	e := randomTickSetup(w)
	w.Set(0, 5, 0, bs(t, "sulfur", nil))
	w.Set(0, 4, 0, bs(t, "sulfur_spike", map[string]string{"vertical_direction": "down", "thickness": "tip", "waterlogged": "false"}))
	run(e, 8000)
	if n := blockstate.States[w.Get(0, 3, 0)].Block; n != "minecraft:sulfur_spike" {
		t.Fatal(n)
	}
	if prop(w.Get(0, 2, 0), "vertical_direction") == "down" && blockstate.States[w.Get(0, 2, 0)].Block == "minecraft:sulfur_spike" {
		t.Fatal("伸びすぎ")
	}
}
