package server

import (
	"math"
	mrand "math/rand/v2"
	"sort"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
)

// かまど・燻製器・溶鉱炉(AbstractFurnaceBlockEntity)。
// 中身と進み具合はバニラと同じ NBT のキー(cooking_time_spent / cooking_total_time / lit_time_remaining /
// lit_total_time / speed_multiplier / RecipesUsed / Items)でチャンクの block_entities に持つ。
// 誰も開いていなくても、メモリにあるチャンクのかまどは毎 tick 動く(serverTick)。

var (
	idWetSponge   = item.ID("minecraft:wet_sponge")
	idBucket      = item.ID("minecraft:bucket")
	idWaterBucket = item.ID("minecraft:water_bucket")
)

// furnaceKinds は調理ブロックエンティティの種類とメニューの名前。
var furnaceKinds = map[string]struct{ menu, title string }{
	"minecraft:furnace":       {"minecraft:furnace", "container.furnace"},
	"minecraft:smoker":        {"minecraft:smoker", "container.smoker"},
	"minecraft:blast_furnace": {"minecraft:blast_furnace", "container.blast_furnace"},
}

const (
	furnaceSlotInput  = 0
	furnaceSlotFuel   = 1
	furnaceSlotResult = 2
	furnaceMaxStack   = 99 // Container.getMaxStackSize
	defaultCookTotal  = 200
)

// furnace は 1 つのかまど。items は開いている画面のコンテナと同じ並びを共有する。
type furnace struct {
	kind                           string
	pos                            [3]int
	c                              *container // items を持つコンテナ(画面とも共有)
	lit, litTotal, cook, cookTotal int32      // lit_time_remaining, lit_total_time, cooking_time_spent, cooking_total_time
	speed                          float32    // speed_multiplier
	used                           map[string]int32
	seen                           int64 // 最後に tick したときの s.tick
}

func newFurnace(kind string) *furnace {
	return &furnace{kind: kind, c: &container{kind: kind, items: make([]stack, 3), viewers: map[*Player]bool{}}, speed: 1, used: map[string]int32{}}
}

func (f *furnace) items() []stack { return f.c.items }

// recipe は材料に合うレシピ(RecipeManager.CachedCheck.getRecipeFor)。
func (f *furnace) recipe(in stack) *item.CookRecipe {
	if in.empty() {
		return nil
	}
	return item.CookingRecipe(f.kind, in.id)
}

// recipeTotalTime は getTotalCookTime(holder, be):cookingtime ÷ speed_multiplier(切り上げ)。
func (f *furnace) recipeTotalTime(r *item.CookRecipe) int32 {
	t := r.Time
	if f.speed > 0 {
		return int32(math.Ceil(float64(float32(t) / f.speed)))
	}
	return t
}

// totalCookTime は getTotalCookTime(level, be):今の材料のレシピ(なければ 200)。
func (f *furnace) totalCookTime() int32 {
	if r := f.recipe(f.items()[furnaceSlotInput]); r != nil {
		return f.recipeTotalTime(r)
	}
	return defaultCookTotal
}

// setItem は AbstractFurnaceBlockEntity.setItem の副作用(材料が別の物になったら焼き時間をやり直す)。
// old は置き換える前の中身。items を書き換えたあとに呼ぶ。
func (f *furnace) itemChanged(slot int, old stack) {
	cur := f.items()[slot]
	same := !cur.empty() && !old.empty() && sameItem(old, cur)
	if slot == furnaceSlotInput && !same {
		f.cookTotal = f.totalCookTime()
		f.cook = 0
	}
}

func (f *furnace) setItem(slot int, st stack) {
	old := f.items()[slot]
	if st.empty() {
		st = stack{}
	}
	f.items()[slot] = st
	f.itemChanged(slot, old)
}

// canBurn は結果を結果スロットに足せるか。
func (f *furnace) canBurn(res stack) bool {
	out := f.items()[furnaceSlotResult]
	if out.empty() {
		return true
	}
	if !sameItem(out, res) {
		return false
	}
	return out.n+res.n <= min(furnaceMaxStack, item.MaxStack(res.id))
}

// burn は材料を 1 つ減らして結果を足す(burn。濡れたスポンジは空のバケツを水入りに)。
func (f *furnace) burn(res stack) {
	it := f.items()
	if it[furnaceSlotResult].empty() {
		it[furnaceSlotResult] = res
	} else {
		it[furnaceSlotResult].n += res.n
	}
	if it[furnaceSlotInput].id == idWetSponge && !it[furnaceSlotFuel].empty() && it[furnaceSlotFuel].id == idBucket {
		it[furnaceSlotFuel] = stack{id: idWaterBucket, n: 1}
	}
	it[furnaceSlotInput].n--
	if it[furnaceSlotInput].n <= 0 {
		it[furnaceSlotInput] = stack{}
	}
}

