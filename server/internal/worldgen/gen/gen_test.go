package gen

import (
	"testing"
	"time"
)

func TestBiomesSpeed(t *testing.T) {
	g := New(12345)
	t0 := time.Now()
	b := g.Biomes(0, 0)
	t.Logf("1チャンクのバイオーム: %v  例 %s %s", time.Since(t0), b[0][0], b[23][63])
}

func TestSpawnOrigin(t *testing.T) {
	t0 := time.Now()
	x, z := New(12345).SpawnOrigin()
	t.Logf("シード 12345 の出発点 (%d, %d) %v", x, z, time.Since(t0))
}
