package server

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/level"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/surface"
)

// サバイバルの基本: 体力・空腹(FoodData)・落下ダメージ・餓死・死亡とリスポーン。
// 未対応: 防具の軽減・エンチャント・ポーション効果・モブからのダメージ・溺れ・溶岩/火・窒息・奈落。

var (
	pSetHealth   = vanilla.Packet("play", "clientbound", "set_health")
	pCombatKill  = vanilla.Packet("play", "clientbound", "player_combat_kill")
	pDamageEvent = vanilla.Packet("play", "clientbound", "damage_event")
	pRespawn     = vanilla.Packet("play", "clientbound", "respawn")
	pClientCmd   = vanilla.Packet("play", "serverbound", "client_command")
	pPlayerCmd   = vanilla.Packet("play", "serverbound", "player_command")
	pUseItem     = vanilla.Packet("play", "serverbound", "use_item")
	pEntityEvent = vanilla.Packet("play", "clientbound", "entity_event")
)

type survival struct {
	health         float32
	food           int32
	saturation     float32
	exhaustion     float32
	foodTimer      int
	fallDistance   float64
	invulnerable   int     // invulnerableTime
	lastHurt       float32 // lastHurt
	dead           bool
	sprinting      bool
	lastFood       int32
	lastSaturation float32
	lastHealth     float32
	useSlot        int // 食べている/飲んでいるスロット(-1 で使っていない)
	useLeft        int // useItemRemaining
}

func newSurvival() survival {
	return survival{health: 20, food: 20, saturation: 5, lastHealth: -1, useSlot: -1}
}

// writeSpawnInfo は CommonPlayerSpawnInfo。
func (s *Server) writeSpawnInfo(w *proto.W, p *Player) {
	w.VarInt(registry.OverworldIndex)
	w.String("minecraft:overworld")
	w.I64(surface.ObfuscateSeed(s.cfg.Seed)) // BiomeManager.obfuscateSeed(クライアントのバイオームのぼかしに使う)
	w.I8(int8(p.gamemode))
	w.I8(-1) // 前のゲームモードなし
	w.Bool(false)
	w.Bool(false)
	w.Bool(false) // 最後に死んだ場所なし
	w.VarInt(0)
	w.VarInt(level.SeaLevel + 1)
}

func (p *Player) invulnerableMode() bool { return p.gamemode == 1 || p.gamemode == 3 }

func (p *Player) addExhaustion(f float32) {
	if p.invulnerableMode() {
		return
	}
	p.sv.exhaustion = min(p.sv.exhaustion+f, 40)
}

// tickFood は FoodData.tick と、体力の変化の送信。
func (s *Server) tickSurvival(p *Player) {
	sv := &p.sv
	if sv.dead {
		return
	}
	if sv.invulnerable > 0 {
		sv.invulnerable--
	}
	s.tickUsing(p)
	if !p.invulnerableMode() {
		diff := s.world.difficulty
		if sv.exhaustion > 4 {
			sv.exhaustion -= 4
			if sv.saturation > 0 {
				sv.saturation = max(sv.saturation-1, 0)
			} else if diff != 0 {
				sv.food = max(sv.food-1, 0)
			}
		}
		hurt := sv.health > 0 && sv.health < 20
		switch {
		case sv.saturation > 0 && hurt && sv.food >= 20:
			sv.foodTimer++
			if sv.foodTimer >= 10 {
				f := min(sv.saturation, 6)
				p.heal(f / 6)
				p.addExhaustion(f)
				sv.foodTimer = 0
			}
		case sv.food >= 18 && hurt:
			sv.foodTimer++
			if sv.foodTimer >= 80 {
				p.heal(1)
				p.addExhaustion(6)
				sv.foodTimer = 0
			}
		case sv.food <= 0:
			sv.foodTimer++
			if sv.foodTimer >= 80 {
				if sv.health > 10 || diff == 3 || (sv.health > 1 && diff == 2) {
					s.hurt(p, "minecraft:starve", 1)
				}
				sv.foodTimer = 0
			}
		default:
			sv.foodTimer = 0
		}
	}
	if sv.health != sv.lastHealth || sv.food != sv.lastFood || sv.saturation != sv.lastSaturation {
		p.sendHealth()
	}
}

func (p *Player) heal(f float32) {
	if p.sv.health > 0 {
		p.sv.health = min(p.sv.health+f, 20)
	}
}

