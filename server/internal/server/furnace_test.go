package server

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
)

// testdata/furnace_oracle.json.gz は tools/furnace-oracle/furnace_oracle.py が本物のバニラサーバー(RCON、/tick step)から取った、
// 1 tick ごとの状態。同じ操作を furnace に行って、毎 tick 一致することを確かめる。

type oracleState struct {
	Lit      int32            `json:"lit_time_remaining"`
	LitTotal int32            `json:"lit_total_time"`
	Cook     int32            `json:"cooking_time_spent"`
	CookTot  int32            `json:"cooking_total_time"`
	Speed    float32          `json:"speed_multiplier"`
	Items    map[string][]any `json:"items"`
	Used     map[string]int32 `json:"used"`
	BlockLit bool             `json:"lit"`
	_        struct{}         `json:"-"`
}

type oracleOp struct {
	Op    string             `json:"op"`
	Slot  int                `json:"slot"`
	ID    string             `json:"id"`
	Count int32              `json:"count"`
	NBT   map[string]float64 `json:"nbt"`
}

type oracleScenario struct {
	Name    string                `json:"name"`
	Kind    string                `json:"kind"`
	Setup   []oracleOp            `json:"setup"`
	Ticks   int                   `json:"ticks"`
	Actions map[string][]oracleOp `json:"actions"`
	Lit     bool                  `json:"lit"`
	States  []oracleState         `json:"states"`
}

type oracleData struct {
	Scenarios []oracleScenario                        `json:"scenarios"`
	Fuels     map[string]map[string][]any             `json:"fuels"`
	Recipes   map[string]map[string]oracleRecipeCheck `json:"recipes"`
}

type oracleRecipeCheck struct {
	Total int32            `json:"total"`
	Spent int32            `json:"spent"`
	Items map[string][]any `json:"items"`
	Used  map[string]int32 `json:"used"`
}

