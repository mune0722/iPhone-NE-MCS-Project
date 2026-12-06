package feature

import (
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// vegetationBlocks は VegetationBlock.canSurvive(下が supports_vegetation)の植物。
var vegetationBlocks = map[string]bool{
	"short_grass": true, "fern": true, "tall_grass": true, "large_fern": true,
	"sweet_berry_bush": true, "firefly_bush": true, "pink_petals": true, "wildflowers": true, "bush": true,
	"sunflower": true, "lilac": true, "rose_bush": true, "peony": true,
}

// survivable は simple_block が置く状態の canSurvive を正確に判定できるか(できない種類は未対応にする)。
func survivable(s uint16) bool {
	st := &blockstate.States[s]
	n := strings.TrimPrefix(st.Block, "minecraft:")
	if plantSupportTag(st.Block) != "" || st.FullCollision || st.Block == "minecraft:melon" || st.Block == "minecraft:pumpkin" {
		return true
	}
	switch n {
	case "brown_mushroom", "red_mushroom", "leaf_litter", "seagrass", "tall_seagrass", "lily_pad", "spore_blossom",
		"sugar_cane", "cactus", "mangrove_propagule":
		return true
	}
	return false
}

// plantSupportTag は VegetationBlock 系の「下に置けるブロックのタグ」(バニラの supports_* タグ)。
func plantSupportTag(block string) string {
	n := strings.TrimPrefix(block, "minecraft:")
	switch {
	case vegetationBlocks[n]:
		return "supports_vegetation"
	case n == "dead_bush" || n == "short_dry_grass" || n == "tall_dry_grass":
		return "supports_dry_vegetation"
	}
	if bt, ok := tagData.Block["small_flowers"]; ok {
		for _, v := range bt {
			if v == block {
				return "supports_vegetation"
			}
		}
	}
	return ""
}

func seagrassSupport(below uint16) bool {
	return blockstate.States[below].Sturdy[dirUp] == '1' && !BlockTag("cannot_support_seagrass")[below]
}

func canSurvive(reg *Region, s uint16, p Pos) bool {
	st := &blockstate.States[s]
	below := reg.State(p.X, p.Y-1, p.Z)
	switch strings.TrimPrefix(st.Block, "minecraft:") {
	case "brown_mushroom", "red_mushroom":
		// ブロックの明るさ・空の明るさは地物の段階ではまだ 0(光は後で計算される)ので < 13 は常に真
		return BlockTag("overrides_mushroom_light_requirement")[below] || isSolidRender(below)
	case "leaf_litter":
		return blockstate.States[below].Sturdy[dirUp] == '1'
	case "seagrass":
		return seagrassSupport(below)
	case "tall_seagrass":
		if st.Props["half"] == "upper" {
			b := &blockstate.States[below]
			return b.Block == st.Block && b.Props["half"] == "lower"
		}
		f := blockstate.States[reg.State(p.X, p.Y, p.Z)].Fluid
		return seagrassSupport(below) && f != nil && f.Type == "minecraft:water" && f.Amount == 8
	case "lily_pad":
		bf := FluidName(below)
		fluidOK := bf == "minecraft:water" // fluid タグ supports_lily_pad
		if FluidTag("supports_lily_pad")[bf] {
			fluidOK = true
		}
		return (fluidOK || BlockTag("supports_lily_pad")[below]) && FluidName(reg.State(p.X, p.Y, p.Z)) == "minecraft:empty"
	case "sugar_cane":
		if blockstate.States[below].Block == st.Block {
			return true
		}
		if BlockTag("supports_sugar_cane")[below] {
			b := Pos{p.X, p.Y - 1, p.Z}
			for _, d := range horizontalDirs {
				q := b.Move(d, 1)
				qs := reg.State(q.X, q.Y, q.Z)
				if FluidTag("supports_sugar_cane_adjacently")[FluidName(qs)] || BlockTag("supports_sugar_cane_adjacently")[qs] {
					return true
				}
			}
		}
		return false
	case "cactus":
		for _, d := range horizontalDirs {
			q := p.Move(d, 1)
			qs := reg.State(q.X, q.Y, q.Z)
			if blockstate.States[qs].Solid || FluidTag("lava")[FluidName(qs)] {
				return false
			}
		}
		bs := &blockstate.States[below]
		if bs.Block == st.Block || BlockTag("supports_cactus")[below] {
			return !blockstate.States[reg.State(p.X, p.Y+1, p.Z)].Liquid
		}
		return false
	case "mangrove_propagule":
		if st.Props["hanging"] == "true" {
			return blockstate.States[reg.State(p.X, p.Y+1, p.Z)].Block == "minecraft:mangrove_leaves"
		}
		return BlockTag("supports_mangrove_propagule")[below]
	case "spore_blossom":
		ab := reg.State(p.X, p.Y+1, p.Z)
		return blockstate.States[ab].Sturdy[dirDown] == '1' && FluidName(reg.State(p.X, p.Y, p.Z)) != "minecraft:water"
	}
	if strings.HasSuffix(st.Block, "_sapling") {
		return BlockTag("supports_vegetation")[below]
	}
	if t := plantSupportTag(st.Block); t != "" {
		if st.Props["half"] == "upper" {
			b := &blockstate.States[below]
			return b.Block == st.Block && b.Props["half"] == "lower"
		}
		return BlockTag(t)[below]
	}
	return true
}
