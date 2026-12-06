package terrain

// Heightmap は構造物の生成が使う高さ地図の種類(生成中のもの)。
type Heightmap int

const (
	// WorldSurfaceWG は WORLD_SURFACE_WG(空気でない最上段)。
	WorldSurfaceWG Heightmap = iota
	// OceanFloorWG は OCEAN_FLOOR_WG(動きを遮る最上段。水・溶岩は含まない)。
	OceanFloorWG
)

// BaseHeight は NoiseBasedChunkGenerator.getBaseHeight(x, z, 種類)。
// iterateNoiseColumn と同じく、1×高さ×1 の体積で密度と帯水層を求め、上から最初に条件を満たす段の y+1 を返す(なければ最低 Y)。
// ビーダイファイア(構造物の地形補正)は入らない(StructureManager.EMPTY)。
func (g *Generator) BaseHeight(x, z int32, hm Heightmap) int32 {
	aq := newAquiferBox(g, x, g.minY, z, 1, g.height, 1)
	// 列を含むセルの角の値を覚えておく(結果は変わらない。速度だけ)。
	g.comp.BeginVolume(floorDiv(x, 4)*4, g.minY, floorDiv(z, 4)*4, 4, g.height, 4)
	defer g.comp.EndVolume()
	for y := g.minY + g.height - 1; y >= g.minY; y-- {
		d := g.final.Sample(x, y, z)
		b, ok := aq.computeSubstance(x, y, z, float64(d))
		if !ok {
			b = Stone
		}
		if hm == WorldSurfaceWG && b != Air || hm == OceanFloorWG && b == Stone {
			return y + 1
		}
	}
	return g.minY
}
