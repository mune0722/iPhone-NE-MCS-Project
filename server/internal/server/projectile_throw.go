package server

import (
	"math"
	mrand "math/rand/v2"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
)

// 雪玉・卵・エンダーパール(SnowballItem / EggItem / EnderpearlItem.use と ThrowableProjectile.tick)。
// 26.3 の javap(ThrowableProjectile.tick・applyInertia・updateRotation、ProjectileUtil.getHitResultOnMoveVector、
// Snowball / ThrownEgg / ThrownEnderpearl.onHit・onHitEntity)に合わせた。
// 未対応: エンダーマイトの出現(エンダーマイトがまだない)、ポータル・ゲートウェイでの動き、エンダーパールのチャンク維持、
// 鶏の色(アイテムの chicken_variant)、卵から出るひなが詰まる位置の探し直し(Level.findFreePosition)。

func throwableKind(name string) int {
	switch name {
	case "minecraft:snowball":
		return entity.KindSnowball
	case "minecraft:egg":
		return entity.KindEgg
	case "minecraft:ender_pearl":
		return entity.KindPearl
	case "minecraft:splash_potion":
		return entity.KindSplashPotion
	}
	return -1
}

// useThrowable は Item.use(音 → Projectile.spawnProjectileFromRotation(0, 1.5, 1) → 数を 1 つ減らす)。
func (s *Server) useThrowable(p *Player, slot int, st stack) {
	kind := throwableKind(itemNames[st.id])
	var sound string
	src := int32(6) // SoundSource.NEUTRAL
	switch kind {
	case entity.KindSnowball:
		sound = "minecraft:entity.snowball.throw"
	case entity.KindEgg:
		sound, src = "minecraft:entity.egg.throw", soundPlayers
	case entity.KindPearl:
		sound = "minecraft:entity.ender_pearl.throw"
	case entity.KindSplashPotion: // SplashPotionItem.use: SPLASH_POTION_THROW(PLAYERS)
		sound, src = "minecraft:entity.splash_potion.throw", soundPlayers
	}
	s.playSound(sound, src, p.x, p.y, p.z, 0.5, 0.4/(mrand.Float32()*0.4+0.8))
	a := &entity.Arrow{Kind: kind, Owner: p.eid, OwnerUUID: p.uuid, OwnerPlayer: true, OwnerName: p.name}
	a.X, a.Y, a.Z = p.x, p.y+float64(float32(p.eyeHeight()))-0.10000000149011612, p.z
	if kind == entity.KindSplashPotion { // ThrowablePotionItem.use: spawnProjectileFromRotation(.., -20.0F, 0.5F, 1.0F)
		one := st
		a.Potion = entity.Stack{Item: itemNames[st.id], Count: 1, Damage: int(one.dmg), Ench: one.ench, Chg: one.chg, Comp: one.comp}
		s.shootFromRotation(a, p, p.pitch, p.yaw, -20, 0.5, 1.0)
	} else {
		s.shootFromRotation(a, p, p.pitch, p.yaw, 0, 1.5, 1.0)
	}
	s.spawnArrow(a)
	if p.gamemode != 1 { // ItemStack.consume(1, player): 無限の素材なら減らさない
		st.n--
		if st.n <= 0 {
			st = stack{}
		}
		p.inv[slot] = st
		p.sendInventory()
	}
}

