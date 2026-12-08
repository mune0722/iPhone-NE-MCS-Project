package server

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/placement"
	"math"
	mrand "math/rand/v2"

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
	swimming       bool  // Entity.isSwimming(共有フラグ 4)
	fallFlying     bool  // 共有フラグ 7
	fallFlyTicks   int   // LivingEntity.fallFlyTicks
	lastPose       int32 // 最後に送った Pose(DATA_POSE)
	lastFood       int32
	lastSaturation float32
	lastHealth     float32
	useSlot        int   // 食べている/飲んでいるスロット(-1 で使っていない)
	useLeft        int   // useItemRemaining
	air            int32 // getAirSupply(最大 300)
	fireTicks      int32 // remainingFireTicks
	lastAir        int32
	lastFlags      int8
	effects        map[string]*effect
	attrs          map[string]map[string]modifier // 属性 → 修飾子の id → 値
	attrBases      map[string]float64             // /attribute base set で変えた基本値
	absorption     float32
	lastAbsorption float32
	tickCount      int
	xpLevel        int32
	xpProgress     float32
	xpTotal        int32
	xpSeed         int32 // Player.enchantmentSeed(エンチャント台の抽選の種。XpSeed)
	xpSeedOK       bool
	takeXpDelay    int
	lastLevelUp    int64
	known          [3]float64     // ServerPlayer.lastKnownClientMovement(最後の移動パケットの差)
	gotMove        bool           // receivedMovementThisTick
	lastLiving     int8           // 最後に送った DATA_LIVING_ENTITY_FLAGS
	spinTicks      int            // autoSpinAttackTicks(激流)
	cooldowns      map[string]int // ItemCooldowns(グループ → 終わる cdTick)
	cdTick         int            // ItemCooldowns.tickCount
	startSound     bool           // CrossbowItem.startSoundPlayed
	midSound       bool           // CrossbowItem.midLoadSoundPlayed
	lastXp         int32
	lastXpLevel    int32
	lastXpProgress float32
}

func newSurvival() survival {
	return survival{health: 20, food: 20, saturation: 5, lastHealth: -1, useSlot: -1, air: 300, lastAir: 300, fireTicks: -20, lastXp: -1}
}

