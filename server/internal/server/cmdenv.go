package server

import (
	"fmt"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"math"
	"sort"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/gamerule"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/lang"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// cmdEnv はコマンドから見たサーバー(tick ループの中だけで使う)。
type cmdEnv struct{ s *Server }

func (e cmdEnv) joinedPlayers() []*Player {
	var ps []*Player
	for _, p := range e.s.players {
		if p.joined {
			ps = append(ps, p)
		}
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].eid < ps[j].eid })
	return ps
}

// Players は参加中のプレイヤーを参加順に返す。
func (e cmdEnv) Players() []command.Player {
	ps := e.joinedPlayers()
	out := make([]command.Player, len(ps))
	for i, p := range ps {
		out[i] = cmdPlayer{p}
	}
	return out
}

// Entities はプレイヤー・落ちているアイテム・経験値オーブ(これからモブもここに足す)。
func (e cmdEnv) Entities() []command.Entity {
	var out []command.Entity
	for _, p := range e.joinedPlayers() {
		out = append(out, cmdPlayer{p})
	}
	var ids []int
	for id := range e.s.items {
		ids = append(ids, int(id))
	}
	sort.Ints(ids)
	for _, id := range ids {
		if it := e.s.items[int32(id)]; !it.Removed {
			out = append(out, cmdItem{e.s, it})
		}
	}
	ids = ids[:0]
	for id := range e.s.orbs {
		ids = append(ids, int(id))
	}
	sort.Ints(ids)
	for _, id := range ids {
		if o := e.s.orbs[int32(id)]; !o.Removed {
			out = append(out, cmdOrb{e.s, o})
		}
	}
	ids = ids[:0]
	for id := range e.s.mh.ents {
		ids = append(ids, int(id))
	}
	sort.Ints(ids)
	for _, id := range ids {
		if me := e.s.mh.ents[int32(id)]; me != nil && !me.m.Removed {
			out = append(out, cmdMob{e.s, me.m})
		}
	}
	return out
}

func (e cmdEnv) PlayerByName(name string) command.Player {
	for _, p := range e.s.players {
		if p.joined && strings.EqualFold(p.name, name) {
			return cmdPlayer{p}
		}
	}
	return nil
}

func (e cmdEnv) EntityByUUID(u [16]byte) command.Entity {
	for _, en := range e.Entities() {
		if en.UUID() == u {
			return en
		}
	}
	return nil
}

func (e cmdEnv) Seed() int64                     { return e.s.cfg.Seed }
func (e cmdEnv) MaxPlayers() int                 { return 20 }
func (e cmdEnv) Rules() *gamerule.Rules          { return e.s.rules }
func (e cmdEnv) Scoreboard() *command.Scoreboard { return e.s.sb }

func (e cmdEnv) Broadcast(m command.Msg) {
	e.s.broadcast(systemChat(m))
	e.s.Logs.Info("%s", plain(m))
}

func (e cmdEnv) Tell(to command.Entity, m command.Msg) {
	if to == nil {
		e.s.Logs.Info("%s", plain(m))
		return
	}
	if cp, ok := to.(cmdPlayer); ok {
		cp.p.send(systemChat(m))
	}
}

func disguisedPacket(text command.Msg, chat int32, name command.Msg, target command.Msg) []byte {
	pk := proto.NewPacket(proto.PDisguisedChat)
	pk.Write(command.Encode(text))
	pk.VarInt(chat)
	pk.Write(command.Encode(name))
	if target == nil {
		pk.Bool(false)
	} else {
		pk.Bool(true)
		pk.Write(command.Encode(target))
	}
	return pk.Frame()
}

// Disguised は発言として送る(バニラの disguised_chat と同じ形: 本文、チャットの種類、発言者の名前、送り先)。
func (e cmdEnv) Disguised(text command.Msg, chat int32, name command.Msg) {
	e.s.broadcast(disguisedPacket(text, chat, name, nil))
	key := "chat.type.announcement"
	if chat == command.ChatEmote {
		key = "chat.type.emote"
	}
	e.s.Logs.Info("%s", plain(command.Msg{"translate": key, "with": []any{name, text}}))
}

func (e cmdEnv) DisguisedTo(to command.Entity, text command.Msg, chat int32, name command.Msg, target command.Msg) {
	if cp, ok := to.(cmdPlayer); ok {
		cp.p.send(disguisedPacket(text, chat, name, target))
	}
}

