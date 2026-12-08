package server

import (
	"math"
	mrand "math/rand/v2"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// 敵対モブの世界とのつなぎ(mob.Environment・mob.PlayerCombat)。

var pSetEquipment = vanilla.Packet("play", "clientbound", "set_equipment")

// MonstersBurn は環境属性 gameplay/monsters_burn(day タイムライン: 23460 から 12542 まで真。周期 24000)。
func (w mobWorld) MonstersBurn() bool {
	t := w.s.world.clocks["minecraft:overworld"].ticks % 24000
	return t >= 23460 || t < 12542
}

// CanSeeSky は Level.canSeeSky(WORLD_SURFACE の高さ <= y)。
func (w mobWorld) CanSeeSky(x, y, z int) bool {
	col := w.s.level.Peek(x>>4, z>>4)
	if col == nil {
		return false
	}
	return worldSurfaceY(col, x, z) <= y
}

func (w mobWorld) IsRainingAt(x, y, z int) bool { return w.s.isRainingAt(x, y, z) }

func (w mobWorld) IsBrightOutside() bool { return w.s.world.isBrightOutside() }

// EffectiveDifficulty は DifficultyInstance.getEffectiveDifficulty(滞在時間 inhabitedTime は持っていないので 0 とみなす。要確認)。
func (w mobWorld) EffectiveDifficulty(x, z int) float32 {
	return w.s.effectiveDifficulty()
}

func (s *Server) effectiveDifficulty() float32 {
	d := s.world.difficulty
	if d == 0 {
		return 0
	}
	dayTime := s.world.clocks["minecraft:overworld"].ticks
	f := float32(0.75)
	g := mob.ClampF(float32(dayTime-72000)/1440000.0, 0, 1) * 0.25
	f += g
	moon := [8]float32{1, 0.75, 0.5, 0.25, 0, 0.25, 0.5, 0.75}[(dayTime/24000)%8]
	h := mob.ClampF(moon*0.25, 0, g) // 滞在時間の分(0)に月の明るさの分を足す
	if d == 1 {
		h *= 0.5
	}
	f += h
	return float32(d) * f
}

// specialMultiplier は DifficultyInstance.getSpecialMultiplier。
func specialMultiplier(eff float32) float32 {
	if eff < 2 {
		return 0
	}
	if eff > 4 {
		return 1
	}
	return (eff - 2) / 2
}

// --- PlayerCombat ---

func (k mobSink) AttackPlayer(m *mob.Mob, id int32, damage float32) bool {
	p := k.s.players[id]
	if p == nil || !p.joined {
		return false
	}
	return k.s.mobAttackPlayer(m, p, damage, 0, m.Equip[0])
}

func (k mobSink) Swing(m *mob.Mob) { k.s.animate(m.ID, 0) }

func (k mobSink) IgnitePlayer(m *mob.Mob, id int32, ticks int) {
	if p := k.s.players[id]; p != nil {
		k.s.igniteTarget(projTarget{id: p.eid, p: p}, int32(ticks))
	}
}

func (k mobSink) Explode(m *mob.Mob, radius float32) {
	s := k.s
	s.mh.exMob = true
	s.mh.exSrc = m
	s.explode(m.X, m.Y, m.Z, radius, nil)
	s.mh.exMob = false
	s.mh.exSrc = nil
}

// ShootArrow は AbstractSkeleton.performRangedAttack。
func (k mobSink) ShootArrow(m *mob.Mob, t mob.PlayerInfo, power float32) {
	s := k.s
	diff := float64(s.world.difficulty)
	a := &entity.Arrow{Kind: entity.KindArrow, Owner: m.ID, OwnerUUID: m.UUID, PickupItem: "minecraft:arrow", PickupCount: 1}
	a.X, a.Y, a.Z = m.X, m.Y+float64(float32(m.Dims[2]))-0.10000000149011612, m.Z
	// setBaseDamageFromMob: power × 2 + triangle(difficulty × 0.11, 0.57425)
	a.BaseDamage = float64(power*2.0) + diff*0.11 + 0.57425*(mrand.Float64()-mrand.Float64())
	dx := t.X - m.X
	dy := t.Y + float64(projPlayerHeight(s.players[t.ID]))*0.3333333333333333 - a.Y
	dz := t.Z - m.Z
	d := math.Sqrt(dx*dx + dz*dz)
	s.projShoot(a, dx, dy+d*0.20000000298023224, dz, 1.6, float32(14-s.world.difficulty*4))
	s.spawnArrow(a)
	k.SoundAt(m, "minecraft:entity.skeleton.shoot", 1, 1.0/(mrand.Float32()*0.4+0.8))
}

// sendEquipment は ClientboundSetEquipmentPacket(slots は EquipmentSlot の ordinal の並び)。
func (s *Server) equipmentPacket(m *mob.Mob, slots []int) []byte {
	pk := proto.NewPacket(pSetEquipment)
	pk.VarInt(m.ID)
	for i, sl := range slots {
		b := uint8(sl)
		if i != len(slots)-1 {
			b |= 0x80
		}
		pk.U8(b)
		if name := m.Equip[sl]; name != "" {
			writeStack(pk, stack{id: itemID(name[len("minecraft:"):]), n: 1})
		} else {
			writeStack(pk, stack{})
		}
	}
	return pk.Frame()
}

// sendMobEquipment は見えている人に、変わった装備を送る。
func (s *Server) sendMobEquipment(e *mobEntry) {
	var sl []int
	for i, d := range e.m.EquipDirty {
		if d {
			sl = append(sl, i)
			e.m.EquipDirty[i] = false
		}
	}
	if len(sl) > 0 {
		s.sendToSeen(e, s.equipmentPacket(e.m, sl))
	}
}

// finalizeHostile は Zombie / Skeleton の Mob.finalizeSpawn(装備・子ども・属性の乱数)。
func (s *Server) finalizeHostile(m *mob.Mob, r *rng.Legacy, natural bool) {
	m.Difficulty = s.world.difficulty
	mult := specialMultiplier(s.effectiveDifficulty())
	// Mob.finalizeSpawn: follow_range に random_spawn_bonus(triangle(0, 0.11485))
	m.FollowRangeBonus = 0.11485000000000001 * (r.NextDouble() - r.NextDouble())
	if r.NextFloat() < 0.05 { // 左利き
		f, _ := m.Data.Get(mob.DataMobFlags).(int8)
		m.Data.Set(mob.DataMobFlags, mob.SerByte, f|2)
	}
	switch m.T {
	case mob.Zombie:
		if r.NextFloat() < 0.55*mult { // setCanPickUpLoot
			m.CanPickUpLoot = true
		}
		if r.NextFloat() < 0.05 { // Zombie.getSpawnAsBabyOdds
			m.SetZombieBaby(true)
		}
		// 壊せるドアは既定で無効(setCanBreakDoors の乱数は引く)
		r.NextFloat()
		s.populateArmor(m, r, mult)
		var sword float32 = 0.01
		if s.world.difficulty == 3 {
			sword = 0.05
		}
		if r.NextFloat() < sword { // Zombie.populateDefaultEquipmentSlots
			if r.NextIntN(3) == 0 {
				m.Equip[0] = "minecraft:iron_sword"
			} else {
				m.Equip[0] = "minecraft:iron_shovel"
			}
			m.EquipDirty[0] = true
		}
		// handleAttributes: knockback_resistance += nextDouble × 0.05、follow_range の増減
		m.KnockbackResist = r.NextDouble() * 0.05
		if d := r.NextDouble() * 1.5 * float64(mult); d > 1 {
			m.FollowRangeTotal = d
		}
	case mob.Skeleton:
		s.populateArmor(m, r, mult)
		if r.NextFloat() < 0.55*mult {
			m.CanPickUpLoot = true
		}
		m.ReassessWeaponGoal()
	}
	_ = chunk.MinY
}

func init() {
	mob.ItemArmor = func(name string) (float64, float64) {
		id, ok := vanilla.Registries["minecraft:item"][name]
		if !ok {
			return 0, 0
		}
		return item.Armor(id)
	}
}

// armorMaterials は Mob.getEquipmentForSlot の段(0 から 5)。
var armorMaterials = [6]string{"leather", "copper", "golden", "chainmail", "iron", "diamond"}

// populateArmor は Mob.populateDefaultEquipmentSlots(防具。装備の欄は頭・胸・脚・足の順)。
func (s *Server) populateArmor(m *mob.Mob, r *rng.Legacy, mult float32) {
	if !(r.NextFloat() < 0.15*mult) {
		return
	}
	tier := int(r.NextIntN(3))
	for i := 1; i <= 3; i++ {
		if r.NextFloat() < 0.1087 {
			tier++
		}
	}
	var chance float32 = 0.25
	if s.world.difficulty == 3 {
		chance = 0.1
	}
	first := true
	for _, sl := range [4]struct {
		slot int
		name string
	}{{5, "helmet"}, {4, "chestplate"}, {3, "leggings"}, {2, "boots"}} {
		if !first && r.NextFloat() < chance {
			break
		}
		first = false
		if m.Equip[sl.slot] == "" {
			m.Equip[sl.slot] = "minecraft:" + armorMaterials[tier] + "_" + sl.name
			m.EquipDirty[sl.slot] = true
		}
	}
}
