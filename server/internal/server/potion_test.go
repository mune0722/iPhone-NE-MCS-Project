package server

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
)

func TestSplashPotionHitsPlayer(t *testing.T) {
	s, p := projTestServer()
	st := stack{id: item.ID("minecraft:splash_potion"), n: 1}
	st.setComp("minecraft:potion_contents", map[string]any{"potion": "minecraft:swiftness"})
	a := &entity.Arrow{Kind: entity.KindSplashPotion, TickCount: 5, X: p.x, Y: p.y, Z: p.z, Potion: entity.Stack{Item: "minecraft:splash_potion", Count: 1, Comp: st.comp}}
	s.splashPotionHit(a, nil, blockHit{miss: true})
	e := p.sv.effects["minecraft:speed"]
	if e == nil || e.dur != 3600 || !a.Removed {
		t.Fatalf("効果が付いていない: %+v", e)
	}
	// 離れるほど短くなる(距離 2 → 1 - 2/4 = 0.5 の半分程度)
	p.sv.effects = nil
	a.X += 2
	a.Removed = false
	s.splashPotionHit(a, nil, blockHit{miss: true})
	if e := p.sv.effects["minecraft:speed"]; e == nil || e.dur >= 3600 || e.dur < 1500 {
		t.Fatalf("距離で減っていない: %+v", e)
	}
	if c := potionContentsColor(st); c != -16777216|0x33<<16|0xEB<<8|0xFF {
		t.Fatalf("色 %x", c)
	}
}

func TestTippedArrowEffect(t *testing.T) {
	s, p := projTestServer()
	st := stack{id: item.ID("minecraft:tipped_arrow"), n: 1}
	st.setComp("minecraft:potion_contents", map[string]any{"potion": "minecraft:swiftness"})
	a := &entity.Arrow{Kind: entity.KindArrow, PickupItem: "minecraft:tipped_arrow", PickupCount: 1, PickupComp: st.comp}
	s.arrowPostHurt(a, projTarget{p: p})
	if e := p.sv.effects["minecraft:speed"]; e == nil || e.dur != 450 { // 3600 × 0.125
		t.Fatalf("ティップ矢の効果: %+v", e)
	}
	if b := arrowDataPacket(a, true); b == nil {
		t.Fatal("色の同期データがない")
	}
}