func (e cmdEnv) ResolveProfile(name string) command.Profile {
	for _, p := range e.s.players {
		if p.joined && strings.EqualFold(p.name, name) {
			return command.Profile{Name: p.name, UUID: p.uuid}
		}
	}
	return command.Profile{Name: name, UUID: offlineUUID(name)}
}

// Op は名前の OP を付ける(on)か外す。
func (e cmdEnv) Op(name string, on bool) bool {
	return e.s.setOp(name, e.ResolveProfile(name).UUID, on)
}

func (e cmdEnv) Engine() command.Engine { return cmdEngine{e.s} }
func (e cmdEnv) Admin() command.Admin   { return cmdAdmin{e.s} }
func (e cmdEnv) World() command.World   { return cmdWorld{e.s} }

// TestPredicate はデータパックの述語。いまは述語を持たないので常に false。
func (e cmdEnv) TestPredicate(id string, en command.Entity) bool { return false }

func (e cmdEnv) TickManager() command.TickManager { return e.s.tr }

func (e cmdEnv) SetPlayerIdleTimeout(m int) { e.s.playerIdleTimeout = m }

func (e cmdEnv) Unimplemented(path string) { e.s.Logs.Warn("未実装のコマンド: %s", path) }

func systemChat(m command.Msg) []byte {
	pk := proto.NewPacket(proto.PSystemChat)
	pk.Write(command.Encode(m))
	pk.Bool(false)
	return pk.Frame()
}

// --- 共通の補助 ---

func (s *Server) tagsOf(u [16]byte) *[]string {
	if s.tags == nil {
		s.tags = map[[16]byte][]string{}
	}
	t := s.tags[u]
	return &t
}

func (s *Server) tagList(u [16]byte) []string { return append([]string(nil), s.tags[u]...) }

func (s *Server) addTag(u [16]byte, t string) bool {
	if s.tags == nil {
		s.tags = map[[16]byte][]string{}
	}
	for _, x := range s.tags[u] {
		if x == t {
			return false
		}
	}
	if len(s.tags[u]) >= 1024 {
		return false
	}
	s.tags[u] = append(s.tags[u], t)
	return true
}

func (s *Server) removeTag(u [16]byte, t string) bool {
	l := s.tags[u]
	for i, x := range l {
		if x == t {
			s.tags[u] = append(l[:i:i], l[i+1:]...)
			return true
		}
	}
	return false
}

func uuidInts(u [16]byte) []int32 {
	f := func(i int) int32 {
		return int32(uint32(u[i])<<24 | uint32(u[i+1])<<16 | uint32(u[i+2])<<8 | uint32(u[i+3]))
	}
	return []int32{f(0), f(4), f(8), f(12)}
}

func entityDisplayName(name, typ string, u [16]byte, suggest string) command.Msg {
	m := command.Msg{"text": name, "insertion": name,
		"hover_event": command.Msg{"action": "show_entity", "id": typ, "uuid": uuidInts(u), "name": command.Msg{"text": name}}}
	if suggest != "" {
		m["click_event"] = command.Msg{"action": "suggest_command", "command": suggest}
	}
	return m
}

// --- プレイヤー ---

// cmdPlayer は *Player を command.Player にしたもの。
type cmdPlayer struct{ p *Player }

func (c cmdPlayer) ID() int32      { return c.p.eid }
func (c cmdPlayer) UUID() [16]byte { return c.p.uuid }
func (c cmdPlayer) Type() string   { return "minecraft:player" }
func (c cmdPlayer) Name() string   { return c.p.name }
func (c cmdPlayer) DisplayName() command.Msg {
	return entityDisplayName(c.p.name, "minecraft:player", c.p.uuid, "/tell "+c.p.name+" ")
}
func (c cmdPlayer) Pos() command.Vec3       { return command.Vec3{X: c.p.x, Y: c.p.y, Z: c.p.z} }
func (c cmdPlayer) Rot() (float32, float32) { return c.p.yaw, c.p.pitch }
func (c cmdPlayer) EyeHeight() float64      { return c.p.eyeHeight() }
func (c cmdPlayer) Alive() bool             { return !c.p.sv.dead }
func (c cmdPlayer) Size() (float64, float64) {
	if c.p.sneak {
		return 0.6, 1.5
	}
	return 0.6, 1.8
}
func (c cmdPlayer) Tags() []string           { return c.p.s.tagList(c.p.uuid) }
func (c cmdPlayer) AddTag(t string) bool     { return c.p.s.addTag(c.p.uuid, t) }
func (c cmdPlayer) RemoveTag(t string) bool  { return c.p.s.removeTag(c.p.uuid, t) }
func (c cmdPlayer) Kill()                    { c.p.s.hurt(c.p, "minecraft:generic_kill", 3.4028235e38) }
func (c cmdPlayer) AsPlayer() command.Player { return c }

