package server

import (
	"bytes"
	"path/filepath"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/nbt"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
)

// プレイヤーデータ(バニラと同じ world/playerdata/<UUID>.dat、gzip した NBT。PlayerDataStorage)。
// 持ち物・体力・空腹・位置・向き・ゲームモード・選んでいるスロットを保存する。

func (s *Server) playerPath(p *Player) string {
	return filepath.Join(s.cfg.WorldDir, "playerdata", uuidString(p.uuid)+".dat")
}

// 装備のスロット(Player.EQUIPMENT_SLOT_MAPPING と同じ名前)。メニューの番号 → 名前
var equipSlots = map[int]string{5: "head", 6: "chest", 7: "legs", 8: "feet", 45: "offhand"}

func itemNBT(st stack) map[string]any {
	m := map[string]any{"id": item.Name(st.id), "count": st.n}
	if st.dmg != 0 || st.ench != "" || st.comp != "" || st.chg != "" {
		c := decodeComp(st.comp)
		if st.dmg != 0 {
			c["minecraft:damage"] = st.dmg
		}
		if st.ench != "" {
			e := map[string]any{}
			for _, x := range parseEnch(st.ench) {
				e[x.id] = x.level
			}
			c["minecraft:enchantments"] = e
		}
		if st.chg != "" {
			var l []any
			for _, n := range chargedList(st.chg) {
				l = append(l, map[string]any{"id": n, "count": int32(1)})
			}
			c["minecraft:charged_projectiles"] = l
		}
		m["components"] = c
	}
	return m
}

func nbtStack(v any) stack {
	m, _ := v.(map[string]any)
	name, _ := m["id"].(string)
	id := item.ID(name)
	n, _ := m["count"].(int32)
	if n == 0 {
		n = 1
	}
	if id == 0 {
		return stack{}
	}
	st := stack{id: id, n: n}
	if c, ok := m["components"].(map[string]any); ok {
		st.dmg, _ = c["minecraft:damage"].(int32)
		st.comp = encodeComp(c)
		if e, ok := c["minecraft:enchantments"].(map[string]any); ok {
			var list []enchEntry
			for k, v := range e {
				if lv, ok := v.(int32); ok {
					list = append(list, enchEntry{k, lv})
				}
			}
			st.ench = formatEnch(list)
		}
		if l, ok := c["minecraft:charged_projectiles"].([]any); ok {
			var names []string
			for _, v := range l {
				if m, ok := v.(map[string]any); ok {
					if n, _ := m["id"].(string); n != "" {
						names = append(names, n)
					}
				}
			}
			st.chg = strings.Join(names, ",")
		}
	}
	return st
}

// menuSlot はバニラの Inventory の番号(0-8 ホットバー、9-35 メイン)をメニューの番号にする。
func menuSlot(i int) int {
	if i < 9 {
		return 36 + i
	}
	return i
}

func (s *Server) savePlayer(p *Player) error {
	if s.cfg.WorldDir == "" {
		return nil
	}
	s.saveAdvancements(p)
	return writeRoot(s.playerPath(p), s.playerNBT(p))
}

