package server

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// 醸造台(BrewingStandBlockEntity / BrewingStandMenu)。
// 中身と進み具合はバニラと同じ NBT のキー(Items / BrewTime / total_brew_time / Fuel / total_fuel / speed_multiplier)で
// チャンクの block_entities に持つ。誰も開いていなくても、メモリにあるチャンクの醸造台は毎 tick 動く(tickBlockEntities)。

const (
	brewSlotIngredient = 3
	brewSlotFuel       = 4
	brewDefaultFuel    = 20 // data/minecraft/context_int_provider/brewing/uses_default(定数 20)
	brewDefaultTime    = 400
)

var idBlazePowder = item.ID("minecraft:blaze_powder")

// brewStand は 1 つの醸造台。
type brewStand struct {
	c             *container // items は 5 枠(画面とも共有)
	pos           [3]int
	brewTime      int32
	totalBrewTime int32
	fuel          int32
	totalFuel     int32
	speed         float32
	ingredient    int32 // 醸造を始めたときの材料(Item)
	lastBits      *[3]bool
	saved         [5]stack // 最後に書き出した中身(画面から動かされた分を拾う)
	savedData     [4]int32
}

func newBrewStand() *brewStand {
	return &brewStand{c: &container{kind: "minecraft:brewing_stand", items: make([]stack, 5), viewers: map[*Player]bool{}}, totalBrewTime: brewDefaultTime, totalFuel: brewDefaultFuel, speed: 1}
}

func (b *brewStand) items() []stack { return b.c.items }

// data は ContainerData(0 醸造の残り・1 燃料の使用回数・2 醸造の全体・3 燃料の全体)。
func (b *brewStand) data() [4]int32 {
	return [4]int32{b.brewTime, b.fuel, b.totalBrewTime, b.totalFuel}
}

// brewFuel は DataComponents.BREWING_FUEL を持つか(持つのはブレイズパウダーだけ。uses・speed_multiplier は既定)。
func isBrewingFuel(st stack) bool { return !st.empty() && st.id == idBlazePowder }

// --- レシピ(RecipePropertySet BREWING_REAGENTS / BREWING_INPUTS と BrewingRecipe) ---

var (
	brewReagents map[string]bool
	brewInputs   map[string]bool
	brewIndex    map[[3]string]item.Brew
)

func brewInit() {
	if brewIndex != nil {
		return
	}
	brewReagents, brewInputs, brewIndex = map[string]bool{}, map[string]bool{}, map[[3]string]item.Brew{}
	for _, r := range item.BrewingRecipes() {
		brewReagents[r.Reagent] = true
		brewInputs[r.In] = true
		brewIndex[[3]string{r.In, r.InPotion, r.Reagent}] = r
	}
	// ItemTags.BREWING_POTION_INPUTS(data/minecraft/tags/item/brewing_potion_inputs)
	for _, n := range []string{"minecraft:potion", "minecraft:splash_potion", "minecraft:lingering_potion", "minecraft:glass_bottle"} {
		brewInputs[n] = true
	}
}

// isBrewReagent は RecipePropertySet.BREWING_REAGENTS.test。
func isBrewReagent(st stack) bool {
	brewInit()
	return !st.empty() && brewReagents[item.Name(st.id)]
}

// isPotionInput は PotionIngredient.isPotionInput(BREWING_INPUTS か、タグ brewing_potion_inputs)。
func isPotionInput(st stack) bool {
	brewInit()
	return !st.empty() && brewInputs[item.Name(st.id)]
}

// potionOf は minecraft:potion_contents の potion(なければ "")。PotionsPredicate.matches が見る値。
func potionOf(st stack) string {
	v, ok := st.getComp("minecraft:potion_contents")
	if !ok {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case map[string]any:
		s, _ := x["potion"].(string)
		return s
	}
	return ""
}

// brewRecipe は BrewingRecipe.matches(BrewingInput(材料, 瓶))。
func brewRecipe(reagent, bottle stack) (item.Brew, bool) {
	brewInit()
	if reagent.empty() || bottle.empty() {
		return item.Brew{}, false
	}
	p := potionOf(bottle)
	if p == "" {
		return item.Brew{}, false
	}
	r, ok := brewIndex[[3]string{item.Name(bottle.id), p, item.Name(reagent.id)}]
	return r, ok
}

// brewAssemble は BrewingRecipe.assemble(出力のテンプレートから作る新しい 1 個)。
func brewAssemble(r item.Brew) stack {
	st := stack{id: item.ID(r.Out), n: 1}
	st.setComp("minecraft:potion_contents", map[string]any{"potion": r.OutPotion})
	return st
}

// isBrewable は isBrewable(材料が試薬で、瓶のどれかにレシピがある)。
func (b *brewStand) isBrewable() bool {
	it := b.items()
	if it[brewSlotIngredient].empty() || !isBrewReagent(it[brewSlotIngredient]) {
		return false
	}
	for i := 0; i < 3; i++ {
		if it[i].empty() {
			continue
		}
		if _, ok := brewRecipe(it[brewSlotIngredient], it[i]); ok {
			return true
		}
	}
	return false
}

