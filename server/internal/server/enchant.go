package server

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
)

// 防具のエンチャント(slots が armor のもの)のうち、damage_protection と属性の修飾子を持つ 5 種。
// データは server jar の data/minecraft/enchantment/*.json(effects.minecraft:damage_protection と minecraft:attributes)から。

// protEffect は minecraft:damage_protection の 1 項目(effect = add、value = linear)。
type protEffect struct {
	base, perLevel float32
	tag            string // damage_source_properties の tags(expected: true のもの。空なら無し)。expected: false の #bypasses_invulnerability は全部に付く
}

var protEnchants = map[string]protEffect{
	"minecraft:protection":            {1, 1, ""},
	"minecraft:fire_protection":       {2, 2, "is_fire"},
	"minecraft:blast_protection":      {2, 2, "is_explosion"},
	"minecraft:projectile_protection": {2, 2, "is_projectile"},
	"minecraft:feather_falling":       {3, 3, "is_fall"},
}

// attrEnchants は minecraft:attributes の効果(amount = linear、operation)。
var attrEnchants = map[string]struct {
	attr           string
	base, perLevel float64
	op             int8
}{
	"minecraft:blast_protection": {"minecraft:explosion_knockback_resistance", 0.15, 0.15, 0},
	"minecraft:fire_protection":  {"minecraft:burning_time", -0.15, -0.15, 1},
}

// armorEnchants は防具スロットの(エンチャント, レベル)を EnchantmentHelper.runIterationOnEquipment の順(足・脚・胴・頭)で返す。
func (p *Player) armorEnchants() []enchEntry {
	var out []enchEntry
	for _, slot := range armorSlots {
		if st := p.inv[slot]; !st.empty() {
			out = append(out, parseEnch(st.ench)...)
		}
	}
	return out
}

// damageProtection は EnchantmentHelper.getDamageProtection(各エンチャントの modifyDamageProtection の合計)。
func (p *Player) damageProtection(damageType string) float32 {
	var total float32
	if mob.DamageIs("bypasses_invulnerability", damageType) { // 全ての項目の requirements に #bypasses_invulnerability: false がある
		return 0
	}
	for _, e := range p.armorEnchants() {
		ef, ok := protEnchants[e.id]
		if !ok || e.level <= 0 {
			continue
		}
		if ef.tag != "" && !mob.DamageIs(ef.tag, damageType) {
			continue
		}
		total += ef.base + ef.perLevel*float32(e.level-1) // LevelBasedValue.Linear
	}
	return total
}

// enchantMods は防具のエンチャントが付ける属性の修飾子(EnchantmentHelper.forEachModifier。id は enchantment.<名前>)。
func (p *Player) enchantMods(attr string) map[string]modifier {
	var out map[string]modifier
	for _, e := range p.armorEnchants() {
		ef, ok := attrEnchants[e.id]
		if !ok || ef.attr != attr || e.level <= 0 {
			continue
		}
		if out == nil {
			out = map[string]modifier{}
		}
		id := "minecraft:enchantment." + e.id[len("minecraft:"):]
		m := out[id]
		m.amount += ef.base + ef.perLevel*float64(e.level-1)
		m.op = ef.op
		out[id] = m
	}
	return out
}
