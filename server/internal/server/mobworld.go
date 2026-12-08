package server

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"sort"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

var pLevelEvent = vanilla.Packet("play", "clientbound", "level_event")

// MobsIn は mob.MobSource(Level.getEntitiesOfClass の入り口。ID の小さい順。要確認: 本物は区画ごとの並び)。
func (w mobWorld) MobsIn(b mob.AABB) []*mob.Mob {
	var out []*mob.Mob
	for _, e := range w.s.mh.ents {
		if !e.m.Removed && e.m.Box().Intersects(b) {
			out = append(out, e.m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// AddChild は mob.ChildSpawner(繁殖で生まれた子。finalizeSpawn はしない)。
func (w mobWorld) AddChild(t *mob.Type, x, y, z float64) *mob.Mob {
	return w.s.addMob(t, x, y, z, 0, 0, false)
}

// GameRule は mob.RuleSource。
func (w mobWorld) GameRule(name string) bool { return w.s.rules.Bool(name) }

// SpawnXP は mob.OrbSpawner。
func (w mobWorld) SpawnXP(x, y, z float64, v int) { w.s.spawnOrb(x, y, z, v) }

// SetBlockState は mob.BlockEditor(Level.setBlock(pos, state, 2): 近隣更新なしで送るだけ)。
func (w mobWorld) SetBlockState(x, y, z int, state uint16) {
	w.s.level.Set(x, y, z, state)
	w.s.blockUpdate(x, y, z, nil)
}

// DestroyBlock は Level.destroyBlock(pos, drop)。要確認: 水を含むブロックは空気にしてしまう(流体の残し方は未対応)。
func (w mobWorld) DestroyBlock(x, y, z int, drop bool) {
	old := w.s.level.Get(x, y, z)
	if old == 0 {
		return
	}
	w.LevelEvent(2001, x, y, z, int32(old))
	if drop {
		w.s.dropBlockLootNoTool(x, y, z, old)
	}
	w.SetBlockState(x, y, z, 0)
}

// LevelEvent は Level.levelEvent(type, pos, data)(64 ブロック以内の人に送る)。
func (w mobWorld) LevelEvent(ev int32, x, y, z int, data int32) {
	pk := proto.NewPacket(pLevelEvent)
	pk.I32(ev)
	pk.Position(x, y, z)
	pk.I32(data)
	pk.Bool(false)
	b := pk.Frame()
	for _, p := range w.s.players {
		if !p.joined {
			continue
		}
		dx, dy, dz := p.x-(float64(x)+0.5), p.y-(float64(y)+0.5), p.z-(float64(z)+0.5)
		if dx*dx+dy*dy+dz*dz < 64*64 {
			p.send(b)
		}
	}
}

// SendParticle は mob.ParticleSender。
func (k mobSink) SendParticle(name string, x, y, z float64, count int, dx, dy, dz, speed float64) {
	k.s.sendParticle(name, x, y, z, int32(count), dx, dy, dz, speed)
}

// LevelNextBoolean は mob.LevelRandom(ServerLevel.getRandom().nextBoolean())。
func (w mobWorld) LevelNextBoolean() bool { return w.s.rnd.Intn(2) == 1 }

// stateAt はブロックの状態(読み込まれていなければ空気)。
func (w mobWorld) stateAt(x, y, z int) *blockstate.State {
	v, _ := w.State(x, y, z)
	return &blockstate.States[v]
}
