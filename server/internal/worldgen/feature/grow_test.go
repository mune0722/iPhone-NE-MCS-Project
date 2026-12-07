package feature

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

type flatSrc struct{}

func (flatSrc) Seed() int64 { return 1 }
func (flatSrc) Terrain(cx, cz int32) []uint16 {
	out := make([]uint16, Height*256)
	g, _ := blockstate.ID("minecraft:grass_block", map[string]string{"snowy": "false"})
	d, _ := blockstate.ID("minecraft:dirt", nil)
	for y := MinY; y <= 63; y++ {
		for i := 0; i < 256; i++ {
			if y == 63 {
				out[(y-MinY)*256+i] = uint16(g)
			} else {
				out[(y-MinY)*256+i] = uint16(d)
			}
		}
	}
	return out
}
func (flatSrc) Biomes(cx, cz int32) (b [Sections][64]string) {
	for i := range b {
		for j := range b[i] {
			b[i][j] = "minecraft:plains"
		}
	}
	return
}
func (flatSrc) NoiseBiome(qx, qy, qz int32) string { return "minecraft:plains" }

// 苗木の木(oak)が平地に置け、丸太を含む差分が返る。
func TestPlaceConfiguredOak(t *testing.T) {
	ch, ok, err := PlaceConfigured(flatSrc{}, "oak", NewWGRandom(5), Pos{8, 64, 8})
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	logs := 0
	for _, c := range ch {
		if blockstate.States[c.State].Block == "minecraft:oak_log" {
			logs++
		}
	}
	if logs < 4 {
		t.Fatalf("logs=%d changes=%d", logs, len(ch))
	}
}
