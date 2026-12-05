package server

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/fluid"
)

// バケツで置いた水が流れ、変わったブロックが送信待ちに入ることを確認する。
func TestBucketWaterFlows(t *testing.T) {
	s := New(Config{Seed: 7}, nil, 0)
	x, z := 100, 100
	y := s.level.Height(x, z) + 1
	// 周りを空気にした平らな足場の上に水源を置く
	for dz := -10; dz <= 10; dz++ {
		for dx := -10; dx <= 10; dx++ {
			s.level.Set(x+dx, y-1, z+dz, uint16(stStoneForTest()))
			for dy := 0; dy < 6; dy++ {
				s.level.Set(x+dx, y+dy, z+dz, 0)
			}
		}
	}
	s.fl.SetBlock(x, y, z, uint16(stWater))
	if len(s.flChanged) == 0 {
		t.Fatal("置いたブロックが送信待ちに入っていない")
	}
	s.flushFluid()
	for i := 0; i < 60; i++ {
		s.fl.Tick()
	}
	if len(s.flChanged) == 0 {
		t.Fatal("流れたブロックが送信待ちに入っていない")
	}
	f := fluid.FluidOf(s.level.Get(x+3, y, z))
	if f.Kind != fluid.Water || f.Amount != 5 {
		t.Fatalf("3 マス先の水: %+v", f)
	}
	if f := fluid.FluidOf(s.level.Get(x+8, y, z)); !f.Empty() {
		t.Fatalf("届きすぎ: %+v", f)
	}
}

func stStoneForTest() int32 {
	id, _ := blockstate.ID("minecraft:stone", nil)
	return id
}
