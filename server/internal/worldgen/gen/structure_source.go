package gen

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/surface"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/terrain"
)

// SampleBiome はクォート座標のノイズバイオームを、チャンクの保存値を介さず気候から直接引く。
// バニラの BiomeSource.findBiomeHorizontal(同心円の要塞の位置探しや /locate biome)が使う BiomeResolver と同じ引き方。
func (g *Generator) SampleBiome(qx, qy, qz int32) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.list.Find(g.climate.Sample(qx, qy, qz))
}

// BaseHeight は NoiseBasedChunkGenerator.getBaseHeight(x, z, 高さ地図)。構造物の開始位置の高さ判定に使う。
func (g *Generator) BaseHeight(x, z int32, hm terrain.Heightmap) int32 {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.terr == nil {
		g.terr = terrain.New(g.Seed)
		g.surf = surface.New(g.terr.Compiler(), g.Seed)
	}
	return g.terr.BaseHeight(x, z, hm)
}