// playerNBT はプレイヤーデータ(playerdata ファイルと /data get entity の中身)。
func (s *Server) playerNBT(p *Player) map[string]any {
	inv := []any{}
	for i := 0; i < 36; i++ {
		if st := p.inv[menuSlot(i)]; !st.empty() {
			m := itemNBT(st)
			m["Slot"] = int8(i)
			inv = append(inv, m)
		}
	}
	eq := map[string]any{}
	for slot, name := range equipSlots {
		if st := p.inv[slot]; !st.empty() {
			eq[name] = itemNBT(st)
		}
	}
	sv := &p.sv
	health := sv.health
	data := map[string]any{
		"DataVersion":         int32(5023),
		"Pos":                 []any{p.x, p.y, p.z},
		"Rotation":            []any{p.yaw, p.pitch},
		"Motion":              []any{0.0, 0.0, 0.0},
		"OnGround":            boolByte(p.onGround),
		"fall_distance":       sv.fallDistance,
		"Health":              health,
		"HurtTime":            int16(0),
		"DeathTime":           int16(0),
		"foodLevel":           sv.food,
		"foodSaturationLevel": sv.saturation,
		"foodExhaustionLevel": sv.exhaustion,
		"foodTickTimer":       int32(sv.foodTimer),
		"Inventory":           inv,
		"equipment":           eq,
		"SelectedItemSlot":    int32(p.held),
		"playerGameType":      int32(p.gamemode),
		"Dimension":           "minecraft:overworld",
		"XpLevel":             sv.xpLevel,
		"AbsorptionAmount":    sv.absorption,
		"active_effects":      effectsNBT(sv.effects),
		"XpP":                 sv.xpProgress,
		"XpTotal":             sv.xpTotal,
		"XpSeed":              p.enchantSeed(),
		"SleepTimer":          int16(p.sleepCount),
	}
	if a := attributesNBT(sv); len(a) > 0 {
		data["attributes"] = a
	}
	if p.respawn != nil {
		data["respawn"] = p.respawn.nbt()
	}
	if tags := s.tagList(p.uuid); len(tags) > 0 {
		l := []any{}
		for _, t := range tags {
			l = append(l, t)
		}
		data["Tags"] = l
	}
	p.recipes.init()
	data["recipeBook"] = p.recipes.nbt()
	if rv := s.rootVehicleNBT(p); rv != nil {
		data["RootVehicle"] = rv
	}
	if p.sleepPos != nil {
		data["sleeping_pos"] = []int32{int32(p.sleepPos[0]), int32(p.sleepPos[1]), int32(p.sleepPos[2])}
	}
	return data
}

func boolByte(b bool) int8 {
	if b {
		return 1
	}
	return 0
}

// loadPlayer は保存があれば読み込む(なければ false。そのときは初めて入ったプレイヤー)。
func (s *Server) loadPlayer(p *Player) bool {
	if s.cfg.WorldDir == "" {
		return false
	}
	d := readRoot(s.playerPath(p))
	if d == nil {
		return false
	}
	if pos, ok := d["Pos"].([]any); ok && len(pos) == 3 {
		x, _ := pos[0].(float64)
		y, _ := pos[1].(float64)
		z, _ := pos[2].(float64)
		p.x, p.y, p.z = x, y, z
	}
	if rot, ok := d["Rotation"].([]any); ok && len(rot) == 2 {
		p.yaw, _ = rot[0].(float32)
		p.pitch, _ = rot[1].(float32)
	}
	if g, ok := d["OnGround"].(int8); ok {
		p.onGround = g != 0
	}
	if rb, ok := d["recipeBook"].(map[string]any); ok {
		p.recipes.load(rb)
	}
	if rv, ok := d["RootVehicle"].(map[string]any); ok {
		p.rootVehicle = rv
	}
	if m, ok := d["playerGameType"].(int32); ok && m >= 0 && m <= 3 {
		p.gamemode = int(m)
	}
	if h, ok := d["SelectedItemSlot"].(int32); ok && h >= 0 && h < 9 {
		p.held = int(h)
	}
	sv := newSurvival()
	if v, ok := d["Health"].(float32); ok {
		sv.health = v
	}
	if v, ok := d["foodLevel"].(int32); ok {
		sv.food = v
	}
	if v, ok := d["foodSaturationLevel"].(float32); ok {
		sv.saturation = v
	}
	if v, ok := d["foodExhaustionLevel"].(float32); ok {
		sv.exhaustion = v
	}
	if v, ok := d["foodTickTimer"].(int32); ok {
		sv.foodTimer = int(v)
	}
	if v, ok := d["fall_distance"].(float64); ok {
		sv.fallDistance = v
	}
	if v, ok := d["XpLevel"].(int32); ok {
		sv.xpLevel = v
	}
	if v, ok := d["XpP"].(float32); ok {
		sv.xpProgress = v
	}
	if v, ok := d["XpTotal"].(int32); ok {
		sv.xpTotal = v
	}
	if v, ok := d["XpSeed"].(int32); ok {
		sv.xpSeed, sv.xpSeedOK = v, true
	}
	if list, ok := d["active_effects"].([]any); ok {
		for _, v := range list {
			if e := nbtEffect(v); e != nil {
				if sv.effects == nil {
					sv.effects = map[string]*effect{}
				}
				sv.effects[e.id] = e
			}
		}
	}
	p.sv = sv // 修飾子は p.sv に付ける
	for _, e := range sv.effects {
		p.modifyEffectAttr(e, true)
	}
	sv = p.sv
	if v, ok := d["AbsorptionAmount"].(float32); ok {
		sv.absorption = v
	}
	loadAttributesNBT(&sv, d["attributes"])
	sv.dead = sv.health <= 0 // 死んだまま抜けた(クライアントは体力 0 を受け取ると死亡画面を出す)
	p.sv = sv
	p.inv = [46]stack{}
	if inv, ok := d["Inventory"].([]any); ok {
		for _, e := range inv {
			m, _ := e.(map[string]any)
			slot, ok := m["Slot"].(int8)
			if !ok || slot < 0 || slot >= 36 {
				continue
			}
			p.inv[menuSlot(int(slot))] = nbtStack(m)
		}
	}
	if eq, ok := d["equipment"].(map[string]any); ok {
		for slot, name := range equipSlots {
			if v, ok := eq[name]; ok {
				p.inv[slot] = nbtStack(v)
			}
		}
	}
	for _, t := range listOf(d["Tags"]) {
		if n, ok := t.(string); ok {
			s.addTag(p.uuid, n)
		}
	}
	p.respawn = respawnFromNBT(d["respawn"])
	p.sleepCount = 0
	if v, ok := d["SleepTimer"].(int16); ok {
		p.sleepCount = int(v)
	}
	// 寝たまま保存されていたら、起き上がる(読み込み済みのチャンクにあるときだけ。なければ姿勢を戻すだけ)
	if sp, ok := d["sleeping_pos"].([]int32); ok && len(sp) == 3 {
		p.sleepPos = &[3]int{int(sp[0]), int(sp[1]), int(sp[2])}
		if s.level.Peek(int(sp[0])>>4, int(sp[2])>>4) != nil {
			s.stopSleeping(p)
		} else {
			p.sleepPos = nil
		}
	}
	return true
}