func (c cmdPlayer) NBT() map[string]any {
	p := c.p
	tags := []any{}
	for _, t := range p.s.tagList(p.uuid) {
		tags = append(tags, t)
	}
	d := map[string]any{
		"Pos":              []any{p.x, p.y, p.z},
		"Rotation":         []any{p.yaw, p.pitch},
		"Health":           p.sv.health,
		"foodLevel":        p.sv.food,
		"XpLevel":          p.sv.xpLevel,
		"XpTotal":          p.sv.xpTotal,
		"XpP":              p.sv.xpProgress,
		"playerGameType":   int32(p.gamemode),
		"OnGround":         boolByte(p.onGround),
		"SelectedItemSlot": int32(p.held),
		"Dimension":        "minecraft:overworld",
	}
	if len(tags) > 0 {
		d["Tags"] = tags
	}
	return d
}

func (c cmdPlayer) GameMode() int { return c.p.gamemode }
func (c cmdPlayer) OpLevel() int  { return c.p.opLevel }
func (c cmdPlayer) IP() string {
	a := c.p.addr
	if i := strings.LastIndexByte(a, ':'); i >= 0 {
		return a[:i]
	}
	return a
}

func (c cmdPlayer) Give(item, maxStack, count int32) int32 {
	return c.p.giveItems(item, maxStack, count)
}

func (c cmdPlayer) Clear(match func(int32) bool, limit int32, test bool) int32 {
	return c.p.clearMatching(match, limit, test)
}

func (c cmdPlayer) TeleportTo(x, y, z float64, yaw, pitch float32) {
	p := c.p
	p.s.stopSleepInBed(p, true, true) // ServerPlayer.teleportTo
	p.x, p.y, p.z = x, y, z
	p.yaw, p.pitch = yaw, pitch
	p.moved = true
	p.teleport()
}

// SetGameMode はバニラと同じ順に送る: game_event(reason 3)、全員への player_info(update_game_mode)、本人の能力。
func (c cmdPlayer) SetGameMode(mode int) {
	p := c.p
	p.gamemode = mode
	ge := proto.NewPacket(proto.PGameState)
	ge.U8(3)
	ge.F32(float32(mode))
	p.send(ge.Frame())

	info := proto.NewPacket(proto.PPlayerInfo)
	info.U8(0x04) // update_game_mode
	info.VarInt(1)
	info.UUID(p.uuid)
	info.VarInt(int32(mode))
	p.s.broadcast(info.Frame())

	ab := proto.NewPacket(proto.PAbilities)
	ab.I8(abilitiesFor(mode))
	ab.F32(0.05)
	ab.F32(0.1)
	p.send(ab.Frame())
}

// abilitiesFor は能力のフラグ(無敵 1・飛行中 2・飛べる 4・即破壊 8)。
func abilitiesFor(mode int) int8 {
	switch mode {
	case 1:
		return 0x0D
	case 3:
		return 0x07
	}
	return 0
}

func (c cmdPlayer) SetSpawn(dim string, x, y, z int, yaw, pitch float32) {
	c.p.s.setRespawnPosition(c.p, &respawnConfig{x, y, z, yaw, pitch, true}, false)
}

// --- Living ---

func (c cmdPlayer) AddEffect(id string, dur, amp int32, ambient, visible bool) bool {
	return c.p.s.addEffect(c.p, &effect{id: id, amp: amp, dur: dur, ambient: ambient, visible: visible, showIcon: visible})
}
func (c cmdPlayer) RemoveEffect(id string) bool { return c.p.s.removeEffect(c.p, id) }
func (c cmdPlayer) ClearEffects() bool          { return c.p.s.clearEffects(c.p) }
func (c cmdPlayer) Hurt(dt string, amount float32) bool {
	return c.p.s.hurt(c.p, dt, amount)
}

// --- Experienced ---