func (p *Player) sendHealth() {
	sv := &p.sv
	sv.lastHealth, sv.lastFood, sv.lastSaturation = sv.health, sv.food, sv.saturation
	pk := proto.NewPacket(pSetHealth)
	pk.F32(sv.health)
	pk.VarInt(sv.food)
	pk.F32(sv.saturation)
	p.send(pk.Frame())
}

// hurt は LivingEntity.hurtServer(防具・効果の軽減はまだ)。
func (s *Server) hurt(p *Player, damageType string, amount float32) bool {
	sv := &p.sv
	if sv.dead || p.invulnerableMode() || amount <= 0 {
		return false
	}
	if float32(sv.invulnerable) > 10 {
		if amount <= sv.lastHurt {
			return false
		}
		amount, sv.lastHurt = amount-sv.lastHurt, amount
	} else {
		sv.lastHurt = amount
		sv.invulnerable = 20
	}
	sv.health = max(sv.health-amount, 0)
	ev := proto.NewPacket(pDamageEvent)
	ev.VarInt(p.eid)
	ev.VarInt(registry.Entries["minecraft:damage_type"][damageType])
	ev.VarInt(0) // 原因の実体なし
	ev.VarInt(0)
	ev.Bool(false)
	s.broadcastJoined(ev.Frame())
	if sv.health <= 0 {
		s.die(p, damageType)
	}
	return true
}

var deathMessage = map[string]string{
	"minecraft:fall":   "death.attack.fall",
	"minecraft:starve": "death.attack.starve",
}

// die は ServerPlayer.die:死亡画面を出し、持ち物をばらまき、全員に死亡メッセージを出す。
func (s *Server) die(p *Player, damageType string) {
	p.sv.dead = true
	p.sendHealth()
	key := deathMessage[damageType]
	if key == "" {
		key = "death.attack.generic"
	}
	msg := command.Msg{"translate": key, "with": []any{command.Msg{"text": p.name}}}
	pk := proto.NewPacket(pCombatKill)
	pk.VarInt(p.eid)
	pk.Write(command.Encode(msg))
	p.send(pk.Frame())
	s.broadcast(systemChat(msg))
	// 持ち物をばらまく(Inventory.dropAll、throwRandomly)
	for i := range p.inv {
		if i == 0 || p.inv[i].empty() {
			continue
		}
		s.dropFromPlayerRandom(p, p.inv[i])
		p.inv[i] = stack{}
	}
	if !p.carried.empty() {
		s.dropFromPlayerRandom(p, p.carried)
		p.carried = stack{}
	}
	p.sendInventory()
	s.Logs.Info("%s が死にました(%s)", p.name, damageType)
}

// respawn は client_command の PERFORM_RESPAWN。
func (s *Server) respawn(p *Player) {
	if !p.sv.dead {
		return
	}
	p.sv = newSurvival()
	p.x, p.y, p.z = s.spawnPoint()
	pk := proto.NewPacket(pRespawn)
	s.writeSpawnInfo(pk, p)
	pk.I8(0)
	p.send(pk.Frame())
	ab := proto.NewPacket(proto.PAbilities)
	ab.I8(abilitiesFor(p.gamemode))
	ab.F32(0.05)
	ab.F32(0.1)
	p.send(ab.Frame())
	p.sendInventory()
	p.sendHealth()
	p.teleport()
}

// checkFall は ServerPlayer.doCheckFallDamage → Entity.checkFallDamage(移動パケットごと)。
func (s *Server) checkFall(p *Player, dy float64, onGround bool) {
	sv := &p.sv
	if sv.dead || p.gamemode == 3 {
		return
	}
	bx, by, bz := int(math.Floor(p.x)), int(math.Floor(p.y)), int(math.Floor(p.z))
	in := blockstate.States[s.level.Get(bx, by, bz)]
	if in.Fluid != nil && in.Fluid.Type != "" && !isLava(in.Fluid.Type) {
		sv.fallDistance = 0 // 水の中
		return
	}
	switch in.Block {
	case "minecraft:ladder", "minecraft:vine", "minecraft:scaffolding", "minecraft:cobweb", "minecraft:powder_snow":
		sv.fallDistance = 0
		return
	}
	if dy < 0 {
		sv.fallDistance -= float64(float32(dy))
	}
	if !onGround {
		return
	}
	if sv.fallDistance > 0 {
		below := blockstate.States[s.level.Get(bx, int(math.Floor(p.y-0.2)), bz)].Block
		mult := float32(1)
		switch below {
		case "minecraft:hay_block", "minecraft:honey_block":
			mult = 0.2
		case "minecraft:slime_block":
			mult = 0 // 跳ね返る(しゃがむと普通に落ちるが、跳ね返り自体はクライアント)
			if p.sneak {
				mult = 1
			}
		default:
			if len(below) > 4 && below[len(below)-4:] == "_bed" {
				mult = 0.5
			}
		}
		// LivingEntity.calculateFallDamage: floor((距離 + 1e-6 - 安全距離 3) × 倍率 × 属性 1)
		dmg := int(math.Floor((sv.fallDistance + 1e-6 - 3) * float64(mult) * 1))
		if dmg > 0 && !p.invulnerableMode() {
			s.hurt(p, "minecraft:fall", float32(dmg))
		}
	}
	sv.fallDistance = 0
}

