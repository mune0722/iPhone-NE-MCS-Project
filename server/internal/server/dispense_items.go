package server

import (
	mrand "math/rand/v2"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// DispenseItemBehavior.bootStrap の登録分のうち、このサーバーに必要な仕組みがあるもの。
// 実装済み: TNT($6)、水・溶岩・粉雪のバケツ($3)、空のバケツ($4)、火打ち石と打ち金(FlintAndSteelDispenseItemBehavior)、
// スポーン卵(SpawnEggItemBehavior)、防具(EquipmentDispenseItemBehavior。プレイヤーだけ)。
// 未実装(仕組みがない): 矢・卵・雪玉・経験値瓶・ポーション・花火・火の玉・風の玉(飛び道具の実体)、アーマースタンド・ボート・トロッコ・
// 魚/オタマジャクシ/アホロートルのバケツ(生き物の実体)、骨粉・シュルカーボックス・くり抜きかぼちゃ/ウィザースケルトンの頭・ガラス瓶・
// 光る石(リスポーンアンカー)・ハニカム・ポーション(泥)・ブラシ・ハサミ(ハチの巣・羊)・チェスト(馬の鞍)。

// dispenseBehavior は DispenserBlock.DISPENSER_REGISTRY の品物ごとの動き。handled=false なら既定の投げ出し。
func (s *Server) dispenseBehavior(d *dispenseCtx, cur *stack) (handled, success bool) {
	fx, fy, fz := d.front()
	name := item.Name(cur.id)
	switch name {
	case "minecraft:tnt":
		if !s.rules.Bool("tnt_explodes") {
			return true, false
		}
		// 前のマスの中心に着火した TNT を出す(sulfur cube への分配は未対応)
		t := s.spawnTnt(float64(fx)+0.5, float64(fy), float64(fz)+0.5, entity.DefaultFuse)
		s.playSound("minecraft:entity.tnt.primed", 4, t.X, t.Y, t.Z, 1, 1)
		cur.n--
		return true, true
	case "minecraft:water_bucket", "minecraft:lava_bucket", "minecraft:powder_snow_bucket":
		// DispenseItemBehavior$3: emptyContents(null, level, pos, null) が真なら空のバケツと入れ替え、偽なら DefaultDispenseItemBehavior.dispense
		if s.emptyBucketContents(name, fx, fy, fz) {
			s.consumeWithRemainder(d, cur, stack{id: item.ID("minecraft:bucket"), n: 1})
			return true, true
		}
		s.defaultDispense(d, cur) // 内側の dispense の音とアニメーションのあと、外側でもう一度鳴る
		return true, true
	case "minecraft:bucket":
		return s.dispenseEmptyBucket(d, cur, fx, fy, fz), true
	case "minecraft:flint_and_steel":
		ok := s.dispenseFlintAndSteel(fx, fy, fz, d.dir)
		if ok { // ItemStack.hurtAndBreak(1, level, null, ...)
			s.damageStackNoPlayer(cur, 1)
		}
		return true, ok
	}
	if strings.HasSuffix(name, "_spawn_egg") {
		return s.dispenseSpawnEgg(d, cur, name, fx, fy, fz)
	}
	if slot := item.EquipSlot(cur.id); slot == "head" || slot == "chest" || slot == "legs" || slot == "feet" {
		// DispenserBlock.getDefaultDispenseMethod: equippable を持つ品物は EquipmentDispenseItemBehavior
		return s.dispenseEquipment(d, cur, slot, fx, fy, fz), true
	}
	return false, false
}

// consumeWithRemainder は DefaultDispenseItemBehavior.consumeWithRemainder:1 つ減らし、空なら余り(remainder)に置き換え、
// 空でなければ余りをディスペンサーに入れる(入らなければ addToInventoryOrDispense が投げ出す)。
func (s *Server) consumeWithRemainder(d *dispenseCtx, cur *stack, remainder stack) {
	cur.n--
	if cur.n <= 0 {
		*cur = remainder
		return
	}
	d.c.items[d.slot] = *cur
	rest := s.dispenserInsertItem(d.c, remainder)
	*cur = d.c.items[d.slot]
	if rest.empty() {
		return
	}
	// addToInventoryOrDispense: 入らなければ DefaultDispenseItemBehavior.spawnItem(level, stack, 6, facing, 位置)+ 既定の音とアニメーション
	fx, fy, fz := float64(d.x)+0.5+0.7*float64(d.step[0]), float64(d.y)+0.5+0.7*float64(d.step[1]), float64(d.z)+0.5+0.7*float64(d.step[2])
	s.dispenseSpawnItem(rest, d.dir, fx, fy, fz)
	mobWorld{s}.LevelEvent(1000, d.x, d.y, d.z, 0)
	mobWorld{s}.LevelEvent(2000, d.x, d.y, d.z, int32(d.dir))
}

// dispenserInsertItem は DispenserBlockEntity.insertItem:前のスロットから、空きか同じ物のところに最大スタックまで入れる。入りきらなかった分を返す。
func (s *Server) dispenserInsertItem(c *container, st stack) stack {
	maxs := min(item.MaxStack(st.id), 64) // getMaxStackSize(stack) = min(コンテナの最大 64, 品物の最大)
	for i := range c.items {
		cur := c.items[i]
		if !cur.empty() && !sameItem(cur, st) {
			continue
		}
		n := min(st.n, maxs-cur.n)
		if cur.empty() {
			n = min(st.n, maxs)
		}
		if n <= 0 {
			continue
		}
		if cur.empty() {
			put := st
			put.n = n
			c.items[i] = put
		} else {
			cur.n += n
			c.items[i] = cur
		}
		st.n -= n
		if st.n <= 0 {
			return stack{}
		}
	}
	return st
}

// damageStackNoPlayer は ItemStack.hurtAndBreak(amount, level, null, ...)(耐久エンチャントなし):壊れたら 1 つ減る。
func (s *Server) damageStackNoPlayer(st *stack, amount int32) {
	max := item.MaxDamage(st.id)
	if st.empty() || max <= 0 || amount <= 0 {
		return
	}
	st.dmg += amount
	if st.dmg < max {
		return
	}
	st.n--
	if st.n <= 0 {
		*st = stack{}
	} else {
		st.dmg = 0
	}
}

// --- バケツ ---

// canBeReplacedByFluid は BlockState.canBeReplaced(fluid)(BlockBehaviour: replaceable か 固体でない。EndPortal・EndGateway は偽)。
func canBeReplacedByFluid(st *blockstate.State) bool {
	if st.Block == "minecraft:end_portal" || st.Block == "minecraft:end_gateway" {
		return false
	}
	return st.Replaceable || !st.Solid
}

// canPlaceLiquid は LiquidBlockContainer.canPlaceLiquid(SimpleWaterloggedBlock は水だけ。バリア・二重のハーフブロックは偽)。
func canPlaceLiquid(st *blockstate.State, water bool) bool {
	if _, ok := st.Props["waterlogged"]; !ok || !water {
		return false
	}
	if st.Block == "minecraft:barrier" || (strings.HasSuffix(st.Block, "_slab") && st.Props["type"] == "double") {
		return false
	}
	return true
}

// emptyBucketContents は BucketItem.emptyContents / SolidBucketItem.emptyContents(user = null, hit = null)。
func (s *Server) emptyBucketContents(bucket string, x, y, z int) bool {
	if y < -64 || y > 319 {
		return false
	}
	old := s.level.Get(x, y, z)
	st := &blockstate.States[old]
	if bucket == "minecraft:powder_snow_bucket" {
		// SolidBucketItem: 空気のときだけ置く(音は placeSound = bucket.empty_powder_snow)
		if !st.Air {
			return false
		}
		id, _ := blockstate.ID("minecraft:powder_snow", nil)
		s.fl.SetBlock(x, y, z, uint16(id))
		s.playSound("minecraft:item.bucket.empty_powder_snow", 4, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 1, 1)
		s.flushFluid()
		return true
	}
	lava := bucket == "minecraft:lava_bucket"
	canBeReplaced := canBeReplacedByFluid(st)
	canPlace := canBeReplaced || canPlaceLiquid(st, !lava)
	if !(st.Air || canPlace) {
		return false
	}
	// (WATER_EVAPORATES はネザー。このサーバーは主世界だけ)
	cx, cy, cz := float64(x)+0.5, float64(y)+0.5, float64(z)+0.5
	if canPlaceLiquid(st, !lava) && !lava {
		s.placeWaterIntoContainer(x, y, z, old)
		s.playBucketEmpty(lava, cx, cy, cz)
		s.flushFluid()
		return true
	}
	if canBeReplaced && !st.Liquid {
		s.destroyBlockWithDrops(x, y, z)
	}
	v := uint16(stWater)
	if lava {
		v = uint16(stLava)
	}
	changed := old != v
	if changed {
		s.fl.SetBlock(x, y, z, v) // setBlock(pos, 液体のブロック, 11)
	}
	if !changed && !(st.Fluid != nil && st.Fluid.Source) {
		return false
	}
	s.playBucketEmpty(lava, cx, cy, cz)
	s.flushFluid()
	return true
}

func (s *Server) playBucketEmpty(lava bool, x, y, z float64) {
	name := "minecraft:item.bucket.empty"
	if lava {
		name = "minecraft:item.bucket.empty_lava"
	}
	s.playSound(name, 4, x, y, z, 1, 1)
}

// destroyBlockWithDrops は Level.destroyBlock(pos, true):壊す粒子 → ドロップ(道具なし)→ 液体を残して置き換え。
func (s *Server) destroyBlockWithDrops(x, y, z int) {
	old := s.level.Get(x, y, z)
	if blockstate.States[old].Air {
		return
	}
	mobWorld{s}.LevelEvent(2001, x, y, z, int32(old))
	if s.rules.Bool("block_drops") {
		s.dropBlockLootNoTool(x, y, z, old)
	}
	if blockstate.States[old].BlockEntity {
		s.removeBlockEntity(x, y, z, true)
	}
	s.fl.Destroy(x, y, z)
}

// placeWaterIntoContainer は LiquidBlockContainer.placeLiquid(水):水を含む状態にして水を予約する。ろうそく・焚き火は火を消す。
func (s *Server) placeWaterIntoContainer(x, y, z int, old uint16) {
	st := &blockstate.States[old]
	if st.Props["waterlogged"] == "true" {
		return
	}
	cx, cy, cz := float64(x)+0.5, float64(y)+0.5, float64(z)+0.5
	set := func(props ...string) {
		id := int32(old)
		for i := 0; i < len(props); i += 2 {
			id, _ = blockstate.With(id, props[i], props[i+1])
		}
		s.fl.SetBlock(x, y, z, uint16(id))
	}
	switch {
	case strings.HasSuffix(st.Block, "campfire"):
		if st.Props["lit"] == "true" {
			s.playSound("minecraft:entity.generic.extinguish_fire", 4, cx, cy, cz, 1, 1)
		}
		set("waterlogged", "true", "lit", "false")
	case strings.HasSuffix(st.Block, "candle"):
		if st.Props["lit"] == "true" {
			set("waterlogged", "true", "lit", "false")
			s.playSound("minecraft:block.candle.extinguish", 4, cx, cy, cz, 1, 1)
		} else {
			set("waterlogged", "true")
		}
	case st.Block == "minecraft:dried_ghast":
		set("waterlogged", "true")
		s.playSound("minecraft:block.dried_ghast.place_in_water", 4, cx, cy, cz, 1, 1)
	default:
		set("waterlogged", "true")
	}
	s.fl.ScheduleWaterTick(x, y, z)
}

// dispenseEmptyBucket は DispenseItemBehavior$4:前が BucketPickup なら汲んで、汲んだバケツと入れ替える。汲めなければ既定の execute(投げ出し)。
func (s *Server) dispenseEmptyBucket(d *dispenseCtx, cur *stack, x, y, z int) bool {
	old := s.level.Get(x, y, z)
	st := &blockstate.States[old]
	var got string
	switch {
	case st.Block == "minecraft:water" || st.Block == "minecraft:lava": // LiquidBlock.pickupBlock: level 0 の水源だけ
		if st.Props["level"] == "0" {
			s.fl.SetBlock(x, y, z, 0)
			got = "minecraft:" + strings.TrimPrefix(st.Block, "minecraft:") + "_bucket"
		}
	case st.Block == "minecraft:bubble_column": // BubbleColumnBlock.pickupBlock: 空気にして水のバケツ
		s.fl.SetBlock(x, y, z, 0)
		got = "minecraft:water_bucket"
	case st.Block == "minecraft:powder_snow": // PowderSnowBlock.pickupBlock
		s.fl.SetBlock(x, y, z, 0)
		mobWorld{s}.LevelEvent(2001, x, y, z, int32(old))
		got = "minecraft:powder_snow_bucket"
	case st.Props["waterlogged"] == "true": // SimpleWaterloggedBlock.pickupBlock
		id, _ := blockstate.With(int32(old), "waterlogged", "false")
		s.fl.SetBlock(x, y, z, uint16(id))
		if !s.fl.CanSurviveAt(x, y, z, uint16(id)) {
			s.destroyBlockWithDrops(x, y, z)
		}
		got = "minecraft:water_bucket"
	}
	s.flushFluid()
	if got == "" {
		s.defaultExecute(d, cur)
		return true
	}
	s.consumeWithRemainder(d, cur, stack{id: item.ID(got), n: 1})
	return true
}

// --- 火打ち石と打ち金 ---

// dispenseFlintAndSteel は FlintAndSteelDispenseItemBehavior.execute の中身(成功なら真)。
func (s *Server) dispenseFlintAndSteel(x, y, z, dir int) bool {
	old := s.level.Get(x, y, z)
	st := &blockstate.States[old]
	switch {
	case st.Air: // BaseFireBlock.canBePlacedAt: 空気で、火が置けて生きていられる(ネザーポータルの枠は未対応)
		fire := s.fl.FireStateAt(x, y, z)
		if s.fl.CanSurviveAt(x, y, z, fire) {
			s.fl.SetBlock(x, y, z, fire)
			s.flushFluid()
			return true
		}
		return false
	case (strings.HasSuffix(st.Block, "campfire") && st.Props["waterlogged"] == "false" && st.Props["lit"] == "false") ||
		(strings.HasSuffix(st.Block, "candle") && st.Props["lit"] == "false" && st.Props["waterlogged"] == "false") ||
		(strings.HasSuffix(st.Block, "_candle_cake") && st.Props["lit"] == "false") || st.Block == "minecraft:candle_cake":
		id, _ := blockstate.With(int32(old), "lit", "true")
		s.fl.SetBlock(x, y, z, uint16(id))
		s.flushFluid()
		return true
	case st.Block == "minecraft:tnt":
		if !s.rules.Bool("tnt_explodes") { // TntBlock.prime が偽
			return false
		}
		s.primeTnt(x, y, z)
		s.fl.Destroy(x, y, z) // removeBlock(pos, false)
		s.flushFluid()
		return true
	}
	return false
}

// --- スポーン卵 ---

// dispenseSpawnEgg は SpawnEggItemBehavior.execute → EntityType.spawn(level, stack, null, pos, DISPENSER, 向きが上でない, false)。
func (s *Server) dispenseSpawnEgg(d *dispenseCtx, cur *stack, name string, x, y, z int) (handled, ok bool) {
	t := mob.Types["minecraft:"+strings.TrimSuffix(strings.TrimPrefix(name, "minecraft:"), "_spawn_egg")]
	if t == nil {
		return false, false // この種類の実体がない(既定の投げ出し)
	}
	yOffset := d.dir != 1 // Direction.UP は 1
	m := s.newMob(t, float64(x)+0.5, float64(y), float64(z)+0.5, 0, 0)
	off := 0.0
	if yOffset {
		m.SetPos(float64(x)+0.5, float64(y+1), float64(z)+0.5)
		off = s.spawnYOffset(m.Box(), x, y, z)
	}
	yaw := mob.WrapDegrees(mrand.Float32() * 360)
	m.SetPos(float64(x)+0.5, float64(y)+off, float64(z)+0.5)
	m.SetYawPitch(yaw, 0)
	m.OldX, m.OldY, m.OldZ = m.X, m.Y, m.Z
	m.YHeadRot, m.YBodyRot = yaw, yaw
	s.finalizeMob(m, rng.NewLegacy(mrand.Int64()), nil)
	s.registerMob(m)
	m.PlayAmbientSound()
	cur.n--
	return true, true
}

// spawnYOffset は EntityType.getYOffset(level, pos, false, box) = 1.0 + Shapes.collide(Y, box, 前のマスの当たり判定, -1.0)。
func (s *Server) spawnYOffset(box mob.AABB, x, y, z int) float64 {
	dy := -1.0
	for _, bx := range blockstate.States[s.level.Get(x, y, z)].Collision {
		lo := [3]float64{bx[0] + float64(x), bx[1] + float64(y), bx[2] + float64(z)}
		hi := [3]float64{bx[3] + float64(x), bx[4] + float64(y), bx[5] + float64(z)}
		if box.MaxX-lo[0] <= 1.0e-7 || hi[0]-box.MinX <= 1.0e-7 || box.MaxZ-lo[2] <= 1.0e-7 || hi[2]-box.MinZ <= 1.0e-7 {
			continue // 水平に重ならない
		}
		if d := hi[1] - box.MinY; d <= 1.0e-7 && d > dy {
			dy = d
		}
	}
	return 1.0 + dy
}

// --- 防具 ---

// dispenseEquipment は EquipmentDispenseItemBehavior.dispenseEquipment(前のマスにいる、その部位が空の生き物に着せる。プレイヤーだけ)。
func (s *Server) dispenseEquipment(d *dispenseCtx, cur *stack, slot string, x, y, z int) bool {
	idx := map[string]int{"head": 5, "chest": 6, "legs": 7, "feet": 8}[slot]
	for _, p := range s.players {
		if !p.joined || p.gamemode == 3 || p.sv.dead {
			continue
		}
		h := 1.8
		if p.sneak {
			h = 1.5
		}
		if p.x+0.3 <= float64(x) || p.x-0.3 >= float64(x+1) || p.y+h <= float64(y) || p.y >= float64(y+1) || p.z+0.3 <= float64(z) || p.z-0.3 >= float64(z+1) {
			continue
		}
		if !p.inv[idx].empty() { // canEquipWithDispenser: その部位が空
			continue
		}
		one := *cur
		one.n = 1
		p.inv[idx] = one
		cur.n--
		p.sendInventory()
		return true
	}
	s.defaultExecute(d, cur) // 誰にも着せられなければ DefaultDispenseItemBehavior.execute
	return true
}
