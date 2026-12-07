package server

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
)

// hurtAndBreak は ItemStack.hurtAndBreak(耐久エンチャントは未対応)。壊れたら true。
func (s *Server) hurtAndBreak(p *Player, slot int, amount int32) bool {
	st := &p.inv[slot]
	max := item.MaxDamage(st.id)
	if st.empty() || max <= 0 || amount <= 0 || p.gamemode == 1 { // isDamageableItem・無限の素材
		return false
	}
	st.dmg += amount
	if st.dmg < max {
		return false
	}
	// 壊れた: 1 つ減らし、壊れる音と演出(entityEventForEquipmentBreak: 主手 47、もう片方の手 48)
	ev := proto.NewPacket(pEntityEvent)
	ev.I32(p.eid)
	switch slot { // entityEventForEquipmentBreak
	case 45:
		ev.I8(48)
	case 5:
		ev.I8(49)
	case 6:
		ev.I8(50)
	case 7:
		ev.I8(51)
	case 8:
		ev.I8(52)
	default:
		ev.I8(47)
	}
	s.broadcastJoined(ev.Frame())
	st.n--
	if st.n <= 0 {
		*st = stack{}
	} else {
		st.dmg = 0
	}
	return true
}

// mineBlock は Item.mineBlock(minecraft:tool:壊すのに時間のかかるブロックなら damage_per_block だけ減る)。
func (s *Server) mineBlock(p *Player, old uint16) {
	slot := 36 + p.held
	st := p.inv[slot]
	if st.empty() || blockstate.States[old].Hardness == 0 {
		return
	}
	if n := item.DamagePerBlock(st.id); n > 0 {
		s.hurtAndBreak(p, slot, n)
		p.sendInventory()
	}
}

// bypassesArmor は #minecraft:bypasses_armor。
var bypassesArmor = map[string]bool{
	"minecraft:on_fire": true, "minecraft:in_wall": true, "minecraft:cramming": true, "minecraft:drown": true,
	"minecraft:fly_into_wall": true, "minecraft:generic": true, "minecraft:wither": true, "minecraft:dragon_breath": true,
	"minecraft:starve": true, "minecraft:fall": true, "minecraft:ender_pearl": true, "minecraft:freeze": true,
	"minecraft:stalagmite": true, "minecraft:magic": true, "minecraft:indirect_magic": true, "minecraft:out_of_world": true,
	"minecraft:generic_kill": true, "minecraft:sonic_boom": true, "minecraft:outside_border": true,
}

// 防具のスロット(足・脚・胴・頭の順。Player.hurtArmor が渡す順)
var armorSlots = []int{8, 7, 6, 5}

// damageAfterArmor は getDamageAfterArmorAbsorb:防具を傷め(doHurtEquipment)、CombatRules.getDamageAfterAbsorb で減らす。
// 防具の効き目を変えるエンチャント(modifyArmorEffectiveness)は未対応。
func (s *Server) damageAfterArmor(p *Player, damageType string, amount float32) float32 {
	if bypassesArmor[damageType] {
		return amount
	}
	// doHurtEquipment
	if amount > 0 {
		n := int32(max(amount/4, 1))
		for _, slot := range armorSlots {
			st := p.inv[slot]
			if st.empty() || item.EquipSlot(st.id) == "" {
				continue
			}
			if r := item.DamageResistant(st.id); r == "#minecraft:is_fire" && damageTypes[damageType].fire { // canBeHurtBy
				continue
			}
			s.hurtAndBreak(p, slot, n)
		}
		p.sendInventory()
	}
	var armor, tough float64
	for _, slot := range armorSlots {
		if st := p.inv[slot]; !st.empty() {
			a, t := item.Armor(st.id)
			armor += a
			tough += t
		}
	}
	armorValue := float32(int32(min(armor, 30))) // getArmorValue: (int) floor、属性の上限 30
	t := float32(min(tough, 20))
	f := 2 + t/4
	f1 := min(max(armorValue-amount/f, armorValue*0.2), 20)
	return amount * (1 - f1/25)
}

// hurtHelmet は Player.hurtHelmet = doHurtEquipment(source, amount, HEAD):防具として傷む(耐火なら火では傷まない)。
func (s *Server) hurtHelmet(p *Player, damageType string, amount float32) {
	st := p.inv[5]
	if st.empty() || item.EquipSlot(st.id) == "" || amount <= 0 {
		return
	}
	if r := item.DamageResistant(st.id); r == "#minecraft:is_fire" && damageTypes[damageType].fire {
		return
	}
	s.hurtAndBreak(p, 5, int32(max(amount/4, 1)))
	p.sendInventory()
}
