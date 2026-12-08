package server

import (
	"crypto/rand"
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// 矢・光る矢・三叉槍(AbstractArrow・Arrow・SpectralArrow・ThrownTrident)。
// tick・衝突・ダメージは 26.3 の AbstractArrow.tick / stepMoveAndHit / onHitEntity / onHitBlock を javap で読んで合わせた。
// 未対応: 効果つきの矢(ポーションの部品がまだない)、ワールドボーダーでの跳ね返り、雨で火が消えること、
// 的・ベル・ろうそくなど TNT 以外のブロックの onProjectileHit、飛んでいる矢のセーブ。

var (
	arrowEntityType   = vanilla.Registries["minecraft:entity_type"]["minecraft:arrow"]
	spectralEntityTyp = vanilla.Registries["minecraft:entity_type"]["minecraft:spectral_arrow"]
	tridentEntityType = vanilla.Registries["minecraft:entity_type"]["minecraft:trident"]
	snowballEntityTyp = vanilla.Registries["minecraft:entity_type"]["minecraft:snowball"]
	eggEntityType     = vanilla.Registries["minecraft:entity_type"]["minecraft:egg"]
	pearlEntityType   = vanilla.Registries["minecraft:entity_type"]["minecraft:ender_pearl"]
	splashEntityType  = vanilla.Registries["minecraft:entity_type"]["minecraft:splash_potion"]
	pGameEvent        = vanilla.Packet("play", "clientbound", "game_event")
)

const (
	soundPlayers = 7 // SoundSource.PLAYERS
	rad          = float32(0.017453292)
	radDeg       = 57.2957763671875
)

// vec は mob.Vec3 の別名(短く書く)。
type vec = mob.Vec3

// --- 世界の問い合わせ ---

// blockAt はブロックの状態(読み込まれていなければ ok=false。範囲外は空気)。
func (s *Server) blockAt(x, y, z int) (uint16, bool) {
	return itemWorld{s.level}.state(x, y, z)
}

func (s *Server) collisionAt(x, y, z int) [][6]float64 {
	v, _ := s.blockAt(x, y, z)
	return blockstate.States[v].Collision
}

// 向き(Direction の番号)
const (
	dirDown = iota
	dirUp
	dirNorth
	dirSouth
	dirWest
	dirEast
)

// blockHit は BlockHitResult。
type blockHit struct {
	miss    bool
	x, y, z int
	face    int
	loc     vec
	inside  bool
}

// nearestDir は Direction.getApproximateNearest(x, y, z)。
func nearestDir(x, y, z float64) int {
	best, bd := dirNorth, math.Inf(-1)
	for d, n := range [6][3]float64{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}} {
		if v := x*n[0] + y*n[1] + z*n[2]; v > bd {
			best, bd = d, v
		}
	}
	return best
}

func opposite(d int) int { return d ^ 1 }

// clipBlocks は Level.clip(ClipContext(from, to, COLLIDER, NONE))。ブロックの当たり判定に触れた最初の場所を返す。
func (s *Server) clipBlocks(from, to vec) blockHit {
	miss := func() blockHit {
		d := from.Sub(to)
		return blockHit{miss: true, x: mob.Floor(to.X), y: mob.Floor(to.Y), z: mob.Floor(to.Z), face: nearestDir(d.X, d.Y, d.Z), loc: to}
	}
	if from == to {
		return miss()
	}
	lerp := func(d, a, b float64) float64 { return a + float64(d*(b-a)) }
	dx, dy, dz := lerp(-1.0e-7, to.X, from.X), lerp(-1.0e-7, to.Y, from.Y), lerp(-1.0e-7, to.Z, from.Z)
	gx, gy, gz := lerp(-1.0e-7, from.X, to.X), lerp(-1.0e-7, from.Y, to.Y), lerp(-1.0e-7, from.Z, to.Z)
	x, y, z := mob.Floor(gx), mob.Floor(gy), mob.Floor(gz)
	if h, ok := s.cellClip(x, y, z, from, to); ok {
		return h
	}
	ax, ay, az := dx-gx, dy-gy, dz-gz
	sign := func(v float64) int {
		switch {
		case v == 0:
			return 0
		case v > 0:
			return 1
		}
		return -1
	}
	sx, sy, sz := sign(ax), sign(ay), sign(az)
	stepX, stepY, stepZ := math.MaxFloat64, math.MaxFloat64, math.MaxFloat64
	if sx != 0 {
		stepX = float64(sx) / ax
	}
	if sy != 0 {
		stepY = float64(sy) / ay
	}
	if sz != 0 {
		stepZ = float64(sz) / az
	}
	frac := func(v float64) float64 { return v - math.Floor(v) }
	var fx, fy, fz float64
	if sx > 0 {
		fx = 1 - frac(gx)
	} else {
		fx = frac(gx)
	}
	if sy > 0 {
		fy = 1 - frac(gy)
	} else {
		fy = frac(gy)
	}
	if sz > 0 {
		fz = 1 - frac(gz)
	} else {
		fz = frac(gz)
	}
	m, n, o := stepX*fx, stepY*fy, stepZ*fz
	for m <= 1 || n <= 1 || o <= 1 {
		if m < n {
			if m < o {
				x += sx
				m += stepX
			} else {
				z += sz
				o += stepZ
			}
		} else if n < o {
			y += sy
			n += stepY
		} else {
			z += sz
			o += stepZ
		}
		if h, ok := s.cellClip(x, y, z, from, to); ok {
			return h
		}
	}
	return miss()
}