func (c cmdPlayer) XPLevel() int32 { return c.p.sv.xpLevel }
func (c cmdPlayer) XPPoints() int32 {
	return int32(c.p.sv.xpProgress * float32(xpNeeded(c.p.sv.xpLevel)))
}
func (c cmdPlayer) GiveXPPoints(n int32) {
	c.p.s.giveExperiencePoints(c.p, n)
	c.p.sendExperience()
}
func (c cmdPlayer) GiveXPLevels(n int32) {
	c.p.s.giveExperienceLevels(c.p, n)
	c.p.sendExperience()
}
func (c cmdPlayer) SetXPPoints(n int32) bool {
	if n >= xpNeeded(c.p.sv.xpLevel) {
		return false
	}
	c.p.sv.xpProgress = float32(n) / float32(xpNeeded(c.p.sv.xpLevel))
	c.p.sv.xpTotal = 0 // 下で足し直す
	c.p.sv.xpTotal = totalXPFor(c.p.sv.xpLevel) + n
	c.p.sendExperience()
	return true
}
func (c cmdPlayer) SetXPLevels(n int32) {
	sv := &c.p.sv
	sv.xpLevel = n
	sv.xpTotal = totalXPFor(n) + int32(sv.xpProgress*float32(xpNeeded(n)))
	c.p.sendExperience()
}

// totalXPFor はそのレベルに入った時点の累計。
func totalXPFor(level int32) int32 {
	var t int32
	for l := int32(0); l < level; l++ {
		t += xpNeeded(l)
	}
	return t
}

// --- Titled / Kickable ---

var (
	pSetTitle     = vanilla.Packet("play", "clientbound", "set_title_text")
	pSetSubtitle  = vanilla.Packet("play", "clientbound", "set_subtitle_text")
	pSetActionBar = vanilla.Packet("play", "clientbound", "set_action_bar_text")
	pSetTitleTime = vanilla.Packet("play", "clientbound", "set_titles_animation")
	pClearTitles  = vanilla.Packet("play", "clientbound", "clear_titles")
)

func (c cmdPlayer) SendTitle(kind string, m command.Msg) {
	id := pSetTitle
	switch kind {
	case "subtitle":
		id = pSetSubtitle
	case "actionbar":
		id = pSetActionBar
	}
	pk := proto.NewPacket(id)
	pk.Write(command.Encode(m))
	c.p.send(pk.Frame())
}

func (c cmdPlayer) SetTitleTimes(in, stay, out int32) {
	pk := proto.NewPacket(pSetTitleTime)
	pk.I32(in)
	pk.I32(stay)
	pk.I32(out)
	c.p.send(pk.Frame())
}

func (c cmdPlayer) ClearTitle(reset bool) {
	pk := proto.NewPacket(pClearTitles)
	pk.Bool(reset)
	c.p.send(pk.Frame())
}

func (c cmdPlayer) Kick(reason command.Msg) {
	pk := proto.NewPacket(proto.PKick)
	pk.Write(command.Encode(reason))
	c.p.send(pk.Frame())
	c.p.closeAfterFlush()
}

// --- アイテム・経験値オーブ ---

type cmdItem struct {
	s  *Server
	it *entity.Item
}

func (c cmdItem) ID() int32      { return c.it.ID }
func (c cmdItem) UUID() [16]byte { return c.it.UUID }
func (c cmdItem) Type() string   { return "minecraft:item" }
func (c cmdItem) Name() string   { return itemEntityName(c.it.Stack.Item) }
func (c cmdItem) DisplayName() command.Msg {
	return entityDisplayName(c.Name(), "minecraft:item", c.it.UUID, "")
}
func (c cmdItem) Pos() command.Vec3        { return command.Vec3{X: c.it.X, Y: c.it.Y, Z: c.it.Z} }
func (c cmdItem) Rot() (float32, float32)  { return 0, 0 }
func (c cmdItem) EyeHeight() float64       { return 0.125 }
func (c cmdItem) Alive() bool              { return !c.it.Removed }
func (c cmdItem) Size() (float64, float64) { return 0.25, 0.25 }
func (c cmdItem) TeleportTo(x, y, z float64, yaw, pitch float32) {
	c.it.X, c.it.Y, c.it.Z = x, y, z
	c.it.HasImpulse = true
	c.s.sendEntityTeleport(c.it.ID, x, y, z, c.it.VX, c.it.VY, c.it.VZ, yaw, pitch, c.it.OnGround)
}
func (c cmdItem) Tags() []string           { return c.s.tagList(c.it.UUID) }
func (c cmdItem) AddTag(t string) bool     { return c.s.addTag(c.it.UUID, t) }
func (c cmdItem) RemoveTag(t string) bool  { return c.s.removeTag(c.it.UUID, t) }
func (c cmdItem) Kill()                    { c.it.Removed = true }
func (c cmdItem) AsPlayer() command.Player { return nil }
func (c cmdItem) NBT() map[string]any {
	return map[string]any{"Pos": []any{c.it.X, c.it.Y, c.it.Z}, "Age": int16(c.it.Age), "PickupDelay": int16(c.it.PickupDelay),
		"OnGround": boolByte(c.it.OnGround)}
}

