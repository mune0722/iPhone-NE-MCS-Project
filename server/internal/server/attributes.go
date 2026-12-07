package server

import (
	"sort"
	"strings"
)

// プレイヤーがもつ属性(LivingEntity.createLivingAttributes と Player.createAttributes を javap で確認)。
var playerAttrs = map[string]bool{}

// 既定値が属性の定義と違うもの(Player.createAttributes)。
var playerAttrDefault = map[string]float64{
	"minecraft:attack_damage": 1, "minecraft:movement_speed": 0.10000000149011612,
	"minecraft:waypoint_transmit_range": 6.0e7, "minecraft:waypoint_receive_range": 6.0e7,
}

func init() {
	for _, n := range []string{"max_health", "knockback_resistance", "movement_speed", "armor", "armor_toughness",
		"max_absorption", "step_height", "scale", "gravity", "safe_fall_distance", "fall_damage_multiplier",
		"jump_strength", "entity_interaction_range", "oxygen_bonus", "burning_time", "explosion_knockback_resistance",
		"water_movement_efficiency", "movement_efficiency", "attack_knockback", "camera_distance",
		"waypoint_transmit_range", "bounciness", "air_drag_modifier", "friction_modifier", "name_tag_distance",
		"below_name_distance", "attack_damage", "attack_speed", "luck", "block_interaction_range", "block_break_speed",
		"submerged_mining_speed", "sneaking_speed", "mining_efficiency", "sweeping_damage_ratio", "waypoint_receive_range"} {
		playerAttrs["minecraft:"+n] = true
	}
}

func attrDefault(name string) float64 {
	if v, ok := playerAttrDefault[name]; ok {
		return v
	}
	return attrDefs[name].def
}

// attrBaseValue は属性の基本値(/attribute base set で変えていればそれ)。
func (p *Player) attrBaseValue(name string) float64 {
	if v, ok := p.sv.attrBases[name]; ok {
		return v
	}
	return attrDefault(name)
}

// attrChanged は属性が変わったあとの反映(同期・体力と衝撃吸収の上限)。
func (p *Player) attrChanged(name string) {
	p.sendAttributes(name)
	if name == "minecraft:max_health" && p.sv.health > p.maxHealth() {
		p.sv.health = p.maxHealth()
		p.sendHealth()
	}
	if name == "minecraft:max_absorption" {
		p.setAbsorption(p.sv.absorption)
	}
}

// --- command.Attributable ---

func (c cmdPlayer) HasAttribute(name string) bool { return playerAttrs[name] }
func (c cmdPlayer) AttrValue(name string) float64 { return c.p.attrValue(name) }
func (c cmdPlayer) AttrBase(name string) float64  { return c.p.attrBaseValue(name) }
func (c cmdPlayer) AttrHasModifier(name, id string) bool {
	_, ok := c.p.sv.attrs[name][id]
	return ok
}
func (c cmdPlayer) AttrModifierValue(name, id string) float64 { return c.p.sv.attrs[name][id].amount }

func (c cmdPlayer) SetAttrBase(name string, v float64) {
	if c.p.sv.attrBases == nil {
		c.p.sv.attrBases = map[string]float64{}
	}
	c.p.sv.attrBases[name] = v
	c.p.attrChanged(name)
}

func (c cmdPlayer) ResetAttrBase(name string) {
	delete(c.p.sv.attrBases, name)
	c.p.attrChanged(name)
}

func (c cmdPlayer) AddAttrModifier(name, id string, amount float64, op int) {
	if c.p.sv.attrs == nil {
		c.p.sv.attrs = map[string]map[string]modifier{}
	}
	if c.p.sv.attrs[name] == nil {
		c.p.sv.attrs[name] = map[string]modifier{}
	}
	c.p.sv.attrs[name][id] = modifier{amount, int8(op)}
	c.p.attrChanged(name)
}

func (c cmdPlayer) RemoveAttrModifier(name, id string) bool {
	if _, ok := c.p.sv.attrs[name][id]; !ok {
		return false
	}
	delete(c.p.sv.attrs[name], id)
	c.p.attrChanged(name)
	return true
}

var attrOpNames = [...]string{"add_value", "add_multiplied_base", "add_multiplied_total"}

// attributesNBT は Player の attributes(AttributeMap.save: id, base, modifiers)。
// 基本値を変えたものと、コマンドで付けた修飾子だけを書く(効果由来の修飾子は active_effects から付け直す)。
func attributesNBT(sv *survival) []any {
	names := map[string]bool{}
	for n := range sv.attrBases {
		names[n] = true
	}
	for n, m := range sv.attrs {
		for id := range m {
			if !strings.HasPrefix(id, "minecraft:effect.") {
				names[n] = true
			}
		}
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	var out []any
	for _, n := range sorted {
		base := attrDefault(n)
		if v, ok := sv.attrBases[n]; ok {
			base = v
		}
		mods := []any{}
		ids := make([]string, 0)
		for id := range sv.attrs[n] {
			if !strings.HasPrefix(id, "minecraft:effect.") {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			m := sv.attrs[n][id]
			mods = append(mods, map[string]any{"id": id, "amount": m.amount, "operation": attrOpNames[m.op]})
		}
		e := map[string]any{"id": n, "base": base}
		if len(mods) > 0 {
			e["modifiers"] = mods
		}
		out = append(out, e)
	}
	return out
}

func loadAttributesNBT(sv *survival, v any) {
	list, _ := v.([]any)
	for _, e := range list {
		m, _ := e.(map[string]any)
		n, _ := m["id"].(string)
		if !playerAttrs[n] {
			continue
		}
		if b, ok := m["base"].(float64); ok && b != attrDefault(n) {
			if sv.attrBases == nil {
				sv.attrBases = map[string]float64{}
			}
			sv.attrBases[n] = b
		}
		for _, x := range listOf(m["modifiers"]) {
			mm, _ := x.(map[string]any)
			id, _ := mm["id"].(string)
			amt, _ := mm["amount"].(float64)
			opName, _ := mm["operation"].(string)
			for op, name := range attrOpNames {
				if name == opName && id != "" {
					if sv.attrs == nil {
						sv.attrs = map[string]map[string]modifier{}
					}
					if sv.attrs[n] == nil {
						sv.attrs[n] = map[string]modifier{}
					}
					sv.attrs[n][id] = modifier{amt, int8(op)}
				}
			}
		}
	}
}
