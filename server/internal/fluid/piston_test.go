package fluid

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

func bs(t *testing.T, name string, props map[string]string) uint16 {
	t.Helper()
	id, ok := blockstate.ID("minecraft:"+name, props)
	if !ok {
		t.Fatalf("no state %s %v", name, props)
	}
	return uint16(id)
}

// 粘着なしピストンが石を押して、腕が伸び、止まる。
func TestPistonExtends(t *testing.T) {
	w := newMapWorld()
	e := New(w)
	w.Set(0, 1, 0, bs(t, "piston", map[string]string{"facing": "east", "extended": "false"}))
	w.Set(1, 1, 0, idStone)
	w.Set(0, 1, 1, bs(t, "redstone_block", nil))
	// 隣の更新で動き出す:ピストンに近隣更新を出す
	e.updateNeighborsAt(0, 1, 1)
	run(e, 1)
	if got := blockstate.Format(int32(w.Get(0, 1, 0))); got == "" || prop(w.Get(0, 1, 0), "extended") != "true" {
		t.Fatalf("ピストンが伸びていない: %s", got)
	}
	run(e, 4)
	if n := blockstate.States[w.Get(1, 1, 0)].Block; n != "minecraft:piston_head" {
		t.Fatalf("(1,1,0)=%s", n)
	}
	if n := blockstate.States[w.Get(2, 1, 0)].Block; n != "minecraft:stone" {
		t.Fatalf("(2,1,0)=%s", n)
	}
	// 電源を外すと縮む
	w.Set(0, 1, 1, idAir)
	e.updateNeighborsAt(0, 1, 1)
	run(e, 6)
	if p := w.Get(0, 1, 0); prop(p, "extended") != "false" {
		t.Fatalf("縮んでいない")
	}
	if n := blockstate.States[w.Get(1, 1, 0)].Block; n != "minecraft:air" {
		t.Fatalf("(1,1,0)=%s", n)
	}
}

func prop(s uint16, k string) string { return blockstate.States[s].Props[k] }

// 粘着ピストンは縮むとき、腕の先のブロックを引き戻す。
func TestStickyPistonPulls(t *testing.T) {
	w := newMapWorld()
	e := New(w)
	w.Set(0, 1, 0, bs(t, "sticky_piston", map[string]string{"facing": "east", "extended": "false"}))
	w.Set(1, 1, 0, idStone)
	w.Set(0, 1, 1, bs(t, "redstone_block", nil))
	e.updateNeighborsAt(0, 1, 1)
	run(e, 6)
	if n := blockstate.States[w.Get(2, 1, 0)].Block; n != "minecraft:stone" {
		t.Fatalf("(2,1,0)=%s", n)
	}
	w.Set(0, 1, 1, idAir)
	e.updateNeighborsAt(0, 1, 1)
	run(e, 6)
	if n := blockstate.States[w.Get(1, 1, 0)].Block; n != "minecraft:stone" {
		t.Fatalf("(1,1,0)=%s", n)
	}
	if n := blockstate.States[w.Get(2, 1, 0)].Block; n != "minecraft:air" {
		t.Fatalf("(2,1,0)=%s", n)
	}
}

// ランダムティックでサトウキビの age が進み、15 を超えると 1 つ伸びる。
func TestSugarCaneRandomTick(t *testing.T) {
	w := newMapWorld()
	e := New(w)
	w.Set(0, 0, 0, bs(t, "sand", nil))
	w.Set(1, 0, 0, bs(t, "water", map[string]string{"level": "0"}))
	w.Set(0, 1, 0, bs(t, "sugar_cane", map[string]string{"age": "0"}))
	e.RandomTickSpeed = 3000
	e.RandomChunks = func() [][2]int { return [][2]int{{0, 0}} }
	run(e, 200)
	if n := blockstate.States[w.Get(0, 2, 0)].Block; n != "minecraft:sugar_cane" {
		t.Fatalf("(0,2,0)=%s", n)
	}
}

func randomTickSetup(w *mapWorld) *Engine {
	e := New(w)
	e.RandomTickSpeed = 3000
	e.RandomChunks = func() [][2]int { return [][2]int{{0, 0}} }
	e.Light = func(x, y, z int) (int, int) { return 15, 0 }
	e.SkyDarken = func() int { return 0 }
	return e
}