type cmdOrb struct {
	s *Server
	o *entity.Orb
}

func (c cmdOrb) ID() int32      { return c.o.ID }
func (c cmdOrb) UUID() [16]byte { return c.o.UUID }
func (c cmdOrb) Type() string   { return "minecraft:experience_orb" }
func (c cmdOrb) Name() string   { return "Experience Orb" }
func (c cmdOrb) DisplayName() command.Msg {
	return entityDisplayName("Experience Orb", "minecraft:experience_orb", c.o.UUID, "")
}
func (c cmdOrb) Pos() command.Vec3        { return command.Vec3{X: c.o.X, Y: c.o.Y, Z: c.o.Z} }
func (c cmdOrb) Rot() (float32, float32)  { return 0, 0 }
func (c cmdOrb) EyeHeight() float64       { return 0.125 }
func (c cmdOrb) Alive() bool              { return !c.o.Removed }
func (c cmdOrb) Size() (float64, float64) { return 0.5, 0.5 }
func (c cmdOrb) TeleportTo(x, y, z float64, yaw, pitch float32) {
	c.o.X, c.o.Y, c.o.Z = x, y, z
	c.o.HasImpulse = true
	c.s.sendEntityTeleport(c.o.ID, x, y, z, c.o.VX, c.o.VY, c.o.VZ, yaw, pitch, c.o.OnGround)
}
func (c cmdOrb) Tags() []string           { return c.s.tagList(c.o.UUID) }
func (c cmdOrb) AddTag(t string) bool     { return c.s.addTag(c.o.UUID, t) }
func (c cmdOrb) RemoveTag(t string) bool  { return c.s.removeTag(c.o.UUID, t) }
func (c cmdOrb) Kill()                    { c.o.Removed = true }
func (c cmdOrb) AsPlayer() command.Player { return nil }
func (c cmdOrb) NBT() map[string]any {
	return map[string]any{"Pos": []any{c.o.X, c.o.Y, c.o.Z}, "Age": int16(c.o.Age), "Value": int16(c.o.Value), "Count": int32(c.o.Count)}
}

// --- モブ ---

type cmdMob struct {
	s *Server
	m *mob.Mob
}

func (c cmdMob) ID() int32      { return c.m.ID }
func (c cmdMob) UUID() [16]byte { return c.m.UUID }
func (c cmdMob) Type() string   { return c.m.T.Name }
func (c cmdMob) Name() string {
	return lang.Format("entity."+strings.Replace(c.m.T.Name, ":", ".", 1), "", nil) // entity.minecraft.pig
}
func (c cmdMob) DisplayName() command.Msg {
	return entityDisplayName(c.Name(), c.m.T.Name, c.m.UUID, "")
}
func (c cmdMob) Pos() command.Vec3        { return command.Vec3{X: c.m.X, Y: c.m.Y, Z: c.m.Z} }
func (c cmdMob) Rot() (float32, float32)  { return c.m.Yaw, c.m.Pitch }
func (c cmdMob) EyeHeight() float64       { return float64(c.m.Dims[2]) }
func (c cmdMob) Alive() bool              { return c.m.IsAlive() }
func (c cmdMob) Size() (float64, float64) { return float64(c.m.Dims[0]), float64(c.m.Dims[1]) }
func (c cmdMob) TeleportTo(x, y, z float64, yaw, pitch float32) {
	c.m.SetPos(x, y, z)
	c.m.SetYawPitch(yaw, pitch)
}
func (c cmdMob) Tags() []string          { return c.s.tagList(c.m.UUID) }
func (c cmdMob) AddTag(t string) bool    { return c.s.addTag(c.m.UUID, t) }
func (c cmdMob) RemoveTag(t string) bool { return c.s.removeTag(c.m.UUID, t) }

