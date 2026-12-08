package server

import (
	"encoding/json"
	"math"
	mrand "math/rand/v2"
	"sort"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// 状態効果(MobEffectInstance)と、効果が変える属性(AttributeInstance の修飾子)。
// 効果ごとの値は tools/effect-oracle(MobEffect.createModifiers・Player.createAttributes)で確認したもの。
// 未対応: 効果のパーティクル(エンティティデータ 10・11)、浮遊・低速落下・暗闇など移動はクライアント任せのもの以外の細部、
// 不吉な予感などの襲撃系。

var (
	pUpdateMobEffect = vanilla.Packet("play", "clientbound", "update_mob_effect")
	pRemoveMobEffect = vanilla.Packet("play", "clientbound", "remove_mob_effect")
	pUpdateAttrs     = vanilla.Packet("play", "clientbound", "update_attributes")
	effectIDs        = vanilla.Registries["minecraft:mob_effect"]
	attributeIDs     = vanilla.Registries["minecraft:attribute"]
)

type effect struct {
	id       string
	amp      int32
	dur      int32 // -1 で無限
	ambient  bool
	visible  bool
	showIcon bool
	hidden   *effect
}

func (e *effect) infinite() bool { return e.dur == -1 }

// shorterThan は isShorterDurationThan。
func (e *effect) shorterThan(o *effect) bool {
	return !e.infinite() && (e.dur < o.dur || o.infinite())
}

func (e *effect) clone() *effect {
	c := *e
	if e.hidden != nil {
		c.hidden = e.hidden.clone()
	}
	return &c
}

// update は MobEffectInstance.update(強いものは置き換え、弱くて長いものは隠れた効果として持つ)。
func (e *effect) update(o *effect) bool {
	changed := false
	if o.amp > e.amp {
		if o.shorterThan(e) {
			old := e.hidden
			e.hidden = e.clone()
			e.hidden.hidden = old
		}
		e.amp, e.dur = o.amp, o.dur
		changed = true
	} else if e.shorterThan(o) {
		if o.amp == e.amp {
			e.dur = o.dur
			changed = true
		} else if e.hidden == nil {
			e.hidden = o.clone()
		} else {
			e.hidden.update(o)
		}
	}
	if !o.ambient && e.ambient || changed {
		e.ambient = o.ambient
		changed = true
	}
	if o.visible != e.visible {
		e.visible = o.visible
		changed = true
	}
	if o.showIcon != e.showIcon {
		e.showIcon = o.showIcon
		changed = true
	}
	return changed
}

func (e *effect) tickDown() {
	if e.hidden != nil {
		e.hidden.tickDown()
	}
	if !e.infinite() && e.dur != 0 {
		e.dur--
	}
}

// 効果が付ける属性の修飾子(量は 基本値 ×(強さ + 1))
type attrMod struct {
	attr string
	base float64
	op   int8 // 0 ADD_VALUE、1 ADD_MULTIPLIED_BASE、2 ADD_MULTIPLIED_TOTAL
}

var effectMods = map[string]attrMod{
	"minecraft:speed":          {"minecraft:movement_speed", 0.20000000298023224, 2},
	"minecraft:slowness":       {"minecraft:movement_speed", -0.15000000596046448, 2},
	"minecraft:haste":          {"minecraft:attack_speed", 0.10000000149011612, 2},
	"minecraft:mining_fatigue": {"minecraft:attack_speed", -0.10000000149011612, 2},
	"minecraft:strength":       {"minecraft:attack_damage", 3, 0},
	"minecraft:jump_boost":     {"minecraft:safe_fall_distance", 1, 0},
	"minecraft:invisibility":   {"minecraft:waypoint_transmit_range", -1, 2},
	"minecraft:weakness":       {"minecraft:attack_damage", -4, 0},
	"minecraft:health_boost":   {"minecraft:max_health", 4, 0},
	"minecraft:absorption":     {"minecraft:max_absorption", 4, 0},
	"minecraft:luck":           {"minecraft:luck", 1, 0},
	"minecraft:unluck":         {"minecraft:luck", -1, 0},
}

// プレイヤーの属性の基本値(Player.createAttributes)と、クライアントに送るか(isClientSyncable)
var attrBase = map[string]struct {
	base float64
	sync bool
}{
	"minecraft:movement_speed": {0.10000000149011612, true}, "minecraft:attack_speed": {4, true}, "minecraft:attack_damage": {1, false},
	"minecraft:safe_fall_distance": {3, true}, "minecraft:waypoint_transmit_range": {6.0e7, false}, "minecraft:max_health": {20, true},
	"minecraft:max_absorption": {0, true}, "minecraft:luck": {0, true}, "minecraft:fall_damage_multiplier": {1, true},
}

type modifier struct {
	amount float64
	op     int8
}

// attrValue は AttributeInstance.calculateValue(加算 → 基本値の倍率 → 全体の倍率、属性の範囲で切る範囲は未対応)。
func (p *Player) attrValue(name string) float64 {
	v := p.attrBaseValue(name)
	mods := p.sv.attrs[name]
	if name == "minecraft:explosion_knockback_resistance" || name == "minecraft:burning_time" { // 防具のエンチャントの修飾子
		if em := p.enchantMods(name); len(em) > 0 {
			merged := make(map[string]modifier, len(mods)+len(em))
			for k, v := range mods {
				merged[k] = v
			}
			for k, v := range em {
				merged[k] = v
			}
			mods = merged
		}
	}
	ids := make([]string, 0, len(mods))
	for id := range mods {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if m := mods[id]; m.op == 0 {
			v += m.amount
		}
	}
	d := v
	for _, id := range ids {
		if m := mods[id]; m.op == 1 {
			d += v * m.amount
		}
	}
	for _, id := range ids {
		if m := mods[id]; m.op == 2 {
			d *= 1 + m.amount
		}
	}
	if def, ok := attrDefs[name]; ok { // Attribute.sanitizeValue(範囲で切る)
		d = math.Max(def.min, math.Min(def.max, d))
	}
	return d
}

func (p *Player) maxHealth() float32 { return float32(p.attrValue("minecraft:max_health")) }

// sendAttributes は ClientboundUpdateAttributesPacket(同期する属性だけ)。
func (p *Player) sendAttributes(names ...string) {
	pk := proto.NewPacket(pUpdateAttrs)
	pk.VarInt(p.eid)
	var list []string
	for _, n := range names {
		if attrDefs[n].sync {
			list = append(list, n)
		}
	}
	if len(list) == 0 {
		return
	}
	pk.VarInt(int32(len(list)))
	for _, n := range list {
		pk.VarInt(attributeIDs[n])
		pk.F64(p.attrBaseValue(n))
		mods := p.sv.attrs[n]
		pk.VarInt(int32(len(mods)))
		for id, m := range mods {
			pk.String(id)
			pk.F64(m.amount)
			pk.I8(m.op)
		}
	}
	p.send(pk.Frame())
}

func (p *Player) setEffectModifier(e *effect, on bool) {
	if m, ok := effectMods[e.id]; ok {
		p.modifyEffectAttr(e, on)
		p.sendAttributes(m.attr)
	}
}

// modifyEffectAttr は送らずに修飾子だけ付け外しする。
func (p *Player) modifyEffectAttr(e *effect, on bool) {
	m, ok := effectMods[e.id]
	if !ok {
		return
	}
	if p.sv.attrs == nil {
		p.sv.attrs = map[string]map[string]modifier{}
	}
	if p.sv.attrs[m.attr] == nil {
		p.sv.attrs[m.attr] = map[string]modifier{}
	}
	id := "minecraft:effect." + e.id[len("minecraft:"):]
	if e.id == "minecraft:invisibility" {
		id = "minecraft:effect.waypoint_transmit_range_hide"
	}
	if on {
		p.sv.attrs[m.attr][id] = modifier{m.base * float64(e.amp+1), m.op}
	} else {
		delete(p.sv.attrs[m.attr], id)
	}
	if m.attr == "minecraft:max_health" && p.sv.health > p.maxHealth() {
		p.sv.health = p.maxHealth()
	}
	if m.attr == "minecraft:max_absorption" {
		p.setAbsorption(p.sv.absorption) // 上限で切る
	}
}

func (p *Player) setAbsorption(v float32) {
	p.sv.absorption = float32(math.Max(0, math.Min(float64(v), p.attrValue("minecraft:max_absorption"))))
}

func (p *Player) sendEffect(e *effect) {
	pk := proto.NewPacket(pUpdateMobEffect)
	pk.VarInt(p.eid)
	pk.VarInt(effectIDs[e.id])
	pk.VarInt(e.amp)
	pk.VarInt(e.dur)
	var f int8
	if e.ambient {
		f |= 1
	}
	if e.visible {
		f |= 2
	}
	if e.showIcon {
		f |= 4
	}
	f |= 8 // blend(参加時以外も ClientboundUpdateMobEffectPacket(…, true))
	pk.I8(f)
	p.send(pk.Frame())
}

// addEffect は LivingEntity.addEffect。
func (s *Server) addEffect(p *Player, e *effect) bool {
	if p.sv.effects == nil {
		p.sv.effects = map[string]*effect{}
	}
	old := p.sv.effects[e.id]
	if old == nil {
		p.sv.effects[e.id] = e
		p.setEffectModifier(e, true) // onEffectAdded
		p.sendEffect(e)
		if e.id == "minecraft:absorption" { // AbsorptionMobEffect.onEffectStarted
			p.setAbsorption(max(p.sv.absorption, float32(4*(1+e.amp))))
		}
		return true
	}
	if old.update(e) {
		p.setEffectModifier(old, false) // onEffectUpdated
		p.setEffectModifier(old, true)
		p.sendEffect(old)
		if e.id == "minecraft:absorption" {
			p.setAbsorption(max(p.sv.absorption, float32(4*(1+old.amp))))
		}
		return true
	}
	return false
}

func (s *Server) removeEffect(p *Player, id string) bool {
	e := p.sv.effects[id]
	if e == nil {
		return false
	}
	delete(p.sv.effects, id)
	p.setEffectModifier(e, false)
	pk := proto.NewPacket(pRemoveMobEffect)
	pk.VarInt(p.eid)
	pk.VarInt(effectIDs[id])
	p.send(pk.Frame())
	return true
}

func (s *Server) clearEffects(p *Player) bool {
	ids := make([]string, 0, len(p.sv.effects))
	for id := range p.sv.effects {
		ids = append(ids, id)
	}
	for _, id := range ids {
		s.removeEffect(p, id)
	}
	return len(ids) > 0
}

func (p *Player) hasEffect(id string) bool { return p.sv.effects[id] != nil }

var effectInstant = map[string]bool{"minecraft:instant_health": true, "minecraft:instant_damage": true, "minecraft:saturation": true}

// shouldApply は MobEffect.shouldApplyEffectTickThisTick。
func shouldApply(id string, dur, amp int32) bool {
	interval := func(base int32) bool {
		i := base >> amp
		if i > 0 {
			return dur%i == 0
		}
		return true
	}
	switch id {
	case "minecraft:regeneration":
		return interval(50)
	case "minecraft:poison":
		return interval(25)
	case "minecraft:wither":
		return interval(40)
	case "minecraft:hunger", "minecraft:absorption":
		return true
	}
	return effectInstant[id] && dur >= 1 // InstantenousMobEffect
}

// applyEffectTick は各効果の applyEffectTick(false を返すと効果が消える)。
func (s *Server) applyEffectTick(p *Player, id string, amp int32) bool {
	switch id {
	case "minecraft:regeneration":
		if p.sv.health < p.maxHealth() {
			p.heal(1)
		}
	case "minecraft:poison":
		if p.sv.health > 1 {
			s.hurt(p, "minecraft:magic", 1)
		}
	case "minecraft:wither":
		s.hurt(p, "minecraft:wither", 1)
	case "minecraft:hunger":
		p.addExhaustion(0.005 * float32(amp+1))
	case "minecraft:saturation":
		p.eat(amp+1, 1)
	case "minecraft:instant_health":
		p.heal(float32(max(int32(4)<<amp, 0)))
	case "minecraft:instant_damage":
		s.hurt(p, "minecraft:magic", float32(int32(6)<<amp))
	case "minecraft:absorption":
		return p.sv.absorption > 0
	}
	return true
}

// tickEffects は LivingEntity.tickEffects。
func (s *Server) tickEffects(p *Player) {
	ids := make([]string, 0, len(p.sv.effects))
	for id := range p.sv.effects {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		e := p.sv.effects[id]
		if e == nil {
			continue
		}
		if !s.tickEffect(p, e) {
			s.removeEffect(p, id)
		}
	}
}

// tickEffect は MobEffectInstance.tickServer。
func (s *Server) tickEffect(p *Player, e *effect) bool {
	if !(e.infinite() || e.dur > 0) {
		return false
	}
	d := e.dur
	if e.infinite() {
		d = int32(p.sv.tickCount)
	}
	if shouldApply(e.id, d, e.amp) && !s.applyEffectTick(p, e.id, e.amp) {
		return false
	}
	e.tickDown()
	if e.dur == 0 && e.hidden != nil { // downgradeToHiddenEffect → onEffectUpdated
		h := e.hidden
		p.setEffectModifier(e, false)
		e.amp, e.dur, e.ambient, e.visible, e.showIcon, e.hidden = h.amp, h.dur, h.ambient, h.visible, h.showIcon, h.hidden
		p.setEffectModifier(e, true)
		p.sendEffect(e)
	}
	return e.infinite() || e.dur > 0
}

// eat は FoodData.eat(nutrition, saturationModifier):満腹度は nutrition × modifier × 2。
func (p *Player) eat(nutrition int32, modifier float32) {
	sv := &p.sv
	sv.food = min(max(sv.food+nutrition, 0), 20)
	sv.saturation = min(max(sv.saturation+float32(nutrition)*modifier*2, 0), float32(sv.food))
}

// applyConsumeEffects は Consumable.onConsume の on_consume_effects。
func (s *Server) applyConsumeEffects(p *Player, id int32) {
	for _, ce := range item.ConsumeEffects(id) {
		switch ce.Type {
		case "minecraft:apply_effects":
			if ce.Probability != nil && mrand.Float32() >= *ce.Probability {
				continue
			}
			var list []item.EffectSpec
			json.Unmarshal(ce.Effects, &list)
			for _, sp := range list {
				s.addEffect(p, specEffect(sp))
			}
		case "minecraft:remove_effects":
			var one string
			var many []string
			if json.Unmarshal(ce.Effects, &one) == nil {
				many = []string{one}
			} else {
				json.Unmarshal(ce.Effects, &many)
			}
			for _, e := range many {
				s.removeEffect(p, e)
			}
		case "minecraft:clear_all_effects":
			s.clearEffects(p)
		}
		// teleport_randomly(コーラスフルーツ)・play_sound は未対応
	}
}

func specEffect(sp item.EffectSpec) *effect {
	vis := true
	if sp.ShowParticles != nil {
		vis = *sp.ShowParticles
	}
	icon := vis
	if sp.ShowIcon != nil {
		icon = *sp.ShowIcon
	}
	return &effect{id: sp.ID, amp: sp.Amplifier, dur: sp.Duration, ambient: sp.Ambient, visible: vis, showIcon: icon}
}

// sendAllEffects は参加・リスポーン時に今の効果をすべて送る。
func (p *Player) sendAllEffects() {
	for _, e := range p.sv.effects {
		p.sendEffect(e)
	}
	var names []string
	for n := range p.sv.attrs {
		names = append(names, n)
	}
	p.sendAttributes(names...)
}

// potionContentEffects は PotionContents.forEachEffect(ポーションの効果 + custom_effects。持続は withScaledDuration)。
func potionContentEffects(st stack, scale float32) []*effect {
	v, ok := st.getComp("minecraft:potion_contents")
	if !ok {
		return nil
	}
	m := map[string]any{}
	switch x := v.(type) {
	case string:
		m["potion"] = x
	case map[string]any:
		m = x
	}
	scaled := func(d int32) int32 {
		if d == -1 || d == 0 { // 無限・0 はそのまま
			return d
		}
		return max(int32(math.Floor(float64(float32(d)*scale))), 1) // Mth.floor(float)
	}
	var out []*effect
	if name, ok := m["potion"].(string); ok {
		for _, pe := range item.PotionEffects(name) {
			out = append(out, &effect{id: pe.ID, amp: pe.Amplifier, dur: scaled(pe.Duration), visible: true, showIcon: true})
		}
	}
	if l, ok := m["custom_effects"].([]any); ok {
		for _, x := range l {
			if e := nbtEffect(x); e != nil {
				e.dur = scaled(e.dur)
				out = append(out, e)
			}
		}
	}
	return out
}

// applyPotionContents は PotionContents.applyToLivingEntity(瞬間の効果はすぐ、それ以外は付ける)。
func (s *Server) applyPotionContents(p *Player, st stack, scale float32) {
	for _, e := range potionContentEffects(st, scale) {
		if effectInstant[e.id] {
			s.applyEffectTick(p, e.id, e.amp) // applyInstantaneousEffect(強さ 1.0)
		} else {
			s.addEffect(p, e)
		}
	}
}
