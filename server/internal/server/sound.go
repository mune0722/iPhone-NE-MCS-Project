package server

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

var (
	pStopSound = vanilla.Packet("play", "clientbound", "stop_sound")
	pParticles = vanilla.Packet("play", "clientbound", "level_particles")
)

// SendSound は ClientboundSoundPacket(音は直接の Holder で、範囲は可変=固定範囲なし)。
func (c cmdPlayer) SendSound(id string, source int, x, y, z float64, volume, pitch float32, seed int64) {
	pk := proto.NewPacket(pSound)
	pk.VarInt(0) // Holder.direct
	pk.String(id)
	pk.Bool(false) // fixedRange なし
	pk.VarInt(int32(source))
	pk.I32(int32(x * 8))
	pk.I32(int32(y * 8))
	pk.I32(int32(z * 8))
	pk.F32(volume)
	pk.F32(pitch)
	pk.I64(seed)
	c.p.send(pk.Frame())
}

// StopSound は ClientboundStopSoundPacket(source < 0 は指定なし、sound が空なら指定なし)。
func (c cmdPlayer) StopSound(source int, sound string) {
	pk := proto.NewPacket(pStopSound)
	var flags uint8
	if source >= 0 {
		flags |= 1
	}
	if sound != "" {
		flags |= 2
	}
	pk.U8(flags)
	if source >= 0 {
		pk.VarInt(int32(source))
	}
	if sound != "" {
		pk.String(sound)
	}
	c.p.send(pk.Frame())
}

// SendParticle は ServerLevel.sendParticles(player, …) 相当。範囲外(通常 32、force は 512)なら送らず false。
// hasData(ブロックや色などの付随データがある粒子)は付随データを書けないので送らない(見えた数には入れる)。
func (c cmdPlayer) SendParticle(id string, hasData, force bool, x, y, z float64, dx, dy, dz, speed float32, count int) bool {
	p := c.p
	limit := 32.0
	if force {
		limit = 512
	}
	// BlockPos.closerToCenterThan(pos, d): 中心(+0.5)との距離の二乗が d の二乗より小さい
	bx, by, bz := int(math.Floor(p.x)), int(math.Floor(p.y)), int(math.Floor(p.z))
	ex, ey, ez := float64(bx)+0.5-x, float64(by)+0.5-y, float64(bz)+0.5-z
	if ex*ex+ey*ey+ez*ez >= limit*limit {
		return false
	}
	if hasData {
		return true
	}
	tid, ok := registry.Entries["minecraft:particle_type"][id]
	if !ok {
		return true
	}
	pk := proto.NewPacket(pParticles)
	pk.VarInt(tid)
	pk.Bool(force)
	pk.Bool(false)
	pk.F64(x)
	pk.F64(y)
	pk.F64(z)
	pk.F32(dx)
	pk.F32(dy)
	pk.F32(dz)
	pk.F32(speed)
	pk.F32(speed)
	pk.F32(speed)
	pk.VarInt(int32(count))
	pk.VarInt(0) // RandomizationType.DEFAULT
	p.send(pk.Frame())
	return true
}