// cellClip は 1 マスの衝突の形に対する VoxelShape.clip(from, to, pos)。
func (s *Server) cellClip(x, y, z int, from, to vec) (blockHit, bool) {
	shape := s.collisionAt(x, y, z)
	if len(shape) == 0 {
		return blockHit{}, false
	}
	d := to.Sub(from)
	if d.LengthSqr() < 1.0e-7 {
		return blockHit{}, false
	}
	p := from.Add(d.Scale(0.001))
	px, py, pz := p.X-float64(x), p.Y-float64(y), p.Z-float64(z)
	for _, b := range shape {
		if px >= b[0] && px < b[3] && py >= b[1] && py < b[4] && pz >= b[2] && pz < b[5] {
			return blockHit{x: x, y: y, z: z, face: opposite(nearestDir(d.X, d.Y, d.Z)), loc: p, inside: true}, true
		}
	}
	scale := 1.0
	face := -1
	for _, b := range shape {
		box := mob.AABB{MinX: float64(x) + b[0], MinY: float64(y) + b[1], MinZ: float64(z) + b[2], MaxX: float64(x) + b[3], MaxY: float64(y) + b[4], MaxZ: float64(z) + b[5]}
		face = boxDirection(box, from, d, &scale, face)
	}
	if face < 0 {
		return blockHit{}, false
	}
	return blockHit{x: x, y: y, z: z, face: face, loc: from.Add(d.Scale(scale))}, true
}

// boxDirection は AABB.getDirection(箱の入る面だけを調べ、より近い当たりで scale を縮める)。
func boxDirection(b mob.AABB, from, d vec, scale *float64, dir int) int {
	pt := func(dSide, dA, dB, side, minA, maxA, minB, maxB, sSide, sA, sB float64, nd int) {
		t := (side - sSide) / dSide
		e := sA + float64(t*dA)
		f := sB + float64(t*dB)
		if 0 < t && t < *scale && minA-1.0e-7 < e && e < maxA+1.0e-7 && minB-1.0e-7 < f && f < maxB+1.0e-7 {
			*scale = t
			dir = nd
		}
	}
	if d.X > 1.0e-7 {
		pt(d.X, d.Y, d.Z, b.MinX, b.MinY, b.MaxY, b.MinZ, b.MaxZ, from.X, from.Y, from.Z, dirWest)
	} else if d.X < -1.0e-7 {
		pt(d.X, d.Y, d.Z, b.MaxX, b.MinY, b.MaxY, b.MinZ, b.MaxZ, from.X, from.Y, from.Z, dirEast)
	}
	if d.Y > 1.0e-7 {
		pt(d.Y, d.Z, d.X, b.MinY, b.MinZ, b.MaxZ, b.MinX, b.MaxX, from.Y, from.Z, from.X, dirDown)
	} else if d.Y < -1.0e-7 {
		pt(d.Y, d.Z, d.X, b.MaxY, b.MinZ, b.MaxZ, b.MinX, b.MaxX, from.Y, from.Z, from.X, dirUp)
	}
	if d.Z > 1.0e-7 {
		pt(d.Z, d.X, d.Y, b.MinZ, b.MinX, b.MaxX, b.MinY, b.MaxY, from.Z, from.X, from.Y, dirNorth)
	} else if d.Z < -1.0e-7 {
		pt(d.Z, d.X, d.Y, b.MaxZ, b.MinX, b.MaxX, b.MinY, b.MaxY, from.Z, from.X, from.Y, dirSouth)
	}
	return dir
}

