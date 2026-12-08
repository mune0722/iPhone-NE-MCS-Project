package server

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
)

// 投げるポーション(ThrownSplashPotion / AbstractThrownPotion。26.3 の javap に合わせた)。
// 未対応: モブへの効果(モブに効果の仕組みがまだない。プレイヤーだけに効く)、水の瓶で水に弱いモブを傷つける・ひなを濡らす(軸たら)、
// 残留ポーション(AreaEffectCloud がまだない)。

// effectColors は MobEffects の色(MobEffect.getColor)。
var effectColors = map[string]int32{
	"minecraft:speed": 3402751, "minecraft:slowness": 9154528, "minecraft:haste": 14270531, "minecraft:mining_fatigue": 4866583,
	"minecraft:strength": 16762624, "minecraft:instant_health": 16262179, "minecraft:instant_damage": 11101546,
	"minecraft:jump_boost": 16646020, "minecraft:nausea": 5578058, "minecraft:regeneration": 13458603,
	"minecraft:resistance": 9520880, "minecraft:fire_resistance": 16750848, "minecraft:water_breathing": 10017472,
	"minecraft:invisibility": 16185078, "minecraft:blindness": 2039587, "minecraft:night_vision": 12779366,
	"minecraft:hunger": 5797459, "minecraft:weakness": 4738376, "minecraft:poison": 8889187, "minecraft:wither": 7561558,
	"minecraft:health_boost": 16284963, "minecraft:absorption": 2445989, "minecraft:saturation": 16262179,
	"minecraft:glowing": 9740385, "minecraft:levitation": 13565951, "minecraft:luck": 5882118, "minecraft:unluck": 12624973,
	"minecraft:slow_falling": 15978425, "minecraft:conduit_power": 1950417, "minecraft:dolphins_grace": 8954814,
	"minecraft:bad_omen": 745784, "minecraft:hero_of_the_village": 4521796, "minecraft:darkness": 2696993,
	"minecraft:trial_omen": 1484454, "minecraft:raid_omen": 14565464, "minecraft:wind_charged": 12438015,
	"minecraft:weaving": 7891290, "minecraft:oozing": 10092451, "minecraft:infested": 9214860,
	"minecraft:breath_of_the_nautilus": 65518,
}

// potionContentsColor は PotionContents.getColor(custom_color があればそれ、なければ見える効果の色の(強さ+1 で重みをつけた)平均、なければ水の色)。
func potionContentsColor(st stack) int32 {
	const base = int32(-13083194) // BASE_POTION_COLOR
	if v, ok := st.getComp("minecraft:potion_contents"); ok {
		if m, ok := v.(map[string]any); ok {
			if c, ok := numI32(m["custom_color"]); ok {
				return c | -16777216 // ARGB.opaque
			}
		}
	}
	var r, g, b, total int32
	for _, e := range potionContentEffects(st, 1) {
		if !e.visible {
			continue
		}
		c := effectColors[e.id]
		w := e.amp + 1
		r += w * (c >> 16 & 255)
		g += w * (c >> 8 & 255)
		b += w * (c & 255)
		total += w
	}
	if total == 0 {
		return base
	}
	return -16777216 | (r/total)<<16 | (g/total)<<8 | b/total
}

// potionHasInstantEffects は Potion.hasInstantEffects(ポーション自身の効果に瞬間のものがあるか)。
func potionHasInstantEffects(st stack) bool {
	name := potionOf(st)
	if name == "" {
		return false
	}
	for _, pe := range item.PotionEffects(name) {
		if effectInstant[pe.ID] {
			return true
		}
	}
	return false
}

// potionHasEffects は PotionContents.hasEffects(custom_effects があるか、ポーションに効果があるか)。
func potionHasEffects(st stack) bool {
	if v, ok := st.getComp("minecraft:potion_contents"); ok {
		if m, ok := v.(map[string]any); ok {
			if l, ok := m["custom_effects"].([]any); ok && len(l) > 0 {
				return true
			}
		}
	}
	name := potionOf(st)
	return name != "" && len(item.PotionEffects(name)) > 0
}

func boxDistanceSqr(a, b mob.AABB) float64 {
	dx := math.Max(math.Max(a.MinX-b.MaxX, b.MinX-a.MaxX), 0)
	dy := math.Max(math.Max(a.MinY-b.MaxY, b.MinY-a.MaxY), 0)
	dz := math.Max(math.Max(a.MinZ-b.MaxZ, b.MinZ-a.MaxZ), 0)
	return dx*dx + dy*dy + dz*dz
}

func inflateBox(b mob.AABB, x, y, z float64) mob.AABB {
	return mob.AABB{MinX: b.MinX - x, MinY: b.MinY - y, MinZ: b.MinZ - z, MaxX: b.MaxX + x, MaxY: b.MaxY + y, MaxZ: b.MaxZ + z}
}

func boxIntersects(a, b mob.AABB) bool {
	return a.MinX < b.MaxX && a.MaxX > b.MinX && a.MinY < b.MaxY && a.MaxY > b.MinY && a.MinZ < b.MaxZ && a.MaxZ > b.MinZ
}

// applyInstantScaled は MobEffect.applyInstantaneousEffect(level, source, owner, target, amplifier, scale)。
func (s *Server) applyInstantScaled(a *entity.Arrow, p *Player, id string, amp int32, scale float64) {
	switch id {
	case "minecraft:instant_health":
		p.heal(float32(int32(scale * float64(int32(4)<<amp))))
	case "minecraft:instant_damage":
		src := &dmgSrc{cause: a.Owner, direct: a.ID, causeName: a.OwnerName}
		s.hurtSrc(p, "minecraft:indirect_magic", float32(int32(scale*float64(int32(6)<<amp))), src)
	default:
		s.applyEffectTick(p, id, amp)
	}
}