func loadOracle(t *testing.T) *oracleData {
	fh, err := os.Open("testdata/furnace_oracle.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	zr, err := gzip.NewReader(fh)
	if err != nil {
		t.Fatal(err)
	}
	var d oracleData
	if err := json.NewDecoder(zr).Decode(&d); err != nil {
		t.Fatal(err)
	}
	return &d
}

func applyOp(f *furnace, op oracleOp) {
	switch op.Op {
	case "set":
		id := item.ID(op.ID)
		if op.ID == "minecraft:air" || op.Count == 0 && op.ID == "" {
			f.setItem(op.Slot, stack{})
			return
		}
		f.setItem(op.Slot, stack{id: id, n: op.Count})
	case "merge":
		for k, v := range op.NBT {
			switch k {
			case "cooking_time_spent":
				f.cook = int32(v)
			case "cooking_total_time":
				f.cookTotal = int32(v)
			case "lit_time_remaining":
				f.lit = int32(v)
			case "lit_total_time":
				f.litTotal = int32(v)
			case "speed_multiplier":
				f.speed = float32(v)
			}
		}
	}
}

func itemsOf(f *furnace) map[string][]any {
	m := map[string][]any{}
	for i, st := range f.items() {
		if !st.empty() {
			m[strconv.Itoa(i)] = []any{item.Name(st.id), float64(st.n)}
		}
	}
	return m
}

func normItems(m map[string][]any) map[string][]any {
	out := map[string][]any{}
	for k, v := range m {
		out[k] = []any{v[0], v[1].(float64)}
	}
	return out
}

func (f *furnace) diff(want oracleState) string {
	if f.lit != want.Lit || f.litTotal != want.LitTotal || f.cook != want.Cook || f.cookTotal != want.CookTot || f.speed != want.Speed {
		return fmt.Sprintf("lit %d/%d cook %d/%d speed %v, want lit %d/%d cook %d/%d speed %v",
			f.lit, f.litTotal, f.cook, f.cookTotal, f.speed, want.Lit, want.LitTotal, want.Cook, want.CookTot, want.Speed)
	}
	if got, w := itemsOf(f), normItems(want.Items); !reflect.DeepEqual(got, w) {
		return fmt.Sprintf("items %v, want %v", got, w)
	}
	used := map[string]int32{}
	for k, v := range f.used {
		used[k] = v
	}
	if want.Used == nil {
		want.Used = map[string]int32{}
	}
	if !reflect.DeepEqual(used, want.Used) {
		return fmt.Sprintf("used %v, want %v", used, want.Used)
	}
	return ""
}

func TestFurnaceOracleScenarios(t *testing.T) {
	d := loadOracle(t)
	for _, sc := range d.Scenarios {
		t.Run(sc.Name, func(t *testing.T) {
			f := newFurnace(sc.Kind)
			blockLit := sc.Lit
			for _, op := range sc.Setup {
				applyOp(f, op)
			}
			if m := f.diff(sc.States[0]); m != "" {
				t.Fatalf("初期: %s", m)
			}
			for tick := 0; tick < sc.Ticks; tick++ {
				for _, op := range sc.Actions[strconv.Itoa(tick)] {
					applyOp(f, op)
				}
				wasLit, lit, _ := f.tick(func(st stack) { t.Fatalf("tick %d: 想定外のドロップ %v", tick+1, st) })
				if wasLit != lit {
					blockLit = lit
				}
				want := sc.States[tick+1]
				if m := f.diff(want); m != "" {
					t.Fatalf("tick %d: %s", tick+1, m)
				}
				if blockLit != want.BlockLit {
					t.Fatalf("tick %d: ブロックの lit %v, want %v", tick+1, blockLit, want.BlockLit)
				}
			}
		})
	}
}

// 全燃料 × 3 種類のブロックで、1 tick 後の燃焼時間・速度・燃料スロットが一致する。
func TestFurnaceOracleFuels(t *testing.T) {
	d := loadOracle(t)
	inputs := map[string]string{"minecraft:furnace": "minecraft:raw_iron", "minecraft:smoker": "minecraft:beef", "minecraft:blast_furnace": "minecraft:raw_iron"}
	n := 0
	for kind, fuels := range d.Fuels {
		for name, w := range fuels {
			f := newFurnace(kind)
			f.setItem(0, stack{id: item.ID(inputs[kind]), n: 1})
			f.setItem(1, stack{id: item.ID(name), n: 1})
			f.tick(func(stack) {})
			var slot1 any
			if st := f.items()[1]; !st.empty() {
				slot1 = []any{item.Name(st.id), float64(st.n)}
			}
			if float64(f.lit) != w[0].(float64) || float64(f.litTotal) != w[1].(float64) || float64(f.speed) != w[2].(float64) || !reflect.DeepEqual(slot1, w[3]) {
				t.Errorf("%s の燃料 %s: lit %d/%d speed %v slot1 %v, want %v", kind, name, f.lit, f.litTotal, f.speed, slot1, w)
			}
			n++
		}
	}
	if n < 3*300 {
		t.Fatalf("燃料の数が少ない: %d", n)
	}
}

// 全レシピの材料 × 3 種類のブロックで、できる物・使ったレシピが一致する(どのブロックで焼けるかも)。
func TestFurnaceOracleRecipes(t *testing.T) {
	d := loadOracle(t)
	for kind, m := range d.Recipes {
		for in, w := range m {
			f := newFurnace(kind)
			f.setItem(0, stack{id: item.ID(in), n: 1})
			f.setItem(1, stack{id: item.ID("minecraft:coal"), n: 1})
			f.cook = 198
			if f.cookTotal != w.Total {
				t.Errorf("%s の %s: 焼く時間 %d, want %d", kind, in, f.cookTotal, w.Total)
			}
			for i := 0; i < 3; i++ {
				f.tick(func(stack) {})
			}
			if got := itemsOf(f); !reflect.DeepEqual(got, normItems(w.Items)) || f.cook != w.Spent {
				t.Errorf("%s の %s: items %v spent %d, want %v %d", kind, in, got, f.cook, w.Items, w.Spent)
			}
			want := w.Used
			if want == nil {
				want = map[string]int32{}
			}
			if !reflect.DeepEqual(f.used, want) {
				t.Errorf("%s の %s: used %v, want %v", kind, in, f.used, want)
			}
		}
	}
}

func TestFurnaceExperience(t *testing.T) {
	// 0.7 × 3 = 2.1 → 2 個 + 0.1 の確率で 1 個(floor + frac)
	if n := furnaceExperience(3, 0.7, func() float32 { return 0.05 }); n != 3 {
		t.Fatalf("got %d", n)
	}
	if n := furnaceExperience(3, 0.7, func() float32 { return 0.5 }); n != 2 {
		t.Fatalf("got %d", n)
	}
	if n := furnaceExperience(10, 0.1, func() float32 { t.Fatal("frac のみ"); return 0 }); n != 1 {
		t.Fatalf("got %d", n)
	}
}

func newFurnaceTestServer(t *testing.T) (*Server, *Player) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	p := &Player{s: s, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 10000), closed: make(chan struct{})}
	s.players[1] = p
	p.joined = true
	st, _ := blockstate.ID("minecraft:furnace", map[string]string{"facing": "north", "lit": "false"})
	s.level.Set(0, 300, 0, uint16(st))
	return s, p
}