// aabbClip は AABB.clip(from, to)(入る点。from が箱の中なら当たらない)。
func aabbClip(b mob.AABB, from, to vec) (vec, bool) {
	scale := 1.0
	d := to.Sub(from)
	if boxDirection(b, from, d, &scale, -1) < 0 {
		return vec{}, false
	}
	return from.Add(d.Scale(scale)), true
}

func (s *Server) chunkLoaded(x, z float64) bool {
	return s.level.Peek(mob.Floor(x)>>4, mob.Floor(z)>>4) != nil
}

// --- 当たる相手 ---

// projTarget は飛び道具が当たる相手(プレイヤーか動物)。
type projTarget struct {
	id  int32
	p   *Player
	m   *mob.Mob
	box mob.AABB
}

// projPlayerHeight は姿勢ごとの背の高さ(立ち 1.8、しゃがみ 1.5、泳ぎ・滑空 0.6、睡眠 0.2)。
func projPlayerHeight(p *Player) float64 {
	switch poseOf(p) {
	case 1, 3:
		return 0.6
	case 2:
		return 0.2
	case 5:
		return 1.5
	}
	return 1.8
}

func projPlayerBox(p *Player) mob.AABB {
	return mob.AABB{MinX: p.x - 0.3, MinY: p.y, MinZ: p.z - 0.3, MaxX: p.x + 0.3, MaxY: p.y + projPlayerHeight(p), MaxZ: p.z + 0.3}
}

// projTargets は当たりうる実体(生きていて、スペクテイターではない)のうち box に重なるもの。
func (s *Server) projTargets(box mob.AABB) []projTarget {
	var out []projTarget
	for _, p := range s.players {
		if !p.joined || p.sv.dead || p.gamemode == 3 {
			continue
		}
		if b := projPlayerBox(p); b.Intersects(box) {
			out = append(out, projTarget{id: p.eid, p: p, box: b})
		}
	}
	for _, e := range s.mh.ents {
		if m := e.m; m.IsAlive() && m.Box().Intersects(box) {
			out = append(out, projTarget{id: m.ID, m: m, box: m.Box()})
		}
	}
	return out
}

func (s *Server) arrowOwnerBox(a *entity.Arrow) (mob.AABB, bool) {
	if a.Owner == 0 {
		return mob.AABB{}, false
	}
	if p := s.players[a.Owner]; p != nil && p.joined && !p.sv.dead && p.gamemode != 3 {
		return projPlayerBox(p), true
	}
	if e := s.mh.ents[a.Owner]; e != nil && e.m.IsAlive() {
		return e.m.Box(), true
	}
	return mob.AABB{}, false
}

// --- 同期 ---

func (s *Server) arrowType(a *entity.Arrow) int32 {
	switch a.Kind {
	case entity.KindSpectralArrow:
		return spectralEntityTyp
	case entity.KindTrident:
		return tridentEntityType
	case entity.KindSnowball:
		return snowballEntityTyp
	case entity.KindEgg:
		return eggEntityType
	case entity.KindPearl:
		return pearlEntityType
	case entity.KindSplashPotion:
		return splashEntityType
	}
	return arrowEntityType
}

func (s *Server) arrowSpawnPackets(a *entity.Arrow) [][]byte {
	pk := proto.NewPacket(proto.PSpawnEntity)
	pk.VarInt(a.ID)
	pk.UUID(a.UUID)
	pk.VarInt(s.arrowType(a))
	pk.F64(a.X)
	pk.F64(a.Y)
	pk.F64(a.Z)
	pk.LpVec3(a.VX, a.VY, a.VZ)
	pk.I8(mob.PackDegrees(a.Pitch))
	pk.I8(mob.PackDegrees(a.Yaw))
	pk.I8(0)
	pk.VarInt(a.Owner) // Projectile.getAddEntityPacketData(撃った実体の番号)
	return [][]byte{pk.Frame(), arrowDataPacket(a, true)}
}