// splashPotionHit は AbstractThrownPotion.onHit(+ onHitBlock)と ThrownSplashPotion.onHitAsPotion。
func (s *Server) splashPotionHit(a *entity.Arrow, h *entHit, bh blockHit) {
	st := stackFromEntity(a.Potion)
	water := potionOf(st) == "minecraft:water" // PotionTags(hurts_water_sensitive_entities・extinguishes_entities・douses_fire はどれも水だけ)
	if h == nil && water {
		s.potionDouse(bh)
	}
	loc := vec{X: a.X, Y: a.Y, Z: a.Z}
	if h != nil {
		loc = h.loc
	} else if !bh.miss {
		loc = bh.loc
	}
	// affectEntitiesAround
	if water {
		box := inflateBox(arrowBox(a), 4, 2, 4)
		for _, p := range s.players {
			if !p.joined || p.sv.dead || !boxIntersects(box, projPlayerBox(p)) {
				continue
			}
			dx, dy, dz := a.X-p.x, a.Y-p.y, a.Z-p.z
			if dx*dx+dy*dy+dz*dz < 16 && p.sv.fireTicks > 0 {
				p.sv.fireTicks = 0 // extinguishFire
			}
		}
	}
	if potionHasEffects(st) {
		scale := float32(1)
		if v, ok := st.getComp("minecraft:potion_duration_scale"); ok {
			if f, ok := v.(float32); ok {
				scale = f
			}
		}
		me := arrowBox(a)
		me = mob.AABB{MinX: me.MinX + loc.X - a.X, MinY: me.MinY + loc.Y - a.Y, MinZ: me.MinZ + loc.Z - a.Z, MaxX: me.MaxX + loc.X - a.X, MaxY: me.MaxY + loc.Y - a.Y, MaxZ: me.MaxZ + loc.Z - a.Z}
		area := inflateBox(me, 4, 2, 4)
		margin := float64(float32(math.Max(0, math.Min(0.3, float64(float32(a.TickCount-2)/20.0)))))
		for _, p := range s.players {
			if !p.joined || p.sv.dead || !boxIntersects(area, projPlayerBox(p)) {
				continue
			}
			d := boxDistanceSqr(me, inflateBox(projPlayerBox(p), margin, margin, margin))
			if d >= 16 {
				continue
			}
			f := 1 - math.Sqrt(d)/4
			for _, e := range potionContentEffects(st, 1) {
				if effectInstant[e.id] {
					s.applyInstantScaled(a, p, e.id, e.amp, f)
					continue
				}
				dur := e.dur
				if dur != -1 {
					dur = int32(f*float64(e.dur)*float64(scale) + 0.5)
				}
				if dur != -1 && dur <= 20 { // endsWithin(20)
					continue
				}
				s.addEffect(p, &effect{id: e.id, amp: e.amp, dur: dur, ambient: e.ambient, visible: e.visible, showIcon: e.visible})
			}
		}
	}
	x, y, z := mob.Floor(a.X), mob.Floor(a.Y), mob.Floor(a.Z)
	color := potionContentsColor(st)
	if potionOf(st) != "" && potionHasInstantEffects(st) {
		mobWorld{s}.LevelEvent(2007, x, y, z, color)
		mobWorld{s}.LevelEvent(1054, x, y, z, 0)
	} else {
		mobWorld{s}.LevelEvent(2002, x, y, z, color)
		mobWorld{s}.LevelEvent(1053, x, y, z, 0)
	}
	a.Removed = true
}

// potionDouse は AbstractThrownPotion.onHitBlock(douses_fire: ぶつかった面の前・後ろ・前の水平 4 方向の火・ろうそく・焚き火を消す)。
func (s *Server) potionDouse(bh blockHit) {
	if bh.miss {
		return
	}
	step := dirStep[bh.face]
	fx, fy, fz := bh.x+step[0], bh.y+step[1], bh.z+step[2]
	s.douseFire(fx, fy, fz)
	s.douseFire(fx-step[0], fy-step[1], fz-step[2]) // pos.relative(dir).relative(opposite) = ぶつかったブロック
	for _, d := range [4]int{2, 3, 4, 5} {
		s.douseFire(fx+dirStep[d][0], fy+dirStep[d][1], fz+dirStep[d][2])
	}
}

// douseFire は AbstractThrownPotion.douseFire。
func (s *Server) douseFire(x, y, z int) {
	v := s.level.Get(x, y, z)
	st := &blockstate.States[v]
	switch {
	case st.Block == "minecraft:fire" || st.Block == "minecraft:soul_fire": // BlockTags.FIRE: destroyBlock(pos, false)
		s.fl.SetBlock(x, y, z, 0)
		mobWorld{s}.LevelEvent(2001, x, y, z, int32(v))
	case st.Props["lit"] == "true" && (st.Block == "minecraft:campfire" || st.Block == "minecraft:soul_campfire"):
		mobWorld{s}.LevelEvent(1009, x, y, z, 0)
		if nv, ok := blockstate.With(int32(v), "lit", "false"); ok {
			s.fl.SetBlock(x, y, z, uint16(nv))
		}
	case st.Props["lit"] == "true" && (st.Block == "minecraft:candle" || st.Block == "minecraft:white_candle" || len(st.Block) > 7 && st.Block[len(st.Block)-7:] == "_candle"):
		if nv, ok := blockstate.With(int32(v), "lit", "false"); ok {
			s.fl.SetBlock(x, y, z, uint16(nv))
			s.playSound("minecraft:block.candle.extinguish", 4, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 1, 1)
		}
	}
	s.flushFluid()
}
