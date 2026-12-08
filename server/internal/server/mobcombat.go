package server

import (
	"crypto/rand"
	mrand "math/rand/v2"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/loot"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// mobDied は LivingEntity.dropAllDeathLoot:ルートテーブル(shouldDropLoot: 子どもは落とさない)→ 装備(動物はなし)→ 経験値の順。
func (s *Server) mobDied(m *mob.Mob, src mob.DamageSource) {
	playerKilled := m.LastHurtByPlayerTime > 0
	monster := m.T.Cat == mob.CatMonster
	if monster || !m.IsBaby() { // shouldDropLoot(ゲームルール mob_drops は既定の true)
		s.dropMobLoot(m, src, playerKilled)
	}
	// dropExperience: プレイヤーに倒され、子どもでないとき Animal.getBaseExperienceReward = 1 + nextInt(3)
	s.dropMobEquipment(m, src, playerKilled)
	if monster {
		if playerKilled {
			// Mob.getExperienceReward: 基本値(Zombie の子どもは × 2.5)+ 装備の欄ごとに 1 + nextInt(3)
			xp := m.T.XP
			if m.T == mob.Zombie && m.IsBaby() {
				xp = int(float64(xp) * 2.5)
			}
			for i := range m.Equip {
				if m.Equip[i] != "" {
					xp += 1 + int(m.R.NextIntN(3))
				}
			}
			s.awardExperience(m.X, m.Y, m.Z, xp)
		}
		return
	}
	if playerKilled && !m.IsBaby() {
		s.awardExperience(m.X, m.Y, m.Z, 1+int(m.R.NextIntN(3)))
	}
}

// dropMobLoot は dropFromLootTable(テーブルは種類の既定、乱数は random_sequence の名前付きの乱数列)。
func (s *Server) dropMobLoot(m *mob.Mob, src mob.DamageSource, playerKilled bool) {
	name := "minecraft:entities/" + strings.TrimPrefix(m.T.Name, "minecraft:")
	if !loot.HasEntityTable(name) {
		return
	}
	ec := &loot.EntityCtx{
		HasAttacker: src.Direct != 0, SmeltsLoot: src.SmeltsLoot, PlayerKilled: playerKilled && m.LastHurtByPlayer != 0,
		Looting: src.Looting,
		Smelt: func(it string) (string, bool) { // furnace_smelt: かまどのレシピ
			id, ok := vanilla.Registries["minecraft:item"][it]
			if !ok {
				return "", false
			}
			r := item.CookingRecipe("minecraft:furnace", id)
			if r == nil {
				return "", false
			}
			return itemNames[r.Result], true
		},
	}
	ec.OnFire = m.IsOnFire()
	ec.IsSheep = m.T == mob.Sheep
	if ec.IsSheep {
		ec.SheepColor, ec.Sheared = mob.SheepState(m)
	}
	drops, err := loot.EntityDrops(name, s.lootSeq.Get(name), ec)
	if err != nil {
		s.Logs.Err("モブのドロップの計算に失敗: %v", err)
		return
	}
	for _, d := range drops {
		s.spawnItemAt(m.X, m.Y, m.Z, d)
	}
}

// spawnItemAt は Entity.spawnAtLocation(level, stack, 0):その位置にアイテム実体を出す。
func (s *Server) spawnItemAt(x, y, z float64, st loot.Stack) {
	id, ok := vanilla.Registries["minecraft:item"][st.Item]
	if !ok || st.Count <= 0 {
		return
	}
	it := &entity.Item{
		ID: s.nextEID, X: x, Y: y, Z: z,
		VX: mrand.Float64()*0.2 - 0.1, VY: 0.2, VZ: mrand.Float64()*0.2 - 0.1,
		Stack:       entity.Stack{Item: st.Item, Count: st.Count},
		PickupDelay: entity.DefaultPickupDelay,
		MaxStack:    int(command.MaxStack(id)),
	}
	rand.Read(it.UUID[:])
	s.nextEID++
	s.items[it.ID] = it
	s.broadcastJoined(s.itemSpawnPackets(it)...)
}

// dropMobEquipment は Mob.dropCustomDeathLoot(装備の欄ごとに既定 0.085。プレイヤーに倒されたときだけ。略奪で 0.01 × レベル増える)。
// 耐久のある道具の傷み(乱数)は、装備に耐久値をまだ持たないので省く。
func (s *Server) dropMobEquipment(m *mob.Mob, src mob.DamageSource, playerKilled bool) {
	if !playerKilled {
		return
	}
	for sl := range m.Equip {
		if m.Equip[sl] == "" {
			continue
		}
		chance := float32(0.085)
		if src.Looting > 0 {
			chance += float32(src.Looting) * 0.01
		}
		if m.R.NextFloat() < chance {
			s.spawnItemAt(m.X, m.Y, m.Z, loot.Stack{Item: m.Equip[sl], Count: 1})
			m.Equip[sl] = ""
			m.EquipDirty[sl] = true
		}
	}
}
