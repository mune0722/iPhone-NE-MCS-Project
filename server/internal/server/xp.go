package server

import (
	"crypto/rand"
	"math"
	mrand "math/rand/v2"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// 経験値(Player の experienceLevel・experienceProgress・totalExperience と ExperienceOrb)。

var (
	pSetExperience = vanilla.Packet("play", "clientbound", "set_experience")
	orbEntityType  = vanilla.Registries["minecraft:entity_type"]["minecraft:experience_orb"]
)

// xpNeeded は Player.getXpNeededForNextLevel。
func xpNeeded(level int32) int32 {
	switch {
	case level >= 30:
		return 112 + (level-30)*9
	case level >= 15:
		return 37 + (level-15)*5
	}
	return 7 + level*2
}

// giveExperiencePoints は Player.giveExperiencePoints。
func (s *Server) giveExperiencePoints(p *Player, n int32) {
	sv := &p.sv
	sv.xpProgress += float32(n) / float32(xpNeeded(sv.xpLevel))
	sv.xpTotal = int32(min(max(int64(sv.xpTotal)+int64(n), 0), math.MaxInt32))
	for sv.xpProgress < 0 {
		f := sv.xpProgress * float32(xpNeeded(sv.xpLevel))
		if sv.xpLevel > 0 {
			s.giveExperienceLevels(p, -1)
			sv.xpProgress = 1 + f/float32(xpNeeded(sv.xpLevel))
		} else {
			s.giveExperienceLevels(p, -1)
			sv.xpProgress = 0
		}
	}
	for sv.xpProgress >= 1 {
		sv.xpProgress = (sv.xpProgress - 1) * float32(xpNeeded(sv.xpLevel))
		s.giveExperienceLevels(p, 1)
		sv.xpProgress /= float32(xpNeeded(sv.xpLevel))
	}
}

// giveExperienceLevels は Player.giveExperienceLevels(5 の倍数で音)。
func (s *Server) giveExperienceLevels(p *Player, n int32) {
	sv := &p.sv
	sv.xpLevel = max(sv.xpLevel+n, 0)
	if sv.xpLevel < 0 {
		sv.xpLevel, sv.xpProgress, sv.xpTotal = 0, 0, 0
	}
	if n > 0 && sv.xpLevel%5 == 0 && float64(sv.lastLevelUp) < float64(s.tick)-100 {
		f := float32(1)
		if sv.xpLevel <= 30 {
			f = float32(sv.xpLevel) / 30
		}
		s.playSoundTo(p, "minecraft:entity.player.levelup", 7, p.x, p.y, p.z, f*0.75, 1)
		sv.lastLevelUp = s.tick
	}
}

func (p *Player) sendExperience() {
	sv := &p.sv
	sv.lastXp = sv.xpTotal
	sv.lastXpLevel, sv.lastXpProgress = sv.xpLevel, sv.xpProgress
	pk := proto.NewPacket(pSetExperience)
	pk.F32(sv.xpProgress)
	pk.VarInt(sv.xpLevel)
	pk.VarInt(sv.xpTotal)
	p.send(pk.Frame())
}

// awardExperience は ExperienceOrb.award(まとめられる近くのオーブがあればそれに足す)。
func (s *Server) awardExperience(x, y, z float64, amount int) {
	for amount > 0 {
		v := entity.ExperienceValue(amount)
		amount -= v
		if !s.mergeToExistingOrb(x, y, z, v) {
			s.spawnOrb(x, y, z, v)
		}
	}
}

func (s *Server) mergeToExistingOrb(x, y, z float64, v int) bool {
	box := entity.AABB{MinX: x - 0.5, MinY: y - 0.5, MinZ: z - 0.5, MaxX: x + 0.5, MaxY: y + 0.5, MaxZ: z + 0.5}
	id := int32(mrand.IntN(40))
	for _, o := range s.orbs {
		if o.Box().Intersects(box) && o.CanMerge(id, v) {
			o.Count++
			o.Age = 0
			return true
		}
	}
	return false
}

func (s *Server) spawnOrb(x, y, z float64, v int) {
	o := &entity.Orb{
		ID: s.nextEID, X: x, Y: y, Z: z, Value: v, Count: 1,
		VX: (mrand.Float64()*0.2 - 0.1) * 2, VY: mrand.Float64() * 0.2 * 2, VZ: (mrand.Float64()*0.2 - 0.1) * 2,
	}
	rand.Read(o.UUID[:])
	s.nextEID++
	s.orbs[o.ID] = o
	s.broadcastJoined(orbSpawnPackets(o)...)
}

func orbSpawnPackets(o *entity.Orb) [][]byte {
	pk := proto.NewPacket(proto.PSpawnEntity)
	pk.VarInt(o.ID)
	pk.UUID(o.UUID)
	pk.VarInt(orbEntityType)
	pk.F64(o.X)
	pk.F64(o.Y)
	pk.F64(o.Z)
	pk.LpVec3(o.VX, o.VY, o.VZ)
	pk.I8(0)
	pk.I8(0)
	pk.I8(0)
	pk.VarInt(0)
	d := proto.NewPacket(pEntityData)
	d.VarInt(o.ID)
	d.U8(8)     // ExperienceOrb.DATA_VALUE
	d.VarInt(1) // INT
	d.VarInt(int32(o.Value))
	d.U8(0xff)
	return [][]byte{pk.Frame(), d.Frame()}
}

// tickOrbs はオーブを動かし、まとめ、プレイヤーに拾わせる。
func (s *Server) tickOrbs() {
	if len(s.orbs) == 0 {
		return
	}
	w := itemWorld{s.level}
	var gone []int32
	for _, o := range s.orbs {
		if o.Removed {
			continue
		}
		var target *Player
		follow := func() (float64, float64, float64, bool) {
			// followNearbyPlayer:8 ブロック以内のいちばん近いプレイヤー(スペクテイター・死亡中は除く)
			best := 64.0
			for _, p := range s.players {
				if !p.joined || p.gamemode == 3 || p.sv.dead {
					continue
				}
				dx, dy, dz := p.x-o.X, p.y-o.Y, p.z-o.Z
				if d := dx*dx + dy*dy + dz*dz; d < best {
					best, target = d, p
				}
			}
			if target == nil {
				return 0, 0, 0, false
			}
			return target.x, target.y + target.eyeHeight()/2, target.z, true
		}
		if o.Tick(w, follow, mrand.Float32) {
			bb := o.Box().Inflate(0.5, 0.5, 0.5)
			for _, q := range s.orbs {
				if q != o && !q.Removed && q.CanMerge(o.ID, o.Value) && bb.Intersects(q.Box()) {
					o.Merge(q)
					gone = append(gone, q.ID)
				}
			}
		}
		if o.HasImpulse {
			o.HasImpulse = false
			m := proto.NewPacket(pEntityMotion)
			m.VarInt(o.ID)
			m.LpVec3(o.VX, o.VY, o.VZ)
			s.broadcastJoined(m.Frame())
		}
		// Player.touch → ExperienceOrb.playerTouch
		for _, p := range s.players {
			if o.Removed || !p.joined || p.gamemode == 3 || p.sv.dead || p.sv.takeXpDelay > 0 {
				continue
			}
			pb := entity.AABB{MinX: p.x - 0.3, MinY: p.y, MinZ: p.z - 0.3, MaxX: p.x + 0.3, MaxY: p.y + 1.8, MaxZ: p.z + 0.3}.Inflate(1, 0.5, 1)
			if !pb.Intersects(o.Box()) {
				continue
			}
			p.sv.takeXpDelay = 2
			tk := proto.NewPacket(pTakeItem)
			tk.VarInt(o.ID)
			tk.VarInt(p.eid)
			tk.VarInt(1)
			s.broadcastJoined(tk.Frame())
			// 修繕(mending)はエンチャントが未対応
			if o.Value > 0 {
				s.giveExperiencePoints(p, int32(o.Value))
			}
			o.Count--
			if o.Count == 0 {
				o.Removed = true
			}
		}
		if o.Removed {
			gone = append(gone, o.ID)
		}
	}
	if len(gone) > 0 {
		pk := proto.NewPacket(proto.PEntityDestroy)
		pk.VarInt(int32(len(gone)))
		for _, id := range gone {
			pk.VarInt(id)
			delete(s.orbs, id)
		}
		s.broadcastJoined(pk.Frame())
	}
}

// blockExperience は壊したブロックの経験値(DropExperienceBlock.xpRange など。tools/xp-oracle で確認)。
func blockExperience(block string) int {
	u := func(lo, hi int) int { return lo + mrand.IntN(hi-lo+1) } // UniformInt
	switch block {
	case "minecraft:coal_ore", "minecraft:deepslate_coal_ore":
		return u(0, 2)
	case "minecraft:nether_gold_ore":
		return u(0, 1)
	case "minecraft:lapis_ore", "minecraft:deepslate_lapis_ore", "minecraft:nether_quartz_ore":
		return u(2, 5)
	case "minecraft:diamond_ore", "minecraft:deepslate_diamond_ore", "minecraft:emerald_ore", "minecraft:deepslate_emerald_ore":
		return u(3, 7)
	case "minecraft:redstone_ore", "minecraft:deepslate_redstone_ore":
		return u(1, 5)
	case "minecraft:sculk":
		return 1
	case "minecraft:sculk_catalyst", "minecraft:sculk_sensor", "minecraft:calibrated_sculk_sensor", "minecraft:sculk_shrieker":
		return 5
	case "minecraft:spawner":
		return 15 + mrand.IntN(15) + mrand.IntN(15)
	}
	return 0
}

// sendOrbs は参加したプレイヤーにオーブを見せる。
func (s *Server) sendOrbs(p *Player) {
	for _, o := range s.orbs {
		for _, b := range orbSpawnPackets(o) {
			p.send(b)
		}
	}
}

// playSoundTo は本人だけに音を送る。
func (s *Server) playSoundTo(p *Player, name string, source int32, x, y, z float64, volume, pitch float32) {
	id, ok := vanilla.Registries["minecraft:sound_event"][name]
	if !ok {
		return
	}
	pk := proto.NewPacket(pSound)
	pk.VarInt(id + 1)
	pk.VarInt(source)
	pk.I32(int32(floorF(x * 8)))
	pk.I32(int32(floorF(y * 8)))
	pk.I32(int32(floorF(z * 8)))
	pk.F32(volume)
	pk.F32(pitch)
	pk.I64(mrand.Int64())
	p.send(pk.Frame())
}
