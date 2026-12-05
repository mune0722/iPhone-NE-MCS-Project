package surface

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/terrain"

// Aquifer は彫りの段階が使う NoiseChunk.aquifer()(terrain.Chunk が実装)。
type Aquifer interface {
	// Substance は Aquifer.computeSubstance(x, y, z, 0.0)。false は null(彫らない)。
	Substance(x, y, z int32) (terrain.Block, bool)
	// ScheduleFluid は直前の Substance の shouldScheduleFluidUpdate。
	ScheduleFluid() bool
}

// ApplyCarving は NoiseBasedChunkGenerator.applyCarvingMask: 彫りの印(visit が列ごとの区間を CarvingMask.visit と同じ順に渡す)を
// ブロックに反映する。Build の直後(同じチャンクのまま)に呼ぶこと。c.States・c.Surface・c.PostProcess を書き換える。
//
// 印のついたブロックごとに、Aquifer.computeSubstance(x, y, z, 0.0)(空気・水・溶岩)で置き換える(null なら彫らない、岩盤は彫らない)。
// 草ブロック/菌糸ブロックを彫った列では、直下の土を MaterialSystem.topMaterial(地表の規則)で置き直す。
func (s *System) ApplyCarving(c *Chunk, aq Aquifer, visit func(fn func(lx, lz, y0, y1 int32))) {
	b := &build{s: s, states: c.States, first: c.Surface, post: c.PostProcess}
	minX, minZ := c.CX*16, c.CZ*16
	s.comp.BeginVolume(minX, s.minY, minZ, 16, s.height, 16)
	defer s.comp.EndVolume()
	conv := [4]uint16{s.airID, s.stoneID, s.waterID, s.lavaID}
	cx := &ctx{s: s}
	visit(func(lx, lz, y0, y1 int32) {
		x, z := minX+lx, minZ+lz
		col := int(lz)*16 + int(lx)
		flag := false
		for y := y1; y >= y0; y-- {
			idx := int(y-s.minY)*256 + col
			st := b.states[idx]
			if s.isBedrock[st] {
				continue
			}
			if s.isGrassOrMycelium[st] {
				flag = true
			}
			blk, ok := aq.Substance(x, y, z)
			if !ok {
				continue
			}
			ns := conv[blk]
			b.put(int(lx), int(lz), y, ns)
			if aq.ScheduleFluid() && s.hasFluid[ns] {
				b.post = append(b.post, int32(idx))
			}
			if !flag {
				continue
			}
			by := y - 1
			bidx := int(by-s.minY)*256 + col
			if !s.isDirt[b.states[bidx]] {
				continue
			}
			gx := b.first[int(lz)*16+min(int(lx)+1, 15)] - b.first[int(lz)*16+max(int(lx)-1, 0)]
			gz := b.first[min(int(lz)+1, 15)*16+int(lx)] - b.first[max(int(lz)-1, 0)*16+int(lx)]
			cx.updateXZ(x, z, gx, gz)
			water := int32(noWater)
			if s.hasFluid[ns] {
				water = by + 1
			}
			cx.updateY(1, 1, water, by)
			if top, ok := s.rule(cx); ok {
				b.put(int(lx), int(lz), by, top)
				if s.hasFluid[top] {
					b.post = append(b.post, int32(bidx))
				}
			}
		}
	})
	c.Surface = b.first
	c.PostProcess = b.post
}