// 画面から入れて tick で焼け、誰も開いていなくても進み、結果を取ると経験値が出て、壊すと中身が出る。
func TestFurnaceInGame(t *testing.T) {
	s, p := newFurnaceTestServer(t)
	p.inv[36] = stack{id: item.ID("minecraft:raw_iron"), n: 3}
	p.inv[37] = stack{id: item.ID("minecraft:coal"), n: 1}
	s.openFurnace(p, 0, 300, 0)
	if p.nslots() != 39 {
		t.Fatalf("スロット数 %d", p.nslots())
	}
	p.handleClick(p.cur().id, 30, 0, clickQuickMove) // ホットバー 0(鉄)→ 材料
	p.handleClick(p.cur().id, 31, 0, clickQuickMove) // 石炭 → 燃料
	f := s.furnaces[[3]int{0, 300, 0}]
	if f.items()[0].n != 3 || f.items()[1].n != 1 || f.cookTotal != 200 {
		t.Fatalf("入っていない: %v total %d", f.items(), f.cookTotal)
	}
	// 結果スロットには置けない
	p.carried = stack{id: item.ID("minecraft:dirt"), n: 1}
	p.handleClick(p.cur().id, 2, 0, clickPickup)
	if !f.items()[2].empty() {
		t.Fatal("結果スロットに置けてしまった")
	}
	p.carried = stack{}
	p.closeMenu(true)
	for i := 0; i < 200; i++ {
		s.tick++
		s.tickFurnaces()
	}
	if st := &blockstate.States[s.level.Get(0, 300, 0)]; st.Props["lit"] != "true" {
		t.Fatal("lit になっていない")
	}
	if f.items()[2].n != 1 || f.used["minecraft:iron_ingot_from_smelting_raw_iron"] != 1 {
		t.Fatalf("焼けていない: %v %v", f.items(), f.used)
	}
	if d := s.beData(0, 300, 0); d == nil || d["cooking_time_spent"] != int32(0) || d["lit_time_remaining"] != int32(1600-199) {
		t.Fatalf("保存データ: %v", d)
	}
	// 結果を取る(0.7 の経験値は 0 個か 1 個)
	s.openFurnace(p, 0, 300, 0)
	p.handleClick(p.cur().id, 2, 0, clickPickup)
	if p.carried.n != 1 || len(f.used) != 0 {
		t.Fatalf("取れていない: %v %v", p.carried, f.used)
	}
	p.closeMenu(true)
	n := len(s.items)
	s.removeBlockEntity(0, 300, 0, true)
	if len(s.items) <= n || s.furnaces[[3]int{0, 300, 0}] != nil {
		t.Fatal("壊したときに中身が出ない")
	}
}