// Kill は LivingEntity.kill(generic_kill で Float.MAX_VALUE のダメージ)。
func (c cmdMob) Kill() {
	c.m.Hurt(mob.DamageSource{Type: "minecraft:generic_kill"}, math.MaxFloat32)
}
func (c cmdMob) AsPlayer() command.Player { return nil }
func (c cmdMob) NBT() map[string]any {
	return map[string]any{"Pos": []any{c.m.X, c.m.Y, c.m.Z}, "Health": c.m.Health}
}

// --- エンジン(/ne) ---

type cmdEngine struct{ s *Server }

func (e cmdEngine) Name() string { return e.s.current().Name() }

func (e cmdEngine) UseCPU(cpu bool) {
	e.s.useCPU = cpu || e.s.main == e.s.cpu
	e.s.Logs.Info("エンジン: %s", e.s.current().Name())
}

func (e cmdEngine) Compare(on bool) {
	e.s.compare = on
	e.s.Logs.Info("比較モード: %v", on)
}

func (e cmdEngine) Stats() string {
	st := e.s.snapshot()
	return fmt.Sprintf("TPS %.1f / MSPT %.2fms / エンジン %s %.2fms", st.TPS, st.MSPT, st.Engine, st.EngineMs)
}

// --- Enchantable(/enchant 用)---

// MainHand は手に持っているアイテムの名前と付いているエンチャント(id の一覧)。空なら ok=false。
func (c cmdPlayer) MainHand() (item string, enchants []string, ok bool) {
	st := c.p.inv[36+c.p.held]
	if st.empty() {
		return "", nil, false
	}
	for _, e := range parseEnch(st.ench) {
		enchants = append(enchants, e.id)
	}
	return item0(st.id), enchants, true
}

func item0(id int32) string { return item.Name(id) }

// Enchant は手のアイテムにエンチャントを付ける(同じものがあれば置き換える)。
func (c cmdPlayer) Enchant(id string, level int) {
	slot := 36 + c.p.held
	st := c.p.inv[slot]
	list := parseEnch(st.ench)
	found := false
	for i := range list {
		if list[i].id == id {
			list[i].level, found = int32(level), true
		}
	}
	if !found {
		list = append(list, enchEntry{id, int32(level)})
	}
	st.ench = formatEnch(list)
	c.p.inv[slot] = st
	c.p.sendInventory()
}

// ConsolePos はコンソール(と RCON)の実行位置:ワールドのスポーン地点のブロックの角。
func (e cmdEnv) ConsolePos() command.Vec3 {
	x, y, z := e.s.spawnPoint()
	return command.Vec3{X: math.Floor(x), Y: math.Floor(y), Z: math.Floor(z)}
}

// Transfer は ClientboundTransferPacket(/transfer)。
var pTransfer = vanilla.Packet("play", "clientbound", "transfer")

func (c cmdPlayer) Transfer(host string, port int) {
	pk := proto.NewPacket(pTransfer)
	pk.String(host)
	pk.VarInt(int32(port))
	c.p.send(pk.Frame())
}

// itemEntityName は ItemEntity.getName(アイテムの表示名)。名前のないスタックだけ "Item"。
func itemEntityName(id string) string {
	n := strings.TrimPrefix(id, "minecraft:")
	for _, k := range []string{"item.minecraft." + n, "block.minecraft." + n} {
		if lang.Has(k) {
			return lang.Format(k, k, nil)
		}
	}
	return "Item"
}

var pSetCamera = vanilla.Packet("play", "clientbound", "set_camera")

// SetCamera は ServerPlayer.setCamera: 対象の位置へ飛び(自分の向きのまま)、ClientboundSetCameraPacket を送る。
// 対象が nil のときは自分自身をカメラに戻す。
func (c cmdPlayer) SetCamera(target command.Entity) {
	p := c.p
	id := p.eid
	if target != nil {
		pos := target.Pos()
		c.TeleportTo(pos.X, pos.Y, pos.Z, p.yaw, p.pitch)
		id = target.ID()
	}
	pk := proto.NewPacket(pSetCamera)
	pk.VarInt(id)
	p.send(pk.Frame())
}
