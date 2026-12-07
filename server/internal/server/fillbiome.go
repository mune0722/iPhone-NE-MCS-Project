package server

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

var pChunksBiomes = vanilla.Packet("play", "clientbound", "chunks_biomes")

// FillBiome は FillBiomeCommand.fill: 4×4×4 の区画(QuartPos)ごとに、箱の中で filter に合い、いまの値が biome と違うものを書き換える。
// 戻り値は変えた区画の数。読み込まれていないチャンクがあれば unloaded=true、1 つも変わらなければ count=0。
func (c cmdWorld) FillBiome(x0, y0, z0, x1, y1, z1 int, biome string, filter func(string) bool) (count int, unloaded bool) {
	l := c.s.level
	var cols []*chunk.Column
	for cz := z0 >> 4; cz <= z1>>4; cz++ {
		for cx := x0 >> 4; cx <= x1>>4; cx++ {
			col := l.Peek(cx, cz)
			if col == nil {
				return 0, true
			}
			cols = append(cols, col)
		}
	}
	target := uint16(registry.BiomeID(biome))
	names := map[uint16]string{}
	for n, id := range registry.Entries["minecraft:worldgen/biome"] {
		names[uint16(id)] = n
	}
	var changedCols []*chunk.Column
	for _, col := range cols {
		before := count
		for si := range col.Biomes {
			b := col.Biomes[si]
			if b == nil {
				continue
			}
			for i := range b {
				qx, qz, qy := i&3, (i>>2)&3, i>>4
				bx := col.X<<4 + qx<<2
				bz := col.Z<<4 + qz<<2
				by := chunk.MinY + si<<4 + qy<<2
				if bx < x0 || bx > x1 || by < y0 || by > y1 || bz < z0 || bz > z1 {
					continue
				}
				cur := b[i]
				if filter != nil && !filter(names[cur]) {
					continue
				}
				if cur != target {
					b[i] = target
					count++
				}
			}
		}
		if count != before {
			col.Dirty = true
			changedCols = append(changedCols, col)
		}
	}
	if count > 0 {
		c.s.resendBiomes(changedCols)
	}
	return count, false
}

// resendBiomes は ChunkMap.resendBiomesForChunks: そのチャンクを見ている人に ClientboundChunksBiomesPacket を送る。
func (s *Server) resendBiomes(cols []*chunk.Column) {
	for _, p := range s.players {
		if !p.joined {
			continue
		}
		var mine []*chunk.Column
		for _, c := range cols {
			if p.chunks[[2]int{c.X, c.Z}] {
				mine = append(mine, c)
			}
		}
		if len(mine) == 0 {
			continue
		}
		pk := proto.NewPacket(pChunksBiomes)
		pk.VarInt(int32(len(mine)))
		for _, c := range mine {
			pk.I64(int64(uint32(int32(c.X))) | int64(int32(c.Z))<<32)
			d := c.BiomeData(registry.PlainsIndex)
			pk.VarInt(int32(len(d)))
			pk.Write(d)
		}
		p.send(pk.Frame())
	}
}

var _ command.World = cmdWorld{}