// 小麦は明るければ age が進む。
func TestWheatGrows(t *testing.T) {
	w := newMapWorld()
	e := randomTickSetup(w)
	w.Set(0, 0, 0, bs(t, "farmland", map[string]string{"moisture": "7"}))
	w.Set(1, 0, 0, bs(t, "water", map[string]string{"level": "0"}))
	w.Set(0, 1, 0, bs(t, "wheat", map[string]string{"age": "0"}))
	run(e, 300)
	if prop(w.Get(0, 1, 0), "age") != "7" {
		t.Fatalf("age=%s", prop(w.Get(0, 1, 0), "age"))
	}
}

// 草は明るければ隣の土に広がり、覆われると土に戻る。
func TestGrassSpreads(t *testing.T) {
	w := newMapWorld()
	e := randomTickSetup(w)
	w.Set(0, 0, 0, bs(t, "grass_block", map[string]string{"snowy": "false"}))
	w.Set(1, 0, 0, bs(t, "dirt", nil))
	run(e, 100)
	if n := blockstate.States[w.Get(1, 0, 0)].Block; n != "minecraft:grass_block" {
		t.Fatalf("(1,0,0)=%s", n)
	}
	w.Set(0, 1, 0, bs(t, "stone", nil))
	run(e, 100)
	if n := blockstate.States[w.Get(0, 0, 0)].Block; n != "minecraft:dirt" {
		t.Fatalf("(0,0,0)=%s", n)
	}
}

// 昆布は水の中を上へ伸び、先に伸びたら下は体(kelp_plant)になる。
func TestKelpGrows(t *testing.T) {
	w := newMapWorld()
	e := randomTickSetup(w)
	e.RandomTickSpeed = 1000
	w.Set(0, 0, 0, bs(t, "sand", nil))
	for y := 1; y <= 8; y++ {
		w.Set(0, y, 0, bs(t, "water", map[string]string{"level": "0"}))
	}
	w.Set(0, 1, 0, bs(t, "kelp", map[string]string{"age": "0"}))
	run(e, 1000) // 1 マスあたりの成長は 1 tick に約 0.034 回(1000/4096×0.14)。100 tick では 2 回伸びない確率が約 15% あった
	if n := blockstate.States[w.Get(0, 3, 0)].Block; n != "minecraft:kelp" && n != "minecraft:kelp_plant" {
		t.Fatalf("(0,3,0)=%s", n)
	}
	if n := blockstate.States[w.Get(0, 1, 0)].Block; n != "minecraft:kelp_plant" {
		t.Fatalf("(0,1,0)=%s", n)
	}
}

// 銅ブロックはランダムティックで風化が進む(周りに進んだ銅があると進まない)。
func TestCopperWeathers(t *testing.T) {
	w := newMapWorld()
	e := randomTickSetup(w)
	w.Set(0, 0, 0, bs(t, "copper_block", nil))
	run(e, 400)
	if n := blockstate.States[w.Get(0, 0, 0)].Block; n == "minecraft:copper_block" {
		t.Fatalf("風化していない")
	}
}

// 火は隣の燃えやすいブロックを燃やす(確率で燃え尽きるか火に変わる)。
func TestFireBurnsPlanks(t *testing.T) {
	w := newMapWorld()
	e := New(w)
	e.Difficulty = func() int { return 2 }
	w.Set(1, 0, 0, bs(t, "oak_planks", nil))
	w.Set(1, 1, 0, bs(t, "oak_planks", nil))
	e.SetBlock(0, 0, 0, bs(t, "fire", map[string]string{"age": "0", "north": "false", "east": "false", "south": "false", "west": "false", "up": "false"}))
	run(e, 1500)
	if n := blockstate.States[w.Get(1, 0, 0)].Block; n == "minecraft:oak_planks" {
		t.Fatalf("板が燃えていない")
	}
}

