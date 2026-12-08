package server

import (
	"sort"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
)

// Players は mob.PlayerSource(ServerLevel.players。入った順=エンティティ ID 順)。
func (w mobWorld) Players() []mob.PlayerInfo {
	ps := make([]*Player, 0, len(w.s.players))
	for _, p := range w.s.players {
		if p.joined {
			ps = append(ps, p)
		}
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].eid < ps[j].eid })
	out := make([]mob.PlayerInfo, 0, len(ps))
	for _, p := range ps {
		out = append(out, mob.PlayerInfo{
			ID: p.eid, X: p.x, Y: p.y, Z: p.z, EyeY: p.y + p.eyeHeight(),
			Alive: p.sv.health > 0, Spectator: p.gamemode == 3, Creative: p.gamemode == 1,
			Visibility: p.visibilityPercent(),
			XRot:       p.pitch, YRot: p.yaw, Box: projPlayerBox(p),
			Main: itemNameOf(p.inv[36+p.held]), Off: itemNameOf(p.inv[45]),
		})
	}
	return out
}

// visibilityPercent は LivingEntity.getVisibilityPercent(target なし)。
// しゃがみ(isDiscrete)は ×0.8、透明のときは防具で隠れていない割合(最低 0.1)×0.7。
// 「要確認」: 防具に付けた頭のアイテム(ドクロ等)での補正は入れていない。
func (p *Player) visibilityPercent() float64 {
	d := 1.0
	if p.sneak {
		d *= 0.8
	}
	if p.hasEffect("minecraft:invisibility") {
		n := 0
		for i := 5; i <= 8; i++ {
			if !p.inv[i].empty() {
				n++
			}
		}
		f := float32(n) / 4
		if f < 0.1 {
			f = 0.1
		}
		d *= float64(float32(0.7) * f)
	}
	return d
}

// MaxLocalRawBrightness は LevelReader.getMaxLocalRawBrightness(pos)。
// max(ブロック光, 空の光 - skyDarken)。読み込まれていない所は 0(区画なしは空の光 15)。
func (w mobWorld) MaxLocalRawBrightness(x, y, z int) int {
	if x < -30000000 || z < -30000000 || x >= 30000000 || z >= 30000000 {
		return 15
	}
	if y < chunk.MinY || y >= chunk.MinY+chunk.Height {
		return max(0, 15-w.s.world.skyDarken()) // 範囲外は空の光 15 とみなす(要確認)
	}
	c := w.s.level.Peek(x>>4, z>>4)
	if c == nil {
		return 0
	}
	sec := c.Sections[(y-chunk.MinY)>>4]
	sky, blk := 15, 0
	if sec != nil {
		s, b := sec.Light(x, y, z)
		sky, blk = int(s), int(b)
	}
	return max(blk, sky-w.s.world.skyDarken())
}