// canPlaceItem は BrewingStandBlockEntity.canPlaceItem。
func (b *brewStand) canPlaceItem(slot int, st stack) bool {
	switch slot {
	case brewSlotFuel:
		return isBrewingFuel(st)
	case brewSlotIngredient:
		return isBrewReagent(st)
	}
	return isPotionInput(st) && b.items()[slot].empty()
}

// canTakeThroughFace は canTakeItemThroughFace(スロット 3 は空き瓶だけ)。
func (b *brewStand) canTakeThroughFace(slot int, st stack) bool {
	if slot == brewSlotIngredient {
		return item.Name(st.id) == "minecraft:glass_bottle"
	}
	return true
}

func (b *brewStand) potionBits() [3]bool {
	var out [3]bool
	for i := 0; i < 3; i++ {
		out[i] = !b.items()[i].empty()
	}
	return out
}

// doBrew は doBrew:瓶を作り替え、材料を 1 つ減らし(残る物があれば置く・足元に落とす)、levelEvent 1035。
func (s *Server) doBrew(b *brewStand) {
	it := b.items()
	ing := it[brewSlotIngredient]
	for i := 0; i < 3; i++ {
		if r, ok := brewRecipe(ing, it[i]); ok {
			it[i] = brewAssemble(r)
		}
	}
	rem := item.Remainder(ing.id)
	ing.n--
	if ing.n <= 0 {
		ing = stack{}
	}
	if rem != 0 {
		if ing.empty() {
			ing = stack{id: rem, n: 1}
		} else {
			s.dropItemStack(float64(b.pos[0]), float64(b.pos[1]), float64(b.pos[2]), stack{id: rem, n: 1})
		}
	}
	it[brewSlotIngredient] = ing
	mobWorld{s}.LevelEvent(1035, b.pos[0], b.pos[1], b.pos[2], 0)
}

// tick は BrewingStandBlockEntity.serverTick。
func (s *Server) tickBrewStand(b *brewStand) {
	it := b.items()
	if b.fuel <= 0 && isBrewingFuel(it[brewSlotFuel]) {
		b.fuel = brewDefaultFuel
		b.totalFuel = b.fuel
		b.speed = 1
		fuel := it[brewSlotFuel]
		rem := item.Remainder(fuel.id)
		fuel.n--
		if fuel.n <= 0 {
			fuel = stack{}
		}
		if rem != 0 {
			if fuel.empty() {
				fuel = stack{id: rem, n: 1}
			} else {
				s.dropItemStack(float64(b.pos[0]), float64(b.pos[1]), float64(b.pos[2]), stack{id: rem, n: 1})
			}
		}
		it[brewSlotFuel] = fuel
	}
	canBrew := b.isBrewable()
	brewing := b.brewTime > 0
	ing := it[brewSlotIngredient]
	if brewing {
		b.brewTime--
		done := b.brewTime == 0
		if done && canBrew {
			s.doBrew(b)
		} else if !canBrew || ing.id != b.ingredient {
			b.brewTime = 0
		}
	} else if canBrew && b.fuel > 0 {
		sp := float32(1)
		if b.speed > 0 {
			sp = b.speed
		}
		b.fuel--
		b.brewTime = int32(math.Ceil(float64(float32(brewDefaultTime) / sp)))
		b.totalBrewTime = b.brewTime
		b.ingredient = ing.id
	}
	bits := b.potionBits()
	if b.lastBits == nil || *b.lastBits != bits {
		b.lastBits = &bits
		x, y, z := b.pos[0], b.pos[1], b.pos[2]
		v := s.level.Get(x, y, z)
		if blockstate.States[v].Block == "minecraft:brewing_stand" {
			nv := int32(v)
			for i, on := range bits {
				val := "false"
				if on {
					val = "true"
				}
				if w, ok := blockstate.With(nv, "has_bottle_"+string(rune('0'+i)), val); ok {
					nv = int32(w)
				}
			}
			if uint16(nv) != v {
				s.level.Set(x, y, z, uint16(nv))
				s.blockUpdate(x, y, z, s.level.Column(x>>4, z>>4))
			}
		}
	}
}

// --- 保存 ---

func loadBrewStand(d map[string]any) *brewStand {
	b := newBrewStand()
	if d == nil {
		return b
	}
	if list, ok := d["Items"].([]any); ok {
		for _, e := range list {
			m, _ := e.(map[string]any)
			if slot, ok := m["Slot"].(int8); ok && slot >= 0 && int(slot) < 5 {
				b.items()[slot] = nbtStack(m)
			}
		}
	}
	b.brewTime = nbtInt(d["BrewTime"])
	b.totalBrewTime = brewDefaultTime
	if v, ok := d["total_brew_time"]; ok {
		b.totalBrewTime = nbtInt(v)
	}
	if b.brewTime > 0 {
		b.ingredient = b.items()[brewSlotIngredient].id
	}
	b.fuel = nbtInt(d["Fuel"])
	b.totalFuel = brewDefaultFuel
	if v, ok := d["total_fuel"]; ok {
		b.totalFuel = nbtInt(v)
	}
	b.speed = 1
	if v, ok := d["speed_multiplier"].(float32); ok {
		b.speed = v
	}
	return b
}