func (s *Server) saveAllPlayers() {
	for _, p := range s.players {
		if p.joined {
			if err := s.savePlayer(p); err != nil {
				s.Logs.Err("%s のデータの保存に失敗: %v", p.name, err)
			}
		}
	}
}

// effectsNBT は MobEffectInstance.CODEC の形(id・amplifier・duration・ambient・show_particles・show_icon・hidden_effect)。
func effectsNBT(m map[string]*effect) []any {
	out := []any{}
	for _, e := range m {
		out = append(out, effectNBT(e))
	}
	return out
}

func effectNBT(e *effect) map[string]any {
	d := map[string]any{"id": e.id, "amplifier": int8(e.amp), "duration": e.dur,
		"ambient": boolByte(e.ambient), "show_particles": boolByte(e.visible), "show_icon": boolByte(e.showIcon)}
	if e.hidden != nil {
		d["hidden_effect"] = effectNBT(e.hidden)
	}
	return d
}

func nbtEffect(v any) *effect {
	m, _ := v.(map[string]any)
	id, _ := m["id"].(string)
	if id == "" {
		return nil
	}
	e := &effect{id: id, visible: true, showIcon: true}
	if a, ok := m["amplifier"].(int8); ok {
		e.amp = int32(a)
	}
	e.dur, _ = m["duration"].(int32)
	b := func(k string, def bool) bool {
		if x, ok := m[k].(int8); ok {
			return x != 0
		}
		return def
	}
	e.ambient, e.visible = b("ambient", false), b("show_particles", true)
	e.showIcon = b("show_icon", e.visible)
	if h, ok := m["hidden_effect"]; ok {
		e.hidden = nbtEffect(h)
	}
	return e
}

// encodeComp は damage・enchantments・charged_projectiles(stack.chg)以外の部品を stack.comp の形(NBT のバイト列)にする。
func encodeComp(c map[string]any) string {
	rest := map[string]any{}
	for k, v := range c {
		if k != "minecraft:damage" && k != "minecraft:enchantments" && k != "minecraft:charged_projectiles" {
			rest[k] = v
		}
	}
	if len(rest) == 0 {
		return ""
	}
	var b bytes.Buffer
	if err := nbt.Write(&b, rest); err != nil {
		return ""
	}
	return b.String()
}

func decodeComp(s string) map[string]any {
	if s == "" {
		return map[string]any{}
	}
	m, err := nbt.Read(strings.NewReader(s))
	if err != nil || m == nil {
		return map[string]any{}
	}
	return m
}