// consumeFuel は燃料を 1 つ使う(残る物があれば、空になった枠にはそれを、まだ残っていれば足元に落とす)。
func (f *furnace) consumeFuel(drop func(stack)) {
	it := f.items()
	fuel := it[furnaceSlotFuel]
	rem := item.Remainder(fuel.id)
	fuel.n--
	if fuel.n <= 0 {
		fuel = stack{}
	}
	if rem != 0 {
		if fuel.empty() {
			fuel = stack{id: rem, n: 1}
		} else {
			drop(stack{id: rem, n: 1})
		}
	}
	it[furnaceSlotFuel] = fuel
}

// tick は AbstractFurnaceBlockEntity.serverTick。ブロックの lit を変えるべきか(wasLit != lit)と、setChanged するかを返す。
func (f *furnace) tick(drop func(stack)) (wasLit, lit, changed bool) {
	if f.lit > 0 {
		wasLit = true
		f.lit--
		lit = f.lit > 0
	}
	it := f.items()
	fuel, in := it[furnaceSlotFuel], it[furnaceSlotInput]
	hasIn, hasFuel := !in.empty(), !fuel.empty()
	if lit || (hasFuel && hasIn) {
		if hasIn {
			if r := f.recipe(in); r != nil {
				res := stack{id: r.Result, n: r.Count}
				if f.canBurn(res) {
					if !lit {
						burn := item.BurnTime(f.kind, fuel.id)
						speed := item.FuelSpeed(f.kind, fuel.id)
						f.lit, f.litTotal, f.speed = burn, burn, speed
						if f.cookTotal > 0 && f.cook < f.cookTotal {
							frac := float32(f.cook) / float32(f.cookTotal)
							f.cookTotal = f.recipeTotalTime(r)
							f.cook = int32(math.Ceil(float64(frac * float32(f.cookTotal))))
						}
						if burn > 0 {
							f.consumeFuel(drop)
							lit = true
							changed = true
						}
					}
					if lit {
						f.cook++
						if f.cook >= f.cookTotal {
							f.cook = 0
							f.cookTotal = f.recipeTotalTime(r)
							f.burn(res)
							f.used[r.ID]++
							changed = true
						}
					} else {
						f.cook = 0
					}
				} else {
					f.cook = 0
				}
			}
		} else {
			f.cook = 0
		}
	} else if f.cook > 0 {
		f.cook = max(0, min(f.cook-2, f.cookTotal))
	}
	if wasLit != lit {
		changed = true
	}
	return
}

// data は画面の ContainerData(0 燃焼の残り・1 燃焼の全体・2 焼いた時間・3 焼く時間の全体)。
func (f *furnace) data() [4]int32 { return [4]int32{f.lit, f.litTotal, f.cook, f.cookTotal} }

// --- 保存 ---

func nbtInt(v any) int32 {
	switch n := v.(type) {
	case int32:
		return n
	case int8:
		return int32(n)
	case int16:
		return int32(n)
	case int64:
		return int32(n)
	case float32:
		return int32(n)
	case float64:
		return int32(n)
	}
	return 0
}

// loadFurnace は block_entities のデータから作る(loadAdditional)。
func loadFurnace(kind string, d map[string]any) *furnace {
	f := newFurnace(kind)
	if d == nil {
		return f
	}
	if list, ok := d["Items"].([]any); ok {
		for _, e := range list {
			m, _ := e.(map[string]any)
			if slot, ok := m["Slot"].(int8); ok && slot >= 0 && int(slot) < 3 {
				f.items()[slot] = nbtStack(m)
			}
		}
	}
	f.cook = nbtInt(d["cooking_time_spent"])
	f.cookTotal = nbtInt(d["cooking_total_time"])
	f.lit = nbtInt(d["lit_time_remaining"])
	f.litTotal = nbtInt(d["lit_total_time"])
	f.speed = 1
	if v, ok := d["speed_multiplier"].(float32); ok {
		f.speed = v
	}
	if m, ok := d["RecipesUsed"].(map[string]any); ok {
		for k, v := range m {
			f.used[k] = nbtInt(v)
		}
	}
	return f
}

