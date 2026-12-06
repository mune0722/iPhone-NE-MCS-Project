package gen

// SampleBiome はクォート座標のノイズバイオームを、チャンクの保存値を介さず気候から直接引く。
// バニラの BiomeSource.findBiomeHorizontal(同心円の要塞の位置探しや /locate biome)が使う BiomeResolver と同じ引き方。
func (g *Generator) SampleBiome(qx, qy, qz int32) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.list.Find(g.climate.Sample(qx, qy, qz))
}