// writeSpawnInfo は CommonPlayerSpawnInfo。
func (s *Server) writeSpawnInfo(w *proto.W, p *Player) {
	w.VarInt(registry.OverworldIndex)
	w.String("minecraft:overworld")
	w.I64(surface.ObfuscateSeed(s.cfg.Seed)) // BiomeManager.obfuscateSeed(クライアントのバイオームのぼかしに使う)
	w.VarInt(int32(p.gamemode))              // GameType.STREAM_CODEC(idMapper = VarInt)
	w.VarInt(0)                              // 前のゲームモード: OPTIONAL_VAR_INT(なし = 0、あれば id+1)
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
	sv.tickCount++
	if !sv.gotMove { // ServerGamePacketListenerImpl.tick: この tick に移動パケットがなければ既知の動きは 0
		sv.known = [3]float64{}
	}
	sv.gotMove = false
	s.tickDelayedDig(p)
	if sv.invulnerable > 0 {
		sv.invulnerable--
	}
	s.tickEffects(p)
	if sv.dead {
		return
	}
	if sv.takeXpDelay > 0 {
		sv.takeXpDelay--
	}
	s.tickUsing(p)
	s.syncUseFlags(p)
	s.tickCooldowns(p)
	if sv.spinTicks > 0 { // LivingEntity.aiStep: autoSpinAttackTicks--
		sv.spinTicks--
	}
	s.tickEnvironment(p)
	if sv.dead {
		return
	}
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
		hurt := sv.health > 0 && sv.health < p.maxHealth()
		regen := hurt && s.rules.Bool("natural_health_regeneration")
		switch {
		case sv.saturation > 0 && regen && sv.food >= 20:
			sv.foodTimer++
			if sv.foodTimer >= 10 {
				f := min(sv.saturation, 6)
				p.heal(f / 6)
				p.addExhaustion(f)
				sv.foodTimer = 0
			}
		case sv.food >= 18 && regen:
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
	if sv.xpTotal != sv.lastXp || sv.xpLevel != sv.lastXpLevel || sv.xpProgress != sv.lastXpProgress {
		p.sendExperience()
	}
}

func (p *Player) heal(f float32) {
	if p.sv.health > 0 {
		p.sv.health = min(p.sv.health+f, p.maxHealth())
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
	return s.hurtSrc(p, damageType, amount, nil)
}

// dmgSrc は DamageSource の原因のエンティティ(矢・三叉槍などの飛び道具を撃った者)。
type dmgSrc struct {
	cause, direct  int32   // 原因・直接の原因のエンティティ番号(0 なし)
	causeName      string  // 死亡メッセージに入れる原因の名前
	causeTr        string  // 原因が名前のない実体のときの翻訳キー
	projVX, projVZ float64 // 直接の原因が飛び道具のとき、その速度(ノックバックの向き)
	projectile     bool
	pierce         bool // 貫通する矢(盾を無視する)
	hasPos         bool
	x, y, z        float64 // 発生源の位置(盾の向きの判定に使う)
	livingCause    bool    // 原因が生き物(プレイヤー以外): ダメージが難易度で変わる(when_caused_by_living_non_player)
	melee          bool    // 直接殴られた(その位置と逆へ knockback 0.4)
	disableSecs    float32 // 攻撃者の武器が盾を使えなくする秒数(斧)
}

// hurtSrc は hurt に原因のエンティティを付けたもの(LivingEntity.hurtServer のダメージの原因・ノックバック)。
func (s *Server) hurtSrc(p *Player, damageType string, amount float32, src *dmgSrc) bool {
	sv := &p.sv
	dt := damageTypes[damageType]
	if src != nil && src.livingCause { // Player.hurtServer の難易度による補正
		switch s.world.difficulty {
		case 0:
			amount = 0
		case 1:
			amount = min(amount/2+1, amount)
		case 3:
			amount = amount * 3 / 2
		}
	}
	if sv.dead || amount <= 0 || (p.invulnerableMode() && !dt.bypass) { // Player.hurtServer の abilities.invulnerable
		return false
	}
	if dt.fire && p.hasEffect("minecraft:fire_resistance") {
		return false
	}
	// ゲームルール: 種類ごとのダメージの入り切り
	switch {
	case damageType == "minecraft:fall" && !s.rules.Bool("fall_damage"),
		dt.fire && !s.rules.Bool("fire_damage"),
		damageType == "minecraft:drown" && !s.rules.Bool("drowning_damage"),
		damageType == "minecraft:freeze" && !s.rules.Bool("freeze_damage"):
		return false
	}
	s.stopSleepInBed(p, true, true) // LivingEntity.hurtServer: 起こされる(その後の無敵時間で無効になっても起きる)
	blocked := s.applyItemBlocking(p, damageType, amount, src)
	amount -= blocked
	wasBlocked := blocked > 0
	if wasBlocked && src != nil && src.disableSecs > 0 { // 攻撃者の武器による盾の無効化
		s.disableShield(p, src.disableSecs)
	}
	if mob.DamageIs("damages_helmet", damageType) && !p.inv[5].empty() { // LivingEntity.hurtServer: 頭の防具を傷め(doHurtEquipment HEAD)、ダメージは 0.75 倍
		s.hurtHelmet(p, damageType, amount)
		amount *= 0.75
	}
	rem := amount // 防具などの軽減の前(盾で受け止めた後)の量: 戻り値とノックバックの判定に使う
	if float32(sv.invulnerable) > 10 {
		if amount <= sv.lastHurt {
			return false
		}
		amount, sv.lastHurt = amount-sv.lastHurt, amount
	} else {
		sv.lastHurt = amount
		sv.invulnerable = 20
	}
	amount = s.damageAfterArmor(p, damageType, amount) // LivingEntity.getDamageAfterArmorAbsorb
	// getDamageAfterMagicAbsorb: 耐性(#bypasses_effects・#bypasses_resistance は除く、防護のエンチャントは未対応)
	if r := sv.effects["minecraft:resistance"]; r != nil && damageType != "minecraft:starve" && damageType != "minecraft:out_of_world" && damageType != "minecraft:generic_kill" {
		amount = max(amount*float32(25-(r.amp+1)*5)/25, 0)
	}
	// getDamageAfterMagicAbsorb の続き: amount <= 0 なら 0、#bypasses_enchantments でなければ防護エンチャント(CombatRules.getDamageAfterMagicAbsorb)
	if amount <= 0 {
		amount = 0
	} else if !mob.DamageIs("bypasses_enchantments", damageType) {
		if f := p.damageProtection(damageType); f > 0 {
			amount *= 1 - min(max(f, 0), 20)/25
		}
	}
	// 衝撃吸収(Player.actuallyHurt)
	after := max(amount-sv.absorption, 0)
	p.setAbsorption(sv.absorption - (amount - after))
	amount = after
	sv.health = max(sv.health-amount, 0)
	p.addExhaustion(dt.exhaustion) // Player.actuallyHurt
	if wasBlocked {                // 受け止めたときはダメージの演出の代わりに盾の音(BlocksAttacks.onBlocked)
		s.shieldBlockSound(p)
	} else {
		ev := proto.NewPacket(pDamageEvent)
		ev.VarInt(p.eid)
		ev.VarInt(registry.Entries["minecraft:damage_type"][damageType])
		if src != nil { // sourceCauseId + 1・sourceDirectId + 1
			ev.VarInt(src.cause + 1)
			ev.VarInt(src.direct + 1)
		} else {
			ev.VarInt(0) // 原因の実体なし
			ev.VarInt(0)
		}
		ev.Bool(false)
		s.broadcastJoined(ev.Frame())
	}
	// LivingEntity.hurtServer: #no_knockback でなく、受け止め切っていなければ、飛び道具はその進む向きと逆(= 撃った側)へ knockback(0.4)
	if src != nil && src.projectile && !mob.DamageIs("no_knockback", damageType) && !(wasBlocked && rem <= 0) {
		s.playerKnockback(p, 0.4, -src.projVX, -src.projVZ)
	}
	if src != nil && src.melee && !mob.DamageIs("no_knockback", damageType) && !(wasBlocked && rem <= 0) { // 殴った相手の位置から離れる向きへ
		s.playerKnockback(p, 0.4, src.x-p.x, src.z-p.z)
	}
	if sv.health <= 0 {
		if !s.checkTotemDeathProtection(p, damageType) {
			s.die(p, damageType, src)
		}
	}
	return !wasBlocked || rem > 0 // 完全に受け止めたら false(矢はここで跳ね返る)
}

// damageTypes は data/minecraft/damage_type の exhaustion と message_id(使うものだけ)。
var damageTypes = map[string]struct {
	exhaustion float32
	msg        string
	bypass     bool // #bypasses_invulnerability(クリエイティブでも効く)
	fire       bool // #is_fire
}{
	// 防具を貫通するもの(#bypasses_armor)は bypassesArmor を見る
	"minecraft:fall":           {0, "death.fell.accident.generic", false, false}, // fall_variants(はしご・ツタなどの言い分けは未対応)
	"minecraft:starve":         {0, "death.attack.starve", false, false},
	"minecraft:drown":          {0, "death.attack.drown", false, false},
	"minecraft:outside_border": {0, "death.attack.outsideBorder", false, false}, // 防具貫通などの扱いは未確認
	"minecraft:lava":           {0.1, "death.attack.lava", false, true},
	"minecraft:on_fire":        {0, "death.attack.onFire", false, true},
	"minecraft:in_fire":        {0.1, "death.attack.inFire", false, true},
	"minecraft:out_of_world":   {0, "death.attack.outOfWorld", true, false},
	"minecraft:generic_kill":   {0, "death.attack.genericKill", true, false},
	"minecraft:magic":          {0, "death.attack.magic", false, false},
	"minecraft:wither":         {0, "death.attack.wither", false, false},
	"minecraft:explosion":      {0.1, "death.attack.explosion", false, false},
	"minecraft:stalagmite":     {0, "death.attack.stalagmite", false, false},
	"minecraft:falling_anvil":  {0.1, "death.attack.anvil", false, false},
	"minecraft:falling_block":  {0.1, "death.attack.fallingBlock", false, false},
	"minecraft:arrow":          {0.1, "death.attack.arrow", false, false},
	"minecraft:trident":        {0.1, "death.attack.trident", false, false},
	"minecraft:thrown":         {0.1, "death.attack.thrown", false, false},
	"minecraft:player_attack":  {0.1, "death.attack.player", false, false},
	"minecraft:mob_attack":     {0.1, "death.attack.mob", false, false},
	"minecraft:ender_pearl":    {0, "death.fell.accident.generic", false, false}, // fall_variants
}

// die は ServerPlayer.die:死亡画面を出し、持ち物をばらまき、全員に死亡メッセージを出す。
func (s *Server) die(p *Player, damageType string, src *dmgSrc) {
	p.sv.dead = true
	s.stopSleepInBed(p, true, true) // LivingEntity.die
	p.sendHealth()
	key := damageTypes[damageType].msg
	if key == "" {
		key = "death.attack.generic"
	}
	with := []any{command.Msg{"text": p.name}}
	if src != nil && src.causeName != "" { // DamageSource.getLocalizedDeathMessage: 原因(なければ直接の原因)の名前が入る
		with = append(with, command.Msg{"text": src.causeName})
	} else if src != nil && src.causeTr != "" {
		with = append(with, command.Msg{"translate": src.causeTr})
	}
	msg := command.Msg{"translate": key, "with": with}
	show := s.rules.Bool("show_death_messages")
	shown := command.Msg{"text": ""}
	if show {
		shown = msg
	}
	pk := proto.NewPacket(pCombatKill)
	pk.VarInt(p.eid)
	pk.Write(command.Encode(shown))
	p.send(pk.Frame())
	if show {
		s.broadcast(systemChat(msg))
	}
	p.closeMenu(false)
	keep := s.rules.Bool("keep_inventory") || p.gamemode == 3
	p.keptInv = keep
	// 経験値を落とす(Player.getBaseExperienceReward: レベル×7、最大 100)
	if p.gamemode != 3 && !keep {
		if xp := min(int(p.sv.xpLevel)*7, 100); xp > 0 {
			s.awardExperience(p.x, p.y, p.z, xp)
		}
	}
	// 持ち物をばらまく(Inventory.dropAll、throwRandomly)。keep_inventory ならそのまま残る
	for i := range p.inv {
		if keep {
			break
		}
		if i == 0 || p.inv[i].empty() {
			continue
		}
		s.dropFromPlayerRandom(p, p.inv[i])
		p.inv[i] = stack{}
	}
	if !p.carried.empty() && !keep {
		s.dropFromPlayerRandom(p, p.carried)
		p.carried = stack{}
	}
	p.sendInventory()
	s.Logs.Info("%s", plain(msg)) // バニラと同じく死亡メッセージをログに
}

// respawn は client_command の PERFORM_RESPAWN。
func (s *Server) respawn(p *Player) {
	if !p.sv.dead {
		return
	}
	old := p.sv
	p.sv = newSurvival()
	if p.keptInv { // ServerPlayer.restoreFrom: keep_inventory なら経験値を引き継ぐ
		p.sv.xpLevel, p.sv.xpProgress, p.sv.xpTotal = old.xpLevel, old.xpProgress, old.xpTotal
	}
	p.keptInv = false
	p.sleepCount = 0
	p.x, p.y, p.z = s.spawnPoint()
	if p.respawn != nil { // findRespawnPositionAndUseSpawnBlock
		if v, yaw, pitch, ok := s.findRespawn(p.respawn); ok {
			p.x, p.y, p.z, p.yaw, p.pitch = v.x, v.y, v.z, yaw, pitch
		} else {
			p.respawn = nil // ベッドがなくなっていた: 設定を消し、メッセージの合図(NO_RESPAWN_BLOCK_AVAILABLE)を送る
			p.send(gameEvent(0, 0))
		}
	}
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
	in := blockstate.States[s.peekBlock(bx, by, bz)]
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
		// Block.fallOn(足元 = getOnPos)→ Entity.causeFallDamage
		fx, fy, fz := bx, int(math.Floor(p.y-0.2)), bz
		plan := s.fallOnBlock(fx, fy, fz, s.playerFallEntity(p), sv.fallDistance)
		if plan.PreSound != "" {
			s.playSound(plan.PreSound, 7, p.x, p.y, p.z, plan.PreVol, plan.PrePitch)
		}
		if plan.EntityEvent != 0 {
			s.broadcastEntityEvent(p.eid, plan.EntityEvent)
		}
		if plan.Cause && s.playerCauseFall(p, plan) && plan.PostSound != "" {
			s.playSound(plan.PostSound, 7, p.x, p.y, p.z, plan.PostVol, plan.PostPitch)
		}
	}
	sv.fallDistance = 0
}

// playerCauseFall は LivingEntity.causeFallDamage(calculateFallDamage → 音 → hurt)。ダメージが入ったら true。
func (s *Server) playerCauseFall(p *Player, plan placement.FallPlan) bool {
	// LivingEntity.calculateFallDamage: floor((距離 + 1e-6 - 安全距離 3) × 倍率 × 属性 1)
	dmg := int(math.Floor((plan.Dist + 1e-6 - p.attrValue("minecraft:safe_fall_distance")) * float64(plan.Mult) * p.attrValue("minecraft:fall_damage_multiplier")))
	if dmg <= 0 || p.invulnerableMode() {
		return false
	}
	typ := plan.DamageType
	if typ == "" {
		typ = "minecraft:fall"
	}
	snd := "minecraft:entity.generic.small_fall"
	if dmg > 4 {
		snd = "minecraft:entity.generic.big_fall"
	}
	s.playSound(snd, 7, p.x, p.y, p.z, 1, 1) // getFallDamageSound
	s.hurt(p, typ, float32(dmg))
	return true
}

func isLava(t string) bool { return len(t) >= 4 && (t[len(t)-4:] == "lava") }

// afterMove は handleMovePlayer の後半(落下・ジャンプ・移動の空腹)。
func (s *Server) afterMove(p *Player, dx, dy, dz float64, wasOnGround, onGround bool) {
	p.sv.known, p.sv.gotMove = [3]float64{dx, dy, dz}, true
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
	if p.onCooldown(itemNames[st.id]) { // ServerPlayerGameMode.useItem: クールダウン中は使えない
		return
	}
	if throwableKind(itemNames[st.id]) >= 0 { // 雪玉・卵・エンダーパール
		s.useThrowable(p, slot, st)
		return
	}
	if chargeItem(itemNames[st.id]) { // 弓・弩・三叉槍・盾
		s.useCharge(p, slot, st)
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
	if chargeItem(itemNames[st.id]) { // 弓などは離したときに発動する(使い終わりはない)
		if itemNames[st.id] == "minecraft:crossbow" {
			s.crossbowTick(p, sv.useSlot)
		}
		if sv.useLeft <= 0 {
			p.stopUsing()
		}
		return
	}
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
	s.applyConsumeEffects(p, st.id)             // 金のリンゴの効果・牛乳など
	if itemNames[st.id] == "minecraft:potion" { // PotionContents.onConsume(ConsumableListener)
		scale := float32(1)
		if v, ok := st.getComp("minecraft:potion_duration_scale"); ok {
			scale, _ = numF32(v)
		}
		s.applyPotionContents(p, st, scale)
	}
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
		r := stack{id: rem, n: 1}
		if st.empty() {
			p.inv[slot] = r
		} else if !p.addToInventory(&r) {
			s.dropFromPlayer(p, r, false)
		}
	}
	p.sendInventory()
}

const (
	maxAir    = 300
	minWorldY = -64
)

// eyeHeight は立ち 1.62、しゃがみ 1.27(Avatar の姿勢ごとの目の高さ)。
func (p *Player) eyeHeight() float64 {
	if p.sleeping() {
		return float64(float32(0.2))
	}
	if p.sneak {
		return 1.27
	}
	return 1.62
}

// fluidHeight は FlowingFluid.getHeight(上が同じ液体なら 1、そうでなければ amount/9)。
func (s *Server) fluidHeight(x, y, z int, lava bool) (float64, bool) {
	f := blockstate.States[s.peekBlock(x, y, z)].Fluid
	if f == nil || f.Type == "" || isLava(f.Type) != lava {
		return 0, false
	}
	if a := blockstate.States[s.peekBlock(x, y+1, z)].Fluid; a != nil && a.Type != "" && isLava(a.Type) == lava {
		return 1, true
	}
	return float64(float32(f.Amount) / 9), true
}

// inFluid は当たり判定(0.6×1.8 を 0.001 縮めた箱)が液体に触れているか(Entity.updateFluidHeightAndDoFluidPushing)。
func (s *Server) inFluid(p *Player, lava bool) bool {
	const hw = 0.3 - 0.001
	minY, maxY := p.y+0.001, p.y+1.8-0.001
	for x := int(math.Floor(p.x - hw)); x < int(math.Ceil(p.x+hw)); x++ {
		for y := int(math.Floor(minY)); y < int(math.Ceil(maxY)); y++ {
			for z := int(math.Floor(p.z - hw)); z < int(math.Ceil(p.z+hw)); z++ {
				if h, ok := s.fluidHeight(x, y, z, lava); ok && float64(y)+h >= minY {
					return true
				}
			}
		}
	}
	return false
}

// eyeInWater は Entity.updateFluidOnEyes(目の高さ − 0.11111111 の位置が水の中か)。
func (s *Server) eyeInWater(p *Player) bool {
	eye := p.y + p.eyeHeight() - float64(float32(0.11111111))
	bx, by, bz := int(math.Floor(p.x)), int(math.Floor(eye)), int(math.Floor(p.z))
	if blockstate.States[s.peekBlock(bx, by, bz)].Block == "minecraft:bubble_column" {
		return false
	}
	h, ok := s.fluidHeight(bx, by, bz, false)
	return ok && float64(by)+h > eye
}

// tickEnvironment は Entity.baseTick / LivingEntity.baseTick の環境ダメージ(奈落・燃焼・溶岩・溺れ)。
func (s *Server) tickEnvironment(p *Player) {
	sv := &p.sv
	if p.gamemode == 3 { // スペクテイターは当たり判定がない(奈落だけは効く)
		if p.y < minWorldY-64 {
			s.hurt(p, "minecraft:out_of_world", 4)
		}
		return
	}
	inWater := s.inFluid(p, false)
	inLava := s.inFluid(p, true)
	// 燃焼
	if sv.fireTicks > 0 {
		if sv.fireTicks%20 == 0 && !inLava {
			s.hurt(p, "minecraft:on_fire", 1)
		}
		sv.fireTicks--
	}
	if inLava {
		if !p.invulnerableMode() {
			sv.fireTicks = max(sv.fireTicks, 15*20) // igniteForSeconds(15)
		}
		s.hurt(p, "minecraft:lava", 4)
		sv.fallDistance *= 0.5
	}
	if inWater || (p.invulnerableMode() && sv.fireTicks > 0) {
		sv.fireTicks = -20 // 水で消える(クリエイティブは燃え続けない)
	}
	if !inLava && !inWater && sv.fireTicks <= 0 && sv.fireTicks > -20 {
		sv.fireTicks = -20
	}
	// 奈落
	if p.y < minWorldY-64 {
		s.hurt(p, "minecraft:out_of_world", 4)
	}
	// 息
	if s.eyeInWater(p) {
		if !p.invulnerableMode() && !p.hasEffect("minecraft:water_breathing") && !p.hasEffect("minecraft:conduit_power") {
			sv.air-- // decreaseAirSupply(水中呼吸のエンチャントは未対応)
			if sv.air == -20 {
				sv.air = 0
				s.hurt(p, "minecraft:drown", 2)
			}
		}
	} else if sv.air < maxAir {
		sv.air = min(sv.air+4, maxAir) // increaseAirSupply
	}
	s.updateSwimming(p)
	s.updateFallFlying(p)
	s.sendSelfData(p)
}

// poseOf は Player.getDesiredPose(Pose の序数:STANDING 0・FALL_FLYING 1・SLEEPING 2・SWIMMING 3・CROUCHING 5)。
// 入る隙間があるかの確認(updatePlayerPose の canPlayerFitWithinBlocksAndEntitiesWhen)は未対応。
func poseOf(p *Player) int32 {
	switch {
	case p.sleeping():
		return 2
	case p.sv.swimming && p.gamemode != 3:
		return 3
	case p.sv.fallFlying:
		return 1
	case p.sneak:
		return 5 // 飛行中でないとき(abilities.flying は未追跡)
	}
	return 0
}

// updateSwimming は Entity.updateSwimming:泳いでいる間は走りかつ水の中、泳ぎ始めは水に潜って足元が水のとき。
func (s *Server) updateSwimming(p *Player) {
	sv := &p.sv
	if p.gamemode == 3 { // Player.isSwimming は観戦者では偽
		sv.swimming = false
		return
	}
	inWater := s.inFluid(p, false)
	if sv.swimming {
		sv.swimming = sv.sprinting && inWater
		return
	}
	under := s.eyeInWater(p) && inWater // isUnderWater
	if sv.sprinting && under {
		h, ok := s.fluidHeight(int(math.Floor(p.x)), int(math.Floor(p.y)), int(math.Floor(p.z)), false)
		sv.swimming = ok && h > 0
	}
}

// canGlideUsing は LivingEntity.canGlideUsing(glider を持ち、その装備欄にあり、次のダメージで壊れない)。glider を持つのはエリトラだけ。
func canGlideUsing(st stack, slot int) bool {
	if st.empty() || item.Name(st.id) != "minecraft:elytra" || slot != 6 {
		return false
	}
	max := item.MaxDamage(st.id)
	return !(max > 0 && st.dmg >= max-1) // nextDamageWillBreak
}

// canGlide は LivingEntity.canGlide。
func (s *Server) canGlide(p *Player) bool {
	if p.onGround || p.hasEffect("minecraft:levitation") {
		return false
	}
	for slot := 0; slot < len(p.inv); slot++ {
		if canGlideUsing(p.inv[slot], slot) {
			return true
		}
	}
	return false
}

// tryToStartFallFlying は Player.tryToStartFallFlying(player_command の START_FALL_FLYING)。
func (s *Server) tryToStartFallFlying(p *Player) bool {
	if !p.sv.fallFlying && s.canGlide(p) && !s.inFluid(p, false) && !s.inFluid(p, true) {
		p.sv.fallFlying = true
		return true
	}
	return false
}

// updateFallFlying は LivingEntity.updateFallFlying(滑空できなければやめる。10 tick ごと、2 回に 1 回、
// 滑空できる装備からランダムに 1 つ耐久を 1 減らす)と、tick の終わりの fallFlyTicks の数え直し。
func (s *Server) updateFallFlying(p *Player) {
	sv := &p.sv
	if sv.fallFlying {
		if !s.canGlide(p) {
			sv.fallFlying = false
		} else if i := sv.fallFlyTicks + 1; i%10 == 0 {
			if (i/10)%2 == 0 {
				var slots []int
				for slot := 0; slot < len(p.inv); slot++ {
					if canGlideUsing(p.inv[slot], slot) {
						slots = append(slots, slot)
					}
				}
				if len(slots) > 0 {
					slot := slots[mrand.IntN(len(slots))]
					s.hurtAndBreak(p, slot, 1)
					p.sendInventory()
				}
			}
			// gameEvent(ELYTRA_GLIDE)
		}
	}
	if sv.fallFlying {
		sv.fallFlyTicks++
	} else {
		sv.fallFlyTicks = 0
	}
}

// sendSelfData は息と共有フラグ(燃えている・しゃがみ・走り)が変わったら set_entity_data を送る。
func (s *Server) sendSelfData(p *Player) {
	sv := &p.sv
	var flags int8
	if sv.fireTicks > 0 {
		flags |= 0x01
	}
	if p.sneak {
		flags |= 0x02
	}
	if sv.sprinting {
		flags |= 0x08
	}
	if sv.swimming {
		flags |= 0x10
	}
	if p.hasEffect("minecraft:invisibility") {
		flags |= 0x20
	}
	if p.hasEffect("minecraft:glowing") {
		flags |= 0x40
	}
	if sv.fallFlying {
		flags |= -128 // FLAG_FALL_FLYING(7) = 0x80
	}
	pose := poseOf(p)
	if sv.absorption != sv.lastAbsorption { // Player.DATA_PLAYER_ABSORPTION_ID(17、FLOAT)
		sv.lastAbsorption = sv.absorption
		a := proto.NewPacket(pEntityData)
		a.VarInt(p.eid)
		a.U8(17)
		a.VarInt(3)
		a.F32(sv.absorption)
		a.U8(0xff)
		s.broadcastJoined(a.Frame())
	}
	if flags == sv.lastFlags && sv.air == sv.lastAir && pose == sv.lastPose {
		return
	}
	pk := proto.NewPacket(pEntityData)
	pk.VarInt(p.eid)
	if flags != sv.lastFlags {
		pk.U8(0)
		pk.VarInt(0) // BYTE
		pk.I8(flags)
	}
	airChanged := sv.air != sv.lastAir
	if airChanged {
		pk.U8(1)
		pk.VarInt(1) // INT
		pk.VarInt(sv.air)
	}
	if pose != sv.lastPose {
		pk.U8(6)      // Entity.DATA_POSE
		pk.VarInt(20) // POSE
		pk.VarInt(pose)
	}
	pk.U8(0xff)
	if flags != sv.lastFlags || pose != sv.lastPose {
		s.broadcastJoined(pk.Frame()) // 燃えている・しゃがみ・泳ぎの見た目は他の人にも
	} else {
		p.send(pk.Frame())
	}
	sv.lastFlags, sv.lastAir, sv.lastPose = flags, sv.air, pose
}

// peekBlock は読み込み済みのチャンクだけ見る(tick の中で生成を待たない。未読み込みは空気)。
func (s *Server) peekBlock(x, y, z int) uint16 {
	c := s.level.Peek(x>>4, z>>4)
	if c == nil {
		return 0
	}
	return c.Get(x&15, y, z&15)
}