func (b *brewStand) writeNBT(d map[string]any) {
	d["BrewTime"] = b.brewTime
	d["total_brew_time"] = b.totalBrewTime
	d["Fuel"] = b.fuel
	d["total_fuel"] = b.totalFuel
	d["speed_multiplier"] = b.speed
}

// brewStandAt はその位置の醸造台(なければ保存データから作る)。醸造台でなければ nil。
func (s *Server) brewStandAt(x, y, z int) *brewStand {
	k := [3]int{x, y, z}
	if c := s.containers[k]; c != nil {
		return c.bs
	}
	if s.beKind(x, y, z) != "minecraft:brewing_stand" {
		return nil
	}
	return s.adoptBrewStand(k, s.beData(x, y, z))
}

func (s *Server) adoptBrewStand(k [3]int, d map[string]any) *brewStand {
	b := loadBrewStand(d)
	b.pos = k
	b.c.pos = k
	b.c.bs = b
	b.saved = [5]stack{}
	copy(b.saved[:], b.items())
	b.savedData = b.data()
	s.containers[k] = b.c
	return b
}

// --- 画面(BrewingStandMenu) ---

var menuBrewing = vanilla.Registries["minecraft:menu"]["minecraft:brewing_stand"]

// brewQuickMove は BrewingStandMenu.quickMoveStack。バニラは「燃料の枠に入った」場合に空を返す
// (moveItemStackTo が元の山を直接減らすので、それでも元の枠は減っている)ので、その動きを残す。
func (p *Player) brewQuickMove(x *xmenu, st *stack, i int) bool {
	const invStart, invEnd, hotStart, hotEnd = 5, 32, 32, 41
	rollback := func() bool { *p.slotRef(i) = *st; return false } // 動かした分だけ元の枠を減らして、空(動かなかった扱い)を返す
	switch {
	case i >= 0 && i <= 4:
		return p.moveItemStackTo(st, 5, 41, true)
	case isBrewingFuel(*st):
		if p.moveItemStackTo(st, 4, 5, false) {
			return rollback()
		}
		if isBrewReagent(*st) && !p.moveItemStackTo(st, 3, 4, false) {
			return rollback()
		}
	case isBrewReagent(*st):
		if !p.moveItemStackTo(st, 3, 4, false) {
			return false
		}
	case isPotionInput(*st):
		if !p.moveItemStackTo(st, 0, 3, false) {
			return false
		}
	case i >= invStart && i < invEnd:
		if !p.moveItemStackTo(st, hotStart, hotEnd, false) {
			return false
		}
	case i >= hotStart && i < hotEnd:
		if !p.moveItemStackTo(st, invStart, invEnd, false) {
			return false
		}
	default:
		if !p.moveItemStackTo(st, 5, 41, false) {
			return false
		}
	}
	return true
}

// openBrewStand は BrewingStandBlock.useWithoutItem。
func (s *Server) openBrewStand(p *Player, bx, by, bz int) {
	if p.gamemode == 3 {
		return
	}
	b := s.brewStandAt(bx, by, bz)
	if b == nil {
		return
	}
	s.saveContainer(b.c) // ブロックエンティティを作っておく(ティックの対象になる)
	x := &xmenu{kind: menuBrewing, title: "container.brewing", slots: b.items(), pos: [3]int{bx, by, bz}, owner: b.c}
	x.mayPlaceIn = func(p *Player, i int, st stack) bool { return b.canPlaceItem(i, st) }
	x.slotLimit = func(i int, st stack) int32 {
		if i < 3 {
			return 1 // PotionSlot.getMaxStackSize
		}
		return 99
	}
	x.quick = func(p *Player, st *stack, i int) bool { return p.brewQuickMove(x, st, i) }
	x.refresh = func() { d := b.data(); x.data = d[:] }
	x.removed = func(p *Player) { delete(b.c.viewers, p); s.saveContainer(b.c) }
	b.c.viewers[p] = true
	x.refresh()
	p.openX(x)
}

// syncBrewViewers は tick のあと、画面の中身とデータが変わっていれば送る(broadcastChanges)。
func (s *Server) syncBrewViewers(b *brewStand, itemsChanged bool) {
	for v := range b.c.viewers {
		if m := v.cur(); m.x != nil && m.x.owner == b.c {
			if itemsChanged {
				v.sendMenu()
			} else {
				v.sendXData()
			}
		}
	}
}

// tickBrewStandEntry は 1 つの醸造台を進めて、変わっていれば保存・画面へ送る。
func (s *Server) tickBrewStandEntry(b *brewStand, col *chunk.Column) {
	s.tickBrewStand(b)
	cur := [5]stack{}
	copy(cur[:], b.items())
	itemsChanged := cur != b.saved
	d := b.data()
	if itemsChanged || d != b.savedData {
		b.saved, b.savedData = cur, d
		s.saveContainer(b.c)
	}
	if len(b.c.viewers) > 0 {
		s.syncBrewViewers(b, itemsChanged)
	}
}
