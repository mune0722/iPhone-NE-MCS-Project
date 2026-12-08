package server

import (
	"crypto/rand"
	"math"
	mrand "math/rand/v2"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/loot"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/placement"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// 着火した TNT(PrimedTnt)と爆発(ServerExplosion)。
// 未対応:ブロックごとの onExplosionHit の上書き(TNT 以外)、
// 水中の爆発の特例、ワールドボーダー、クライアントへの移動パケット(落下ブロックと同じくクライアントが自分で動かす)。

var (
	tntEntityType   = vanilla.Registries["minecraft:entity_type"]["minecraft:tnt"]
	pExplode        = vanilla.Packet("play", "clientbound", "explode")
	explodeSound    = vanilla.Registries["minecraft:sound_event"]["minecraft:entity.generic.explode"]
	particleEmitter = vanilla.Registries["minecraft:particle_type"]["minecraft:explosion_emitter"]
	particleExplode = vanilla.Registries["minecraft:particle_type"]["minecraft:explosion"]
	particlePoof    = vanilla.Registries["minecraft:particle_type"]["minecraft:poof"]
	particleSmoke   = vanilla.Registries["minecraft:particle_type"]["minecraft:smoke"]
	tntBlockStateID = func() uint16 {
		id, _ := blockstate.ID("minecraft:tnt", map[string]string{"unstable": "false"})
		return uint16(id)
	}()
)

// primeTnt は TntBlock.prime(level, pos):ゲームルール tnt_explodes が真なら、ブロックの中心に着火した TNT を出して音を鳴らす。
func (s *Server) primeTnt(x, y, z int) {
	if !s.rules.Bool("tnt_explodes") {
		return
	}
	t := s.spawnTnt(float64(x)+0.5, float64(y), float64(z)+0.5, entity.DefaultFuse)
	s.playSound("minecraft:entity.tnt.primed", 4, t.X, t.Y, t.Z, 1, 1)
}

func (s *Server) spawnTnt(x, y, z float64, fuse int) *entity.Tnt {
	t := entity.NewTnt(s.nextEID, x, y, z, mrand.Float64())
	t.Fuse = fuse
	rand.Read(t.UUID[:])
	s.nextEID++
	s.tnts[t.ID] = t
	s.broadcastJoined(s.tntSpawnPackets(t)...)
	return t
}

func (s *Server) tntSpawnPackets(t *entity.Tnt) [][]byte {
	pk := proto.NewPacket(proto.PSpawnEntity)
	pk.VarInt(t.ID)
	pk.UUID(t.UUID)
	pk.VarInt(tntEntityType)
	pk.F64(t.X)
	pk.F64(t.Y)
	pk.F64(t.Z)
	pk.LpVec3(t.VX, t.VY, t.VZ)
	pk.I8(0)
	pk.I8(0)
	pk.I8(0)
	pk.VarInt(0)
	return [][]byte{pk.Frame(), tntDataPacket(t, true)}
}

// tntDataPacket は PrimedTnt の同期データ(導火線 = 8 番・INT、ブロックの状態 = 9 番・BLOCK_STATE)。導火線だけなら full=false。
func tntDataPacket(t *entity.Tnt, full bool) []byte {
	pk := proto.NewPacket(pEntityData)
	pk.VarInt(t.ID)
	pk.U8(8)
	pk.VarInt(1) // EntityDataSerializers.INT
	pk.VarInt(int32(t.Fuse))
	if full {
		pk.U8(9)
		pk.VarInt(14) // EntityDataSerializers.BLOCK_STATE(登録順 14 番、javap で確認)
		pk.VarInt(int32(tntBlockStateID))
	}
	pk.U8(0xff)
	return pk.Frame()
}

func (s *Server) sendTnts(p *Player) {
	for _, t := range s.tnts {
		for _, b := range s.tntSpawnPackets(t) {
			p.send(b)
		}
	}
}

// tickTnt は PrimedTnt.tick。導火線が尽きたら消えて爆発する。
func (s *Server) tickTnt() {
	if len(s.tnts) == 0 {
		return
	}
	w := itemWorld{s.level}
	var gone []int32
	var boom []*entity.Tnt
	for id, t := range s.tnts {
		if t.Step(w) {
			t.Removed = true
			boom = append(boom, t)
		} else {
			s.broadcastJoined(tntDataPacket(t, false))
		}
		if t.Removed {
			gone = append(gone, id)
		}
	}
	if len(gone) > 0 {
		pk := proto.NewPacket(proto.PEntityDestroy)
		pk.VarInt(int32(len(gone)))
		for _, id := range gone {
			pk.VarInt(id)
			delete(s.tnts, id)
		}
		s.broadcastJoined(pk.Frame())
	}
	for _, t := range boom {
		if s.rules.Bool("tnt_explodes") {
			s.explode(t.X, t.Y+0.0625, t.Z, t.Power, t)
		}
	}
}

// clipMiss は Level.clip(COLLIDER) が当たらない(2 点の間にブロックの当たり判定がない)か。
func (s *Server) clipMiss(a, b [3]float64) bool {
	d := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	cell := [3]int{int(math.Floor(a[0])), int(math.Floor(a[1])), int(math.Floor(a[2]))}
	end := [3]int{int(math.Floor(b[0])), int(math.Floor(b[1])), int(math.Floor(b[2]))}
	var step [3]int
	var tMax, tDelta [3]float64
	for i := 0; i < 3; i++ {
		switch {
		case d[i] > 0:
			step[i] = 1
			tDelta[i] = 1 / d[i]
			tMax[i] = (float64(cell[i]+1) - a[i]) / d[i]
		case d[i] < 0:
			step[i] = -1
			tDelta[i] = -1 / d[i]
			tMax[i] = (a[i] - float64(cell[i])) / -d[i]
		default:
			tMax[i] = math.Inf(1)
			tDelta[i] = math.Inf(1)
		}
	}
	for n := 0; n < 512; n++ {
		if s.segHitsBlock(cell, a, d) {
			return false
		}
		if cell == end {
			return true
		}
		ax := 0
		if tMax[1] < tMax[ax] {
			ax = 1
		}
		if tMax[2] < tMax[ax] {
			ax = 2
		}
		if tMax[ax] > 1 {
			return true
		}
		cell[ax] += step[ax]
		tMax[ax] += tDelta[ax]
	}
	return true
}

// segHitsBlock は線分 a + t·d(0 ≤ t ≤ 1)がブロックの当たり判定に触れるか。
func (s *Server) segHitsBlock(c [3]int, a, d [3]float64) bool {
	if c[1] < -64 || c[1] > 319 {
		return false
	}
	for _, bx := range blockstate.States[s.level.Get(c[0], c[1], c[2])].Collision {
		lo := [3]float64{bx[0] + float64(c[0]), bx[1] + float64(c[1]), bx[2] + float64(c[2])}
		hi := [3]float64{bx[3] + float64(c[0]), bx[4] + float64(c[1]), bx[5] + float64(c[2])}
		t0, t1 := 0.0, 1.0
		ok := true
		for i := 0; i < 3 && ok; i++ {
			if math.Abs(d[i]) < 1e-12 {
				if a[i] < lo[i] || a[i] > hi[i] {
					ok = false
				}
				continue
			}
			ta, tb := (lo[i]-a[i])/d[i], (hi[i]-a[i])/d[i]
			if ta > tb {
				ta, tb = tb, ta
			}
			t0, t1 = math.Max(t0, ta), math.Min(t1, tb)
			if t0 > t1 {
				ok = false
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// seenPercent は ServerExplosion.getSeenPercent(center, entity の箱)。
func (s *Server) seenPercent(c [3]float64, minX, minY, minZ, maxX, maxY, maxZ float64) float32 {
	dx := 1 / ((maxX-minX)*2 + 1)
	dy := 1 / ((maxY-minY)*2 + 1)
	dz := 1 / ((maxZ-minZ)*2 + 1)
	ox := (1 - math.Floor(1/dx)*dx) / 2
	oz := (1 - math.Floor(1/dz)*dz) / 2
	if dx < 0 || dy < 0 || dz < 0 {
		return 0
	}
	hit, total := 0, 0
	lerp := func(t, a, b float64) float64 { return a + t*(b-a) }
	for u := 0.0; u <= 1; u += dx {
		for v := 0.0; v <= 1; v += dy {
			for w := 0.0; w <= 1; w += dz {
				p := [3]float64{lerp(u, minX, maxX) + ox, lerp(v, minY, maxY), lerp(w, minZ, maxZ) + oz}
				if s.clipMiss(p, c) {
					hit++
				}
				total++
			}
		}
	}
	return float32(hit) / float32(total)
}

type stackCollector struct {
	pos   [3]int
	item  string
	count int
}

// explode は ServerExplosion(TNT:火なし・ブロックを壊す)の explode() と、ServerLevel.explode の送信。
func (s *Server) explode(cx, cy, cz float64, radius float32, srcTnt *entity.Tnt) {
	center := [3]float64{cx, cy, cz}
	// calculateExplodedPositions
	set := map[[3]int]bool{}
	var order [][3]int
	for i := 0; i < 16; i++ {
		for j := 0; j < 16; j++ {
			for k := 0; k < 16; k++ {
				if !(i == 0 || i == 15 || j == 0 || j == 15 || k == 0 || k == 15) {
					continue
				}
				dx := float64(float32(i)/15*2 - 1)
				dy := float64(float32(j)/15*2 - 1)
				dz := float64(float32(k)/15*2 - 1)
				l := math.Sqrt(dx*dx + dy*dy + dz*dz)
				dx, dy, dz = dx/l, dy/l, dz/l
				strength := radius * (0.7 + mrand.Float32()*0.6)
				x, y, z := cx, cy, cz
				for ; strength > 0; strength -= 0.22500001 {
					p := [3]int{int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))}
					if p[1] < -64 || p[1] > 319 {
						break
					}
					stt := &blockstate.States[s.level.Get(p[0], p[1], p[2])]
					if !(stt.Air && stt.Fluid == nil) {
						res := placement.BlockResistance(stt.Block)
						if stt.Fluid != nil && res < 100 {
							res = 100
						}
						strength -= (res + 0.3) * 0.3
					}
					if strength > 0 && !set[p] {
						set[p] = true
						order = append(order, p)
					}
					x += dx * float64(float32(0.3))
					y += dy * float64(float32(0.3))
					z += dz * float64(float32(0.3))
				}
			}
		}
	}
	// hurtEntities
	hit := map[*Player][3]float64{}
	if radius >= 1.0e-5 {
		f := radius * 2
		minX, maxX := math.Floor(cx-float64(f)-1), math.Floor(cx+float64(f)+1)
		minY, maxY := math.Floor(cy-float64(f)-1), math.Floor(cy+float64(f)+1)
		minZ, maxZ := math.Floor(cz-float64(f)-1), math.Floor(cz+float64(f)+1)
		in := func(bx0, by0, bz0, bx1, by1, bz1 float64) bool {
			return bx1 >= minX && bx0 <= maxX+1 && by1 >= minY && by0 <= maxY+1 && bz1 >= minZ && bz0 <= maxZ+1
		}
		type target struct {
			pos    [3]float64 // 距離・向きに使う位置(目の位置。TNT は足元)
			box    [6]float64
			player *Player
			item   *entity.Item
			tnt    *entity.Tnt
			fall   *entity.Falling
			mob    *mob.Mob
		}
		var ts []target
		for _, p := range s.players {
			if !p.joined || p.gamemode == 3 || p.sv.dead {
				continue
			}
			h := 1.8
			if p.sneak {
				h = 1.5
			}
			b := [6]float64{p.x - 0.3, p.y, p.z - 0.3, p.x + 0.3, p.y + h, p.z + 0.3}
			if in(b[0], b[1], b[2], b[3], b[4], b[5]) {
				ts = append(ts, target{pos: [3]float64{p.x, p.y + p.eyeHeight(), p.z}, box: b, player: p})
			}
		}
		for _, me := range s.mh.ents { // 生き物(Entity.ignoreExplosion は動物では偽)
			m := me.m
			if m.Removed {
				continue
			}
			bb := m.Box()
			if in(bb.MinX, bb.MinY, bb.MinZ, bb.MaxX, bb.MaxY, bb.MaxZ) {
				ts = append(ts, target{pos: [3]float64{m.X, m.EyeY(), m.Z}, box: [6]float64{bb.MinX, bb.MinY, bb.MinZ, bb.MaxX, bb.MaxY, bb.MaxZ}, mob: m})
			}
		}
		for _, it := range s.items {
			bb := it.Box()
			if in(bb.MinX, bb.MinY, bb.MinZ, bb.MaxX, bb.MaxY, bb.MaxZ) {
				ts = append(ts, target{pos: [3]float64{it.X, it.Y + entity.Height*0.5, it.Z}, box: [6]float64{bb.MinX, bb.MinY, bb.MinZ, bb.MaxX, bb.MaxY, bb.MaxZ}, item: it})
			}
		}
		for _, t := range s.tnts {
			if t == srcTnt {
				continue // ignoreExplosion は自分自身(source)を除く
			}
			bb := t.Box()
			if in(bb.MinX, bb.MinY, bb.MinZ, bb.MaxX, bb.MaxY, bb.MaxZ) {
				ts = append(ts, target{pos: [3]float64{t.X, t.Y, t.Z}, box: [6]float64{bb.MinX, bb.MinY, bb.MinZ, bb.MaxX, bb.MaxY, bb.MaxZ}, tnt: t})
			}
		}
		for _, fb := range s.fallings {
			bb := fb.Box()
			if in(bb.MinX, bb.MinY, bb.MinZ, bb.MaxX, bb.MaxY, bb.MaxZ) {
				ts = append(ts, target{pos: [3]float64{fb.X, fb.Y + entity.FallingSize*0.5, fb.Z}, box: [6]float64{bb.MinX, bb.MinY, bb.MinZ, bb.MaxX, bb.MaxY, bb.MaxZ}, fall: fb})
			}
		}
		for _, t := range ts {
			// Entity.distanceToSqr(center) は箱の中心ではなく位置(足元)で測る
			var ex, ey, ez float64
			switch {
			case t.player != nil:
				ex, ey, ez = t.player.x, t.player.y, t.player.z
			case t.mob != nil:
				ex, ey, ez = t.mob.X, t.mob.Y, t.mob.Z
			case t.item != nil:
				ex, ey, ez = t.item.X, t.item.Y, t.item.Z
			case t.tnt != nil:
				ex, ey, ez = t.tnt.X, t.tnt.Y, t.tnt.Z
			default:
				ex, ey, ez = t.fall.X, t.fall.Y, t.fall.Z
			}
			dsq := (ex-cx)*(ex-cx) + (ey-cy)*(ey-cy) + (ez-cz)*(ez-cz)
			dist := math.Sqrt(dsq) / float64(f)
			if dist > 1 {
				continue
			}
			v := [3]float64{t.pos[0] - cx, t.pos[1] - cy, t.pos[2] - cz}
			l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
			if l > 0 {
				v = [3]float64{v[0] / l, v[1] / l, v[2] / l}
			}
			seen := s.seenPercent(center, t.box[0], t.box[1], t.box[2], t.box[3], t.box[4], t.box[5])
			// ExplosionDamageCalculator.getEntityDamageAmount
			d := (1 - dist) * float64(seen)
			amount := float32((d*d+d)/2*7*float64(f) + 1)
			switch {
			case t.player != nil:
				if em := s.mh.exSrc; em != nil { // 爆発の原因・直接の原因は爆発させた生き物(位置は持たない)
					s.hurtSrc(t.player, "minecraft:explosion", amount, &dmgSrc{cause: em.ID, direct: em.ID, causeTr: "entity.minecraft." + em.T.Name[len("minecraft:"):], livingCause: true})
				} else {
					s.hurt(t.player, "minecraft:explosion", amount)
				}
			case t.mob != nil:
				// explosion(ダメージの種類)。直接の原因は爆発の元の TNT。発生源の位置は持たない(sourcePositionRaw なし)
				src := mob.DamageSource{Type: "minecraft:explosion"}
				if srcTnt != nil {
					src.Direct = srcTnt.ID
				}
				if em := s.mh.exSrc; em != nil {
					src.Attacker, src.Direct, src.AttackerType = em.ID, em.ID, em.T.Name
				}
				t.mob.Hurt(src, amount)
			case t.item != nil:
				if amount >= 5 { // ItemEntity の体力 5
					t.item.Removed = true
				}
			}
			// × getKnockbackMultiplier(1) × (1 − explosion_knockback_resistance)。動物の属性は既定の 0(防具・エンチャントを着けない)
			var resist float64
			if t.player != nil {
				resist = t.player.attrValue("minecraft:explosion_knockback_resistance")
			}
			k := (1 - dist) * float64(seen) * (1 - resist)
			push := [3]float64{v[0] * k, v[1] * k, v[2] * k}
			switch {
			case t.player != nil:
				hit[t.player] = push
			case t.mob != nil: // Entity.push(Vec3): 速度に足して needsSync
				if !math.IsInf(push[0]+push[1]+push[2], 0) && !math.IsNaN(push[0]+push[1]+push[2]) {
					t.mob.VX, t.mob.VY, t.mob.VZ = t.mob.VX+push[0], t.mob.VY+push[1], t.mob.VZ+push[2]
					t.mob.NeedsSync = true
				}
			case t.item != nil:
				t.item.VX, t.item.VY, t.item.VZ = t.item.VX+push[0], t.item.VY+push[1], t.item.VZ+push[2]
				t.item.HasImpulse = true
			case t.tnt != nil:
				t.tnt.VX, t.tnt.VY, t.tnt.VZ = t.tnt.VX+push[0], t.tnt.VY+push[1], t.tnt.VZ+push[2]
			case t.fall != nil:
				t.fall.VX, t.fall.VY, t.fall.VZ = t.fall.VX+push[0], t.fall.VY+push[1], t.fall.VZ+push[2]
			}
		}
	}
	// interactWithBlocks(Util.shuffle)
	mrand.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	var drops []stackCollector
	decay := s.rules.Bool("tnt_explosion_drop_decay")
	if s.mh.exMob { // ExplosionInteraction.MOB: mob_griefing が偽ならブロックは壊れない。減衰は mob_explosion_drop_decay
		decay = s.rules.Bool("mob_explosion_drop_decay")
		if !s.rules.Bool("mob_griefing") {
			order = nil
		}
	}
	for _, p := range order {
		old := s.level.Get(p[0], p[1], p[2])
		st := &blockstate.States[old]
		if st.Air {
			continue
		}
		if st.Block == "minecraft:tnt" {
			// TntBlock.dropFromExplosion は偽、wasExploded で短い導火線の TNT になる
			s.removeBlockEntity(p[0], p[1], p[2], false)
			s.fl.SetBlock(p[0], p[1], p[2], 0)
			if s.rules.Bool("tnt_explodes") {
				fuse := mrand.IntN(entity.DefaultFuse/4) + entity.DefaultFuse/8 // PrimedTnt.getRandomShortFuse
				s.spawnTnt(float64(p[0])+0.5, float64(p[1]), float64(p[2])+0.5, fuse)
			}
			continue
		}
		if s.rules.Bool("block_drops") {
			var r *float32
			if decay {
				r = &radius
			}
			for _, d := range s.explosionDrops(p[0], p[1], p[2], old, r) {
				drops = s.addOrAppend(drops, d, p)
			}
		}
		s.removeBlockEntity(p[0], p[1], p[2], true)
		s.fl.SetBlock(p[0], p[1], p[2], 0)
	}
	s.flushFluid()
	for _, c := range drops {
		s.popResource(c.pos[0], c.pos[1], c.pos[2], loot.Stack{Item: c.item, Count: c.count})
	}
	// ClientboundExplodePacket(64 ブロック以内の人へ)
	for _, p := range s.players {
		if !p.joined {
			continue
		}
		dx, dy, dz := p.x-cx, p.y-cy, p.z-cz
		if dx*dx+dy*dy+dz*dz >= 4096 {
			continue
		}
		pk := proto.NewPacket(pExplode)
		pk.F64(cx)
		pk.F64(cy)
		pk.F64(cz)
		pk.F32(radius)
		pk.I32(int32(len(order)))
		if v, ok := hit[p]; ok {
			pk.Bool(true)
			pk.F64(v[0])
			pk.F64(v[1])
			pk.F64(v[2])
		} else {
			pk.Bool(false)
		}
		small := radius < 2 // isSmall: 半径 < 2 か、ブロックに触れない
		if small {
			pk.VarInt(particleExplode)
		} else {
			pk.VarInt(particleEmitter)
		}
		pk.VarInt(explodeSound + 1) // Holder.Reference(登録済みの音)
		// DEFAULT_EXPLOSION_BLOCK_PARTICLES: poof(0.5, 1.0) と smoke(1.0, 1.0)、重みはどちらも 1
		pk.VarInt(2)
		pk.VarInt(particlePoof)
		pk.F32(0.5)
		pk.F32(1)
		pk.VarInt(1)
		pk.VarInt(particleSmoke)
		pk.F32(1)
		pk.F32(1)
		pk.VarInt(1)
		pk.Bool(true)
		p.send(pk.Frame())
	}
}

// addOrAppend は ServerExplosion.addOrAppendStack(同じ品物を最大 16 個まで 1 つにまとめる)。
func (s *Server) addOrAppend(list []stackCollector, d loot.Stack, pos [3]int) []stackCollector {
	n := d.Count
	for i := range list {
		if list[i].item == d.Item && list[i].count < 16 {
			m := min(n, 16-list[i].count)
			list[i].count += m
			n -= m
			if n == 0 {
				return list
			}
		}
	}
	return append(list, stackCollector{pos, d.Item, n})
}