// 砂は 2 tick 後に落ちはじめ(ブロックは消えて OnFalling)、着地で置き直される。
func TestSandFalls(t *testing.T) {
	w := newMapWorld()
	e := New(w)
	var got []uint16
	e.OnFalling = func(x, y, z int, s uint16) { got = append(got, s) }
	sand := bs(t, "sand", nil)
	e.SetBlock(0, 5, 0, sand)
	run(e, 3)
	if len(got) != 1 || got[0] != sand {
		t.Fatalf("OnFalling=%v", got)
	}
	if w.Get(0, 5, 0) != idAir {
		t.Fatalf("元の場所が空いていない")
	}
	if !e.FallingLanded(0, 0, 0, sand, false) || w.Get(0, 0, 0) != sand {
		t.Fatalf("着地で置けない")
	}
	// 下が空気の場所には置けない(isFree)
	if e.FallingLanded(0, 3, 0, sand, false) {
		t.Fatalf("宙には置けない")
	}
}

// コンクリートパウダーは水に着地するとコンクリートになる。
func TestConcretePowderSolidifies(t *testing.T) {
	w := newMapWorld()
	e := New(w)
	w.Set(0, 0, 0, bs(t, "water", map[string]string{"level": "0"}))
	p := bs(t, "white_concrete_powder", nil)
	if !e.FallingLanded(0, 0, 0, p, true) {
		t.Fatalf("置けない")
	}
	if n := blockstate.States[w.Get(0, 0, 0)].Block; n != "minecraft:white_concrete" {
		t.Fatalf("(0,0,0)=%s", n)
	}
}

// サボテンは age が進み、15 で 1 つ伸びる。
func TestCactusGrows(t *testing.T) {
	w := newMapWorld()
	e := randomTickSetup(w)
	w.Set(0, 0, 0, bs(t, "sand", nil))
	w.Set(0, 1, 0, bs(t, "cactus", map[string]string{"age": "0"}))
	run(e, 200)
	if n := blockstate.States[w.Get(0, 2, 0)].Block; n != "minecraft:cactus" && n != "minecraft:cactus_flower" {
		t.Fatalf("(0,2,0)=%s", n)
	}
}

// 竹は明るければ伸びる。
func TestBambooGrows(t *testing.T) {
	w := newMapWorld()
	e := randomTickSetup(w)
	w.Set(0, 0, 0, bs(t, "dirt", nil))
	w.Set(0, 1, 0, bs(t, "bamboo", map[string]string{"age": "0", "leaves": "none", "stage": "0"}))
	run(e, 300)
	if n := blockstate.States[w.Get(0, 2, 0)].Block; n != "minecraft:bamboo" {
		t.Fatalf("(0,2,0)=%s", n)
	}
}

// 実のなる茎は age 7 になると隣に実をつけ、自分は attached になる。
func TestMelonStemFruit(t *testing.T) {
	w := newMapWorld()
	e := randomTickSetup(w)
	w.Set(0, 0, 0, bs(t, "farmland", map[string]string{"moisture": "7"}))
	w.Set(0, 1, 0, bs(t, "melon_stem", map[string]string{"age": "7"}))
	for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		w.Set(d[0], 0, d[1], bs(t, "dirt", nil))
	}
	run(e, 600)
	if n := blockstate.States[w.Get(0, 1, 0)].Block; n != "minecraft:attached_melon_stem" {
		t.Fatalf("stem=%s", n)
	}
}

// ツタは広がる。
func TestVineSpreads(t *testing.T) {
	w := newMapWorld()
	e := randomTickSetup(w)
	for y := 0; y < 6; y++ {
		w.Set(1, y, 0, bs(t, "stone", nil))
	}
	w.Set(0, 5, 0, bs(t, "vine", map[string]string{"east": "true", "north": "false", "south": "false", "west": "false", "up": "false"}))
	run(e, 2000)
	if n := blockstate.States[w.Get(0, 4, 0)].Block; n != "minecraft:vine" {
		t.Fatalf("(0,4,0)=%s", n)
	}
}

// ネザーラックの上が埋まったニリウムはネザーラックに戻る。
func TestNyliumReverts(t *testing.T) {
	w := newMapWorld()
	e := randomTickSetup(w)
	w.Set(0, 0, 0, bs(t, "crimson_nylium", nil))
	w.Set(0, 1, 0, bs(t, "stone", nil))
	run(e, 200)
	if n := blockstate.States[w.Get(0, 0, 0)].Block; n != "minecraft:netherrack" {
		t.Fatalf("nylium=%s", n)
	}
}

