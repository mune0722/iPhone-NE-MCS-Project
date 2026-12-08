package server

import (
	"math"
	mrand "math/rand/v2"
	"sort"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
)

// 矢の tick(AbstractArrow.tick → Projectile.tick → Entity.tick)。

func arrowVec(a *entity.Arrow) vec  { return vec{X: a.X, Y: a.Y, Z: a.Z} }
func arrowVel(a *entity.Arrow) vec  { return vec{X: a.VX, Y: a.VY, Z: a.VZ} }
func setVel(a *entity.Arrow, v vec) { a.VX, a.VY, a.VZ = v.X, v.Y, v.Z }
func setPos(a *entity.Arrow, v vec) { a.X, a.Y, a.Z = v.X, v.Y, v.Z }

// lerpRotation は Projectile.lerpRotation(a から b へ 0.2)。
func lerpRotation(a, b float32) float32 {
	for b-a < -180 {
		a -= 360
	}
	for b-a >= 180 {
		a += 360
	}
	return a + 0.2*(b-a)
}

func (s *Server) tickArrows() {
	if len(s.arrows) == 0 {
		return
	}
	ids := make([]int32, 0, len(s.arrows))
	for id := range s.arrows {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var gone []int32
	for _, id := range ids {
		a := s.arrows[id]
		if a == nil {
			continue
		}
		if !a.Removed && s.chunkLoaded(a.X, a.Z) {
			s.tickArrow(a)
		}
		if a.Removed {
			gone = append(gone, id)
			delete(s.arrows, id)
			continue
		}
		s.syncArrow(a)
	}
	s.removeEntities(gone...)
}

// arrowInWater は Entity.updateFluidHeightAndDoFluidPushing(水)。箱を 0.001 縮めて、水に触れ水面が箱の下端以上か。
func (s *Server) arrowInWater(a *entity.Arrow) bool {
	b := arrowBox(a).Deflate(0.001, 0.001, 0.001)
	w := itemWorld{s.level}
	for x := mob.Floor(b.MinX); x < mob.Ceil(b.MaxX); x++ {
		for y := mob.Floor(b.MinY); y < mob.Ceil(b.MaxY); y++ {
			for z := mob.Floor(b.MinZ); z < mob.Ceil(b.MaxZ); z++ {
				if k, h := w.Fluid(x, y, z); k == 1 && float64(y)+h >= b.MinY {
					return true
				}
			}
		}
	}
	return false
}

func (s *Server) arrowInLava(a *entity.Arrow) bool {
	b := arrowBox(a).Deflate(0.001, 0.001, 0.001)
	w := itemWorld{s.level}
	for x := mob.Floor(b.MinX); x < mob.Ceil(b.MaxX); x++ {
		for y := mob.Floor(b.MinY); y < mob.Ceil(b.MaxY); y++ {
			for z := mob.Floor(b.MinZ); z < mob.Ceil(b.MaxZ); z++ {
				if k, h := w.Fluid(x, y, z); k == 2 && float64(y)+h >= b.MinY {
					return true
				}
			}
		}
	}
	return false
}

func (s *Server) isRainingAt(x, y, z int) bool {
	if !s.world.raining {
		return false
	}
	// 空が見えて(その上にブロックがない)降水のあるバイオームか(バイオームの降水は未対応: 常に雨とする)
	for yy := y + 1; yy < 320; yy++ {
		v, _ := s.blockAt(x, yy, z)
		if len(blockstate.States[v].Collision) > 0 && blockstate.States[v].FullCollision {
			return false
		}
	}
	return true
}

func (s *Server) tickArrow(a *entity.Arrow) {
	a.TickCount++ // ServerLevel.tickNonPassenger
	if a.Kind >= entity.KindSnowball {
		s.tickThrown(a)
		return
	}
	trident := a.Kind == entity.KindTrident
	if trident {
		s.tickTridentHead(a)
		if a.Removed {
			return
		}
	}
	noPhysics := a.NoPhysics
	flag1 := !noPhysics
	delta := arrowVel(a)
	bx, by, bz := mob.Floor(a.X), mob.Floor(a.Y), mob.Floor(a.Z)
	state, _ := s.blockAt(bx, by, bz)
	if !blockstate.States[state].Air && flag1 {
		for _, bb := range blockstate.States[state].Collision {
			box := mob.AABB{MinX: bb[0], MinY: bb[1], MinZ: bb[2], MaxX: bb[3], MaxY: bb[4], MaxZ: bb[5]}.Move(float64(bx), float64(by), float64(bz))
			if box.Contains(a.X, a.Y, a.Z) {
				setVel(a, vec{})
				a.InGround = true
				break
			}
		}
	}
	if a.ShakeTime > 0 {
		a.ShakeTime--
	}
	if a.InWater || s.isRainingAt(bx, by, bz) {
		a.Fire = 0 // clearFire
	}
	if a.InGround && flag1 {
		if a.LastState != state && s.arrowShouldFall(a) {
			s.arrowStartFalling(a)
		} else {
			s.arrowTickDespawn(a)
		}
		a.InGroundTime++
		// Arrow.tick: 地面に 600 tick 刺さったティップ矢は効果が抜けて(イベント 0)ただの矢になる
		if a.Kind == entity.KindArrow && a.InGroundTime >= 600 && potionContentsNonEmpty(arrowPickupStack(a)) {
			ev := proto.NewPacket(pEntityEvent)
			ev.I32(a.ID)
			ev.I8(0)
			s.broadcastJoined(ev.Frame())
			a.PickupItem, a.PickupEnch, a.PickupDmg, a.PickupComp = "minecraft:arrow", "", 0, ""
		}
		return
	}
	a.InGroundTime = 0
	pos := arrowVec(a)
	if a.InWater {
		w := float32(0.6) // AbstractArrow.getWaterInertia
		if a.Kind == entity.KindTrident {
			w = 0.99 // ThrownTrident.getWaterInertia
		}
		setVel(a, arrowVel(a).Scale(float64(w)))
	}
	var yRot float32
	if !flag1 {
		yRot = float32(mob.Atan2(-delta.X, -delta.Z) * radDeg)
	} else {
		yRot = float32(mob.Atan2(delta.X, delta.Z) * radDeg)
	}
	xRot := float32(mob.Atan2(delta.Y, math.Sqrt(delta.X*delta.X+delta.Z*delta.Z)) * radDeg)
	a.Pitch = lerpRotation(a.Pitch, xRot)
	a.Yaw = lerpRotation(a.Yaw, yRot)
	s.arrowCheckLeftOwner(a)
	if flag1 {
		hit := s.clipBlocks(pos, pos.Add(delta))
		s.stepMoveAndHit(a, hit)
	} else {
		setPos(a, pos.Add(delta))
	}
	if !a.InWater {
		d := float64(float32(0.99))
		setVel(a, arrowVel(a).Scale(d)) // getAirDrag(AbstractArrow は 0.99)
	}
	if flag1 && !a.InGround {
		a.VY -= 0.05 // applyGravity(getDefaultGravity 0.05)
	}
	// Projectile.tick → Entity.tick(baseTick)
	s.arrowCheckLeftOwner(a)
	s.arrowBaseTick(a)
	a.LeftChecked = false
}

// arrowBaseTick は Entity.baseTick のうち矢に関わる部分(水・溶岩・炎)。
func (s *Server) arrowBaseTick(a *entity.Arrow) {
	a.InWater = s.arrowInWater(a)
	if a.InWater {
		a.Fire = 0
	}
	if a.Fire > 0 {
		a.Fire--
	}
	if s.arrowInLava(a) {
		a.Fire = 300 // lavaHurt: setRemainingFireTicks(15 秒)
	}
}

func (s *Server) arrowCheckLeftOwner(a *entity.Arrow) {
	if !a.LeftOwner && !a.LeftChecked {
		a.LeftOwner = s.arrowOutsideOwnerRange(a)
		a.LeftChecked = true
	}
}

// arrowOutsideOwnerRange は Projectile.isOutsideOwnerCollisionRange。
func (s *Server) arrowOutsideOwnerRange(a *entity.Arrow) bool {
	ob, ok := s.arrowOwnerBox(a)
	if !ok {
		return true
	}
	box := arrowBox(a).ExpandTowards(a.VX, a.VY, a.VZ).Inflate(1, 1, 1)
	return !box.Intersects(ob)
}

func (s *Server) arrowShouldFall(a *entity.Arrow) bool {
	if !a.InGround {
		return false
	}
	b := mob.AABB{MinX: a.X, MinY: a.Y, MinZ: a.Z, MaxX: a.X, MaxY: a.Y, MaxZ: a.Z}.Inflate(0.06, 0.06, 0.06)
	return s.noCollision(b)
}

// noCollision は Level.noCollision(箱): ブロックの当たり判定と重ならない。
func (s *Server) noCollision(b mob.AABB) bool {
	for x := mob.Floor(b.MinX); x < mob.Ceil(b.MaxX); x++ {
		for y := mob.Floor(b.MinY); y < mob.Ceil(b.MaxY); y++ {
			for z := mob.Floor(b.MinZ); z < mob.Ceil(b.MaxZ); z++ {
				for _, bb := range s.collisionAt(x, y, z) {
					box := mob.AABB{MinX: bb[0], MinY: bb[1], MinZ: bb[2], MaxX: bb[3], MaxY: bb[4], MaxZ: bb[5]}.Move(float64(x), float64(y), float64(z))
					if box.Intersects(b) {
						return false
					}
				}
			}
		}
	}
	return true
}

func (s *Server) arrowStartFalling(a *entity.Arrow) {
	a.InGround = false
	v := arrowVel(a)
	setVel(a, vec{X: v.X * float64(mrand.Float32()*0.2), Y: v.Y * float64(mrand.Float32()*0.2), Z: v.Z * float64(mrand.Float32()*0.2)})
	a.Life = 0
	a.NeedsSync = true
}

func (s *Server) arrowTickDespawn(a *entity.Arrow) {
	if a.Kind == entity.KindTrident && a.Pickup == entity.PickupAllowed && a.Loyalty > 0 { // ThrownTrident.tickDespawn
		return
	}
	a.Life++
	if a.Life >= 1200 {
		a.Removed = true
	}
}

// --- 当たり ---

// entHit は EntityHitResult。
type entHit struct {
	t   projTarget
	loc vec
}

// canHitTarget は AbstractArrow.canHitEntity(+ Projectile.canHitEntity)。
func (s *Server) arrowCanHit(a *entity.Arrow, t projTarget) bool {
	if t.p != nil && a.OwnerPlayer && t.p.eid != a.Owner { // Player.canHarmPlayer(PvP は常に有効)
	}
	if a.IgnoreIDs != nil && a.IgnoreIDs[t.id] {
		return false
	}
	if a.Owner != 0 && !a.LeftOwner && t.id == a.Owner { // isPassengerOfSameVehicle(自分自身)
		return false
	}
	return true
}

// findHitEntities は AbstractArrow.findHitEntities → ProjectileUtil.getManyEntityHitResult(許可しない内側・margin)。
func (s *Server) findHitEntities(a *entity.Arrow, from, to vec) []entHit {
	search := arrowBox(a).ExpandTowards(a.VX, a.VY, a.VZ).Inflate(1, 1, 1)
	margin := float64(float32(math.Max(0, math.Min(0.3, float64(float32(a.TickCount-2)/20)))))
	var out []entHit
	for _, t := range s.projTargets(search) {
		if !s.arrowCanHit(a, t) {
			continue
		}
		if loc, ok := aabbClip(t.box, from, to); ok {
			out = append(out, entHit{t, loc})
			continue
		}
		if margin <= 0 {
			continue
		}
		v, ok := aabbClip(t.box.Inflate(margin, margin, margin), from, to)
		if !ok {
			continue
		}
		center := vec{X: (t.box.MinX + t.box.MaxX) / 2, Y: (t.box.MinY + t.box.MaxY) / 2, Z: (t.box.MinZ + t.box.MaxZ) / 2}
		if bh := s.clipBlocks(v, center); !bh.miss {
			v = bh.loc
		}
		if _, ok := aabbClip(t.box, v, to); ok {
			out = append(out, entHit{t, v})
		}
	}
	return out
}

// stepMoveAndHit は AbstractArrow.stepMoveAndHit(ブロックの当たりまでの間にいる実体に当て、貫通なら続ける)。
func (s *Server) stepMoveAndHit(a *entity.Arrow, bh blockHit) {
	for !a.Removed {
		pos := arrowVec(a)
		hits := s.findHitEntities(a, pos, bh.loc)
		sort.SliceStable(hits, func(i, j int) bool { return hits[i].loc.DistanceSqr(pos) < hits[j].loc.DistanceSqr(pos) })
		loc := bh.loc
		if len(hits) > 0 {
			loc = hits[0].loc
		}
		setPos(a, loc)
		if len(hits) == 0 {
			if !a.Removed && !bh.miss {
				s.arrowHitBlock(a, bh)
				a.NeedsSync = true
			}
			return
		}
		if !a.Removed && !a.NoPhysics {
			deflected := false
			for _, h := range hits { // hitTargetsOrDeflectSelf
				s.arrowHitEntity(a, h)
				if a.Removed {
					break
				}
			}
			a.NeedsSync = true
			if a.PierceLevel <= 0 || deflected {
				return
			}
		}
	}
}

// arrowHitBlock は hitTargetOrDeflectSelf(BlockHitResult) → onHit → AbstractArrow.onHitBlock。
func (s *Server) arrowHitBlock(a *entity.Arrow, bh blockHit) {
	v, _ := s.blockAt(bh.x, bh.y, bh.z)
	if blockstate.States[v].Air {
		return
	}
	a.LastState = v
	s.arrowBlockProjectileHit(a, bh, v)
	if a.Kind == entity.KindTrident {
		s.tridentHitBlock(a, bh)
	}
	d := arrowVel(a)
	off := vec{X: math.Copysign(1, d.X), Y: math.Copysign(1, d.Y), Z: math.Copysign(1, d.Z)}
	for i, c := range [3]float64{d.X, d.Y, d.Z} {
		if c == 0 {
			switch i {
			case 0:
				off.X = 0
			case 1:
				off.Y = 0
			default:
				off.Z = 0
			}
		}
	}
	setPos(a, arrowVec(a).Sub(off.Scale(0.05000000074505806)))
	setVel(a, vec{})
	s.playSound(a.Sound, soundPlayers, a.X, a.Y, a.Z, 1, 1.2/(mrand.Float32()*0.2+0.9))
	a.InGround = true
	a.ShakeTime = 7
	a.Crit = false
	a.PierceLevel = 0
	a.Sound = "minecraft:entity.arrow.hit" // setSoundEvent(ARROW_HIT)
	a.IgnoreIDs, a.KilledCount = nil, 0    // resetPiercedEntities
}

// arrowBlockProjectileHit は BlockState.onProjectileHit(TNT: 燃えている飛び道具なら着火して TNT を消す)。
func (s *Server) arrowBlockProjectileHit(a *entity.Arrow, bh blockHit, v uint16) {
	if blockstate.States[v].Block == "minecraft:tnt" && a.Fire > 0 {
		s.primeTnt(bh.x, bh.y, bh.z)
		s.fl.Destroy(bh.x, bh.y, bh.z) // removeBlock(pos, false)
		s.flushFluid()
	}
}

// arrowFireSideEffects は燃えている矢に当たった相手を 5 秒燃やす(Entity.igniteForSeconds(5))。
func (s *Server) igniteTarget(t projTarget, ticks int32) {
	if t.p != nil {
		if t.p.hasEffect("minecraft:fire_resistance") {
			return
		}
		if t.p.sv.fireTicks < ticks {
			t.p.sv.fireTicks = ticks
		}
	}
}

func (s *Server) targetFireTicks(t projTarget) int32 {
	if t.p != nil {
		return t.p.sv.fireTicks
	}
	return 0
}

func (s *Server) setTargetFire(t projTarget, v int32) {
	if t.p != nil {
		t.p.sv.fireTicks = v
	}
}

// ownerSrc はダメージの原因(撃った者。いなければ矢自身)。
func (s *Server) arrowDmgSrc(a *entity.Arrow, t projTarget) *dmgSrc {
	src := &dmgSrc{cause: a.Owner, direct: a.ID, causeName: a.OwnerName, projectile: true, projVX: a.VX, projVZ: a.VZ, hasPos: true, x: a.X, y: a.Y, z: a.Z, pierce: a.PierceLevel > 0}
	if a.Owner == 0 { // DamageSources.arrow(arrow, owner ?? arrow)
		src.cause = a.ID
		src.causeTr = "entity.minecraft.arrow"
		switch a.Kind {
		case entity.KindSpectralArrow:
			src.causeTr = "entity.minecraft.spectral_arrow"
		case entity.KindTrident:
			src.causeTr = "entity.minecraft.trident"
		case entity.KindSnowball:
			src.causeTr = "entity.minecraft.snowball"
		case entity.KindEgg:
			src.causeTr = "entity.minecraft.egg"
		case entity.KindPearl:
			src.causeTr = "entity.minecraft.ender_pearl"
		}
	}
	return src
}
