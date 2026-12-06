package gen

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"

// NoiseBiome はクォート座標のノイズバイオーム(BiomeManager がズームしたあと引く先)。
// y はバニラのチャンクの保存範囲(クォート -16..79)に収める。
func (g *Generator) NoiseBiome(qx, qy, qz int32) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.noiseBiome(qx, min(max(qy, MinY>>2), (MinY>>2)+Sections*4-1), qz)
}

type featureSource struct{ g *Generator }

// FeatureSource は地物の段階(feature.World)に渡す入口。地物は彫りまで終えたチャンクの上で動く。
func (g *Generator) FeatureSource() feature.Source { return featureSource{g} }

func (s featureSource) Seed() int64 { return s.g.Seed }
func (s featureSource) Terrain(cx, cz int32) []uint16 {
	return append([]uint16(nil), s.g.Carve(cx, cz).States...)
}
func (s featureSource) Biomes(cx, cz int32) [feature.Sections][64]string {
	return s.g.Biomes(int(cx), int(cz))
}
func (s featureSource) NoiseBiome(qx, qy, qz int32) string { return s.g.NoiseBiome(qx, qy, qz) }

// SampleBiome はクォート座標 1 点のノイズバイオーム(BiomeSource.getNoiseBiome をそのまま引く。
// チャンクごとの表を作らないので、/locate のように遠くを点々と調べる用途に向く。高さのクランプはしない)。
func (g *Generator) SampleBiome(qx, qy, qz int32) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.list.ResetHint()
	return g.list.Find(g.climate.Sample(qx, qy, qz))
}
