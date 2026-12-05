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