// writeNBT は saveAdditional(Items は saveContainer が書く)。
func (f *furnace) writeNBT(d map[string]any) {
	d["cooking_time_spent"] = f.cook
	d["cooking_total_time"] = f.cookTotal
	d["lit_time_remaining"] = f.lit
	d["lit_total_time"] = f.litTotal
	d["speed_multiplier"] = f.speed
	used := map[string]any{}
	for k, v := range f.used {
		used[k] = v
	}
	d["RecipesUsed"] = used
}

// --- 経験値(getRecipesToAwardAndPopExperience) ---

// popExperience は使ったレシピぶんの経験値を出し、記録を空にする(createExperience:小数部分は確率で切り上げ)。
func (s *Server) popFurnaceExperience(f *furnace, x, y, z float64) {
	keys := make([]string, 0, len(f.used))
	for k := range f.used {
		keys = append(keys, k)
	}
	sort.Strings(keys) // バニラは Reference2IntOpenHashMap の順。乱数の使い順だけが違う
	for _, k := range keys {
		r := item.CookingRecipeByID(k)
		if r == nil {
			continue
		}
		s.awardExperience(x, y, z, furnaceExperience(f.used[k], r.XP, mrand.Float32))
	}
	f.used = map[string]int32{}
}

// furnaceExperience は createExperience の個数計算:floor(count×xp)+(小数部分 > nextFloat なら 1)。
func furnaceExperience(count int32, xp float32, nextFloat func() float32) int {
	v := float32(count) * xp
	n := int(math.Floor(float64(v)))
	frac := v - float32(math.Floor(float64(v)))
	if frac != 0 && nextFloat() < frac {
		n++
	}
	return n
}

// --- サーバーとのつなぎ ---

// furnaceAt はその位置のかまど(なければ保存データから作る)。かまどでなければ nil。
func (s *Server) furnaceAt(x, y, z int) *furnace {
	k := [3]int{x, y, z}
	if f := s.furnaces[k]; f != nil {
		return f
	}
	kind := blockstate.BlockEntityType(s.level.Get(x, y, z))
	if _, ok := furnaceKinds[kind]; !ok {
		return nil
	}
	return s.adoptFurnace(kind, k, s.beData(x, y, z))
}

func (s *Server) adoptFurnace(kind string, k [3]int, d map[string]any) *furnace {
	f := loadFurnace(kind, d)
	f.pos = k
	f.c.pos = k
	f.c.f = f
	s.furnaces[k] = f
	s.containers[k] = f.c
	return f
}

// saveFurnace は状態を block_entities に書く。
func (s *Server) saveFurnace(f *furnace) {
	s.saveContainer(f.c) // Items と cooking 系のキー
}

// tickFurnaces はメモリにある全チャンクのかまどを 1 tick 進める(BlockEntityTicker)。
func (s *Server) tickFurnaces() {
	for _, col := range s.level.Columns() {
		if len(col.BlockEntities) == 0 {
			continue
		}
		for k, d := range col.BlockEntities {
			id, _ := d["id"].(string)
			if _, ok := furnaceKinds[id]; !ok {
				continue
			}
			if blockstate.BlockEntityType(col.Get(k[0]&15, k[1], k[2]&15)) != id {
				continue // ブロックはもうない
			}
			f := s.furnaces[k]
			if f == nil {
				f = s.adoptFurnace(id, k, d)
			}
			f.seen = s.tick
			s.tickFurnace(f, col)
		}
	}
	for k, f := range s.furnaces {
		if f.seen != s.tick && len(f.c.viewers) == 0 {
			delete(s.furnaces, k)
			delete(s.containers, k)
		}
	}
}

func (s *Server) tickFurnace(f *furnace, col *chunk.Column) {
	x, y, z := f.pos[0], f.pos[1], f.pos[2]
	d0 := f.data()
	wasLit, lit, changed := f.tick(func(st stack) { s.dropItemStack(float64(x), float64(y), float64(z), st) })
	if wasLit != lit {
		v := s.level.Get(x, y, z)
		val := "false"
		if lit {
			val = "true"
		}
		if nv, ok := blockstate.With(int32(v), "lit", val); ok {
			s.level.Set(x, y, z, uint16(nv))
			s.blockUpdate(x, y, z, col)
		}
	}
	if changed || f.data() != d0 || f.lit > 0 || f.cook > 0 {
		s.saveFurnace(f) // バニラは setChanged のときだけだが、こちらは保存データが状態そのもの
	}
	for v := range f.c.viewers {
		v.syncFurnaceMenu()
	}
}