func isLava(t string) bool { return len(t) >= 4 && (t[len(t)-4:] == "lava") }

// afterMove は handleMovePlayer の後半(落下・ジャンプ・移動の空腹)。
func (s *Server) afterMove(p *Player, dx, dy, dz float64, wasOnGround, onGround bool) {
	if wasOnGround && !onGround && dy > 0 { // jumpFromGround
		if p.sv.sprinting {
			p.addExhaustion(0.2)
		} else {
			p.addExhaustion(0.05)
		}
	}
	if onGround && p.sv.sprinting { // checkMovementStatistics(走り)
		if i := int(math.Round(math.Sqrt(dx*dx+dz*dz) * 100)); i > 0 {
			p.addExhaustion(0.1 * float32(i) * 0.01)
		}
	}
	s.checkFall(p, dy, onGround)
}

// useItem は ServerboundUseItemPacket → Item.use(食べ物・飲み物だけ。弓・盾などは未対応)。
func (s *Server) useItem(p *Player, hand int32) {
	slot := 36 + p.held
	if hand == 1 {
		slot = 45
	}
	st := p.inv[slot]
	if st.empty() || p.sv.dead || p.gamemode == 3 {
		return
	}
	ticks := item.UseTicks(st.id)
	if ticks <= 0 {
		return
	}
	if _, _, always, ok := item.Food(st.id); ok {
		// Player.canEat: 無敵(クリエイティブ)・いつでも食べられる・お腹が減っている
		if !(p.gamemode == 1 || always || p.sv.food < 20) {
			return
		}
	}
	p.sv.useSlot, p.sv.useLeft = slot, ticks
}

func (p *Player) stopUsing() { p.sv.useSlot = -1 }

// tickUsing は LivingEntity.updateUsingItem → completeUsingItem。
func (s *Server) tickUsing(p *Player) {
	sv := &p.sv
	if sv.useSlot < 0 {
		return
	}
	if sv.useSlot != 45 && sv.useSlot != 36+p.held {
		p.stopUsing()
		return
	}
	st := p.inv[sv.useSlot]
	if st.empty() {
		p.stopUsing()
		return
	}
	sv.useLeft--
	if sv.useLeft > 0 {
		return
	}
	slot := sv.useSlot
	p.stopUsing()
	ev := proto.NewPacket(pEntityEvent) // 9 = 使い終わった
	ev.I32(p.eid)
	ev.I8(9)
	p.send(ev.Frame())
	// Consumable.onConsume → FoodProperties.onConsume → FoodData.eat
	if n, sat, _, ok := item.Food(st.id); ok {
		sv.food = min(max(sv.food+n, 0), 20)
		sv.saturation = min(max(sv.saturation+sat, 0), float32(sv.food))
	}
	// 効果(金のリンゴの再生など)は効果の仕組みがまだないので未対応
	if p.gamemode == 1 { // 無限の素材なら減らさない
		return
	}
	rem := item.UseRemainder(st.id)
	if rem == 0 {
		rem = item.Remainder(st.id) // 牛乳・ハチミツ入りの瓶などの容器
	}
	st.n--
	if st.n <= 0 {
		st = stack{}
	}
	p.inv[slot] = st
	if rem != 0 {
		r := stack{rem, 1}
		if st.empty() {
			p.inv[slot] = r
		} else if !p.addToInventory(&r) {
			s.dropFromPlayer(p, r, false)
		}
	}
	p.sendInventory()
}