// arrowDataPacket は同期データ。full なら既定値と違うもの全部、そうでなければ変わったものだけ(なければ nil)。
func arrowDataPacket(a *entity.Arrow, full bool) []byte {
	pk := proto.NewPacket(pEntityData)
	pk.VarInt(a.ID)
	n := 0
	var flags int8
	if a.Fire > 0 {
		flags |= 1 // Entity の共有フラグ 0(燃えている)
	}
	if full || (a.Fire > 0) != a.SentFire {
		if flags != 0 || !full {
			pk.U8(0)
			pk.VarInt(0)
			pk.I8(flags)
			n++
		}
		a.SentFire = a.Fire > 0
	}
	if a.Kind >= entity.KindSnowball { // 投げるものは既定の見た目(アイテムの種類どおり)なので同期データは炎だけ(ポーションは ThrowableItemProjectile.DATA_ITEM_STACK も)
		if a.Kind == entity.KindSplashPotion && full {
			pk.U8(8)
			pk.VarInt(7) // EntityDataSerializers.ITEM_STACK
			writeStack(pk, stackFromEntity(a.Potion))
			n++
		}
		if n == 0 {
			return nil
		}
		pk.U8(0xff)
		return pk.Frame()
	}
	var af int8
	if a.Crit {
		af |= 1
	}
	if a.NoPhysics {
		af |= 2
	}
	if (full && af != 0) || (!full && af != a.SentFlags) {
		pk.U8(8)
		pk.VarInt(0)
		pk.I8(af)
		n++
	}
	a.SentFlags = af
	if (full && a.PierceLevel != 0) || (!full && a.PierceLevel != a.SentPierce) {
		pk.U8(9)
		pk.VarInt(0)
		pk.I8(a.PierceLevel)
		n++
	}
	a.SentPierce = a.PierceLevel
	if (full && a.InGround) || (!full && a.InGround != a.SentInGround) {
		pk.U8(10)
		pk.VarInt(8) // BOOLEAN
		pk.Bool(a.InGround)
		n++
	}
	a.SentInGround = a.InGround
	if a.Kind == entity.KindArrow { // Arrow.ID_EFFECT_COLOR(ティップ矢の色。なければ -1)
		color := int32(-1)
		if pst := arrowPickupStack(a); potionContentsNonEmpty(pst) {
			color = potionContentsColor(pst)
		}
		if (!a.ColorSent && color != -1) || (a.ColorSent && color != a.SentColor) {
			pk.U8(11)
			pk.VarInt(1) // EntityDataSerializers.INT
			pk.VarInt(color)
			n++
			a.ColorSent, a.SentColor = true, color
		}
	}
	if a.Kind == entity.KindTrident {
		if (full && a.Loyalty != 0) || (!full && a.Loyalty != a.SentLoyalty) {
			pk.U8(11)
			pk.VarInt(0)
			pk.I8(a.Loyalty)
			n++
		}
		a.SentLoyalty = a.Loyalty
		if (full && a.Foil) || (!full && a.Foil != a.SentFoil) {
			pk.U8(12)
			pk.VarInt(8)
			pk.Bool(a.Foil)
			n++
		}
		a.SentFoil = a.Foil
	}
	if n == 0 {
		return nil
	}
	pk.U8(0xff)
	return pk.Frame()
}

func (s *Server) sendArrows(p *Player) {
	for _, a := range s.arrows {
		for _, b := range s.arrowSpawnPackets(a) {
			p.send(b)
		}
	}
}

func (s *Server) removeEntities(ids ...int32) {
	if len(ids) == 0 {
		return
	}
	pk := proto.NewPacket(proto.PEntityDestroy)
	pk.VarInt(int32(len(ids)))
	for _, id := range ids {
		pk.VarInt(id)
	}
	s.broadcastJoined(pk.Frame())
}

// spawnArrow は Level.addFreshEntity。
func (s *Server) spawnArrow(a *entity.Arrow) {
	a.ID = s.nextEID
	s.nextEID++
	rand.Read(a.UUID[:])
	a.Sound = "minecraft:entity.arrow.hit"
	if a.Kind == entity.KindTrident {
		a.Sound = "minecraft:item.trident.hit"
	}
	s.arrows[a.ID] = a
	s.broadcastJoined(s.arrowSpawnPackets(a)...)
}

func (s *Server) syncArrow(a *entity.Arrow) {
	if b := arrowDataPacket(a, false); b != nil {
		s.broadcastJoined(b)
	}
	if a.NeedsSync || a.TickCount%20 == 0 {
		s.sendEntityTeleport(a.ID, a.X, a.Y, a.Z, a.VX, a.VY, a.VZ, a.Yaw, a.Pitch, false)
		a.NeedsSync = false
	}
}

func arrowBox(a *entity.Arrow) mob.AABB {
	sz := entity.ProjSize
	if a.Kind >= entity.KindSnowball {
		sz = 0.25 // 雪玉・卵・エンダーパールの大きさ
	}
	h := sz / 2
	return mob.AABB{MinX: a.X - h, MinY: a.Y, MinZ: a.Z - h, MaxX: a.X + h, MaxY: a.Y + sz, MaxZ: a.Z + h}
}