// tickThrown は ThrowableProjectile.tick(重力 0.03 → 慣性 → 動く先の当たり → 位置 → 向き → Projectile.tick → 当たった処理)。
func (s *Server) tickThrown(a *entity.Arrow) {
	// ServerLevel.tickNonPassenger の setOldPosAndRot
	ox, oy, oz := a.X, a.Y, a.Z
	a.YawO, a.PitchO = a.Yaw, a.Pitch
	if a.Kind == entity.KindPearl && a.Owner != 0 {
		if p := s.players[a.Owner]; p != nil && p.sv.dead && s.rules.Bool("ender_pearls_vanish_on_death") { // 死んだ持ち主のパールは消える
			a.Removed = true
			return
		}
	}
	if a.Kind == entity.KindSplashPotion {
		a.VY -= 0.05 // AbstractThrownPotion.getDefaultGravity
	} else {
		a.VY -= 0.03 // applyGravity
	}
	d := float64(float32(0.99))
	if a.InWater {
		d = float64(float32(0.8))
	}
	setVel(a, arrowVel(a).Scale(d)) // applyInertia
	pos := arrowVec(a)
	delta := arrowVel(a)
	end := pos.Add(delta)
	bh := s.clipBlocks(pos, end)
	if !bh.miss {
		end = bh.loc
	}
	var best *entHit
	for _, h := range s.findHitEntities(a, pos, end) { // getEntityHitResult: いちばん近い 1 つ
		h := h
		if best == nil || h.loc.DistanceSqr(pos) < best.loc.DistanceSqr(pos) {
			best = &h
		}
	}
	var hitLoc vec
	hit := best != nil || !bh.miss
	switch {
	case best != nil:
		hitLoc = best.loc
	case !bh.miss:
		hitLoc = bh.loc
	}
	if hit {
		setPos(a, hitLoc)
	} else {
		setPos(a, pos.Add(delta))
	}
	// updateRotation(xRotO・yRotO から 0.2 だけ近づける)
	h := math.Sqrt(a.VX*a.VX + a.VZ*a.VZ)
	a.Pitch = lerpRotation(a.PitchO, float32(mob.Atan2(a.VY, h)*radDeg))
	a.Yaw = lerpRotation(a.YawO, float32(mob.Atan2(a.VX, a.VZ)*radDeg))
	s.arrowCheckLeftOwner(a) // Projectile.tick
	s.arrowBaseTick(a)
	a.LeftChecked = false
	if hit && !a.Removed {
		s.thrownHit(a, best, bh, ox, oy, oz)
		a.NeedsSync = true
	}
}

// thrownHit は hitTargetOrDeflectSelf → onHit(実体なら onHitEntity のあと各 onHit)。
func (s *Server) thrownHit(a *entity.Arrow, h *entHit, bh blockHit, ox, oy, oz float64) {
	if h != nil && a.Kind != entity.KindSplashPotion { // ポーションは onHitEntity を持たない
		amount := float32(0)
		if a.Kind == entity.KindSnowball && h.t.m != nil && h.t.m.T.Name == "minecraft:blaze" {
			amount = 3
		}
		s.arrowHurt(a, h.t, "minecraft:thrown", amount)
	}
	switch a.Kind {
	case entity.KindEgg:
		s.eggHit(a)
		s.thrownPoof(a)
	case entity.KindPearl:
		s.pearlHit(a, ox, oy, oz)
	case entity.KindSplashPotion:
		s.splashPotionHit(a, h, bh)
	default:
		s.thrownPoof(a)
	}
}

// thrownPoof は broadcastEntityEvent(3) のあと discard。
func (s *Server) thrownPoof(a *entity.Arrow) {
	ev := proto.NewPacket(pEntityEvent)
	ev.I32(a.ID)
	ev.I8(3)
	s.broadcastJoined(ev.Frame())
	a.Removed = true
}

// eggHit は ThrownEgg.onHit(8 分の 1 でひなが出て、そのうち 32 分の 1 は 4 羽)。
func (s *Server) eggHit(a *entity.Arrow) {
	if mrand.IntN(8) != 0 {
		return
	}
	n := 1
	if mrand.IntN(32) == 0 {
		n = 4
	}
	for i := 0; i < n; i++ {
		m := s.newMob(mob.Chicken, a.X, a.Y, a.Z, a.Yaw, 0)
		m.SetAge(-24000)
		// fudgePositionAfterSizeChange(大きさ 0): ひなの箱が壁にめり込まなければそのまま
		if !s.noCollision(m.Box()) {
			break
		}
		s.registerMob(m)
	}
}

// pearlHit は ThrownEnderpearl.onHit(持ち主を一つ前の tick の位置へ運び、落下ダメージ 5)。
func (s *Server) pearlHit(a *entity.Arrow, ox, oy, oz float64) {
	defer func() { a.Removed = true }() // discard
	p := s.players[a.Owner]
	if p == nil || !p.joined || p.sv.dead || p.sleeping() { // isAllowedToTeleportOwner(同じ世界: 生きていて寝ていない)
		return
	}
	p.x, p.y, p.z = ox, oy, oz
	p.moved = true
	p.teleportRel(24) // TeleportTransition(Vec3.ZERO, Relative.ROTATION)
	p.sv.fallDistance = 0
	s.hurtSrc(p, "minecraft:ender_pearl", 5, nil)
	s.playSound("minecraft:entity.player.teleport", soundPlayers, ox, oy, oz, 1, 1)
}