// 周りが明るければ氷は融けて水になる。
func TestIceMelts(t *testing.T) {
	w := newMapWorld()
	e := randomTickSetup(w)
	e.Light = func(x, y, z int) (int, int) { return 0, 15 }
	w.Set(0, 0, 0, bs(t, "ice", nil))
	run(e, 200)
	if n := blockstate.States[w.Get(0, 0, 0)].Block; n != "minecraft:water" {
		t.Fatalf("ice=%s", n)
	}
}

// コーラスフラワーは育つ。
func TestChorusGrows(t *testing.T) {
	w := newMapWorld()
	e := randomTickSetup(w)
	w.Set(0, 0, 0, bs(t, "end_stone", nil))
	w.Set(0, 1, 0, bs(t, "chorus_flower", map[string]string{"age": "0"}))
	run(e, 300)
	if n := blockstate.States[w.Get(0, 1, 0)].Block; n != "minecraft:chorus_plant" {
		t.Fatalf("(0,1,0)=%s", n)
	}
}

// 動力を受けたディスペンサーは 4 tick 後に dispenseFrom を呼ぶ(一度だけ)。
func TestDispenserTick(t *testing.T) {
	w := newMapWorld()
	e := New(w)
	n := 0
	e.OnDispense = func(x, y, z int) { n++ }
	w.Set(0, 1, 0, bs(t, "dispenser", map[string]string{"facing": "east", "triggered": "false"}))
	w.Set(0, 1, 1, bs(t, "redstone_block", nil))
	e.updateNeighborsAt(0, 1, 1)
	run(e, 10)
	if n != 1 || prop(w.Get(0, 1, 0), "triggered") != "true" {
		t.Fatalf("n=%d", n)
	}
}

// stage 1 の苗木はランダム tick で木の生成を求める(stage 0 なら先に stage 1 になる)。
func TestSaplingAdvance(t *testing.T) {
	w := newMapWorld()
	e := randomTickSetup(w)
	got := 0
	e.OnGrowTree = func(x, y, z int, s uint16) { got++ }
	w.Set(0, 0, 0, bs(t, "grass_block", map[string]string{"snowy": "false"}))
	w.Set(0, 1, 0, bs(t, "oak_sapling", map[string]string{"stage": "0"}))
	run(e, 600)
	if got == 0 && prop(w.Get(0, 1, 0), "stage") != "1" {
		t.Fatalf("stage=%s got=%d", prop(w.Get(0, 1, 0), "stage"), got)
	}
	if got == 0 {
		t.Fatalf("木の生成を求めていない")
	}
}

// 動力を受けた TNT は着火の要求を出して消える。
func TestTntPrimedByPower(t *testing.T) {
	w := newMapWorld()
	e := New(w)
	n := 0
	e.OnPrimeTnt = func(x, y, z int) { n++ }
	w.Set(0, 1, 0, bs(t, "tnt", map[string]string{"unstable": "false"}))
	w.Set(0, 1, 1, bs(t, "redstone_block", nil))
	e.updateNeighborsAt(0, 1, 1)
	run(e, 2)
	if n != 1 || blockstate.States[w.Get(0, 1, 0)].Block != "minecraft:air" {
		t.Fatalf("n=%d block=%s", n, blockstate.States[w.Get(0, 1, 0)].Block)
	}
}

// アメジストの塊は芽を出す。
func TestBuddingAmethyst(t *testing.T) {
	w := newMapWorld()
	e := randomTickSetup(w)
	w.Set(0, 0, 0, bs(t, "budding_amethyst", nil))
	run(e, 300)
	found := false
	for _, d := range [][3]int{{0, 1, 0}, {1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 0, -1}, {0, -1, 0}} {
		n := blockstate.States[w.Get(d[0], d[1], d[2])].Block
		if n == "minecraft:small_amethyst_bud" || n == "minecraft:medium_amethyst_bud" || n == "minecraft:large_amethyst_bud" || n == "minecraft:amethyst_cluster" {
			found = true
		}
	}
	if !found {
		t.Fatal("芽が出ていない")
	}
}
