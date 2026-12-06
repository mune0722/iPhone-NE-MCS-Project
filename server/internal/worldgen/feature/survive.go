package feature

import (
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// vegetationBlocks は VegetationBlock.canSurvive(下が supports_vegetation)の植物。
var vegetationBlocks = map[string]bool{
	"short_grass": true, "fern": true, "tall_grass": true, "large_fern": true,
	"sweet_berry_bush": true, "firefly_bush": true, "pink_petals": true, "wildflowers": true, "bush": true,
	"sunflower": true, "lilac": true, "rose_bush": true, "peony": true, "red_shrub": true,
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
		"sugar_cane", "cactus", "mangrove_propagule", "fire", "soul_fire", "pale_moss_carpet", "moss_carpet", "small_dripleaf":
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
	case n == "crimson_roots":
		return "supports_crimson_roots"
	case n == "warped_roots":
		return "supports_warped_roots"
	case n == "nether_sprouts":
		return "supports_nether_sprouts"
	case n == "azalea" || n == "flowering_azalea":
		return "supports_azalea"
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
	case "fire":
		// FireBlock.canSurvive: 下面が頑丈、またはいずれかの隣が燃える
		if blockstate.States[below].Sturdy[dirUp] == '1' {
			return true
		}
		for d := 0; d < 6; d++ {
			q := p.Move(d, 1)
			if canBurn(reg.State(q.X, q.Y, q.Z)) {
				return true
			}
		}
		return false
	case "soul_fire":
		return BlockTag("soul_fire_base_blocks")[below]
	case "moss_carpet":
		// CarpetBlock.canSurvive: 下が空気でない
		return !blockstate.States[below].Air
	case "pale_moss_carpet":
		if st.Props["bottom"] == "true" {
			return !blockstate.States[below].Air
		}
		b := &blockstate.States[below]
		return b.Block == st.Block && b.Props["bottom"] == "true"
	case "small_dripleaf":
		if st.Props["half"] == "upper" {
			b := &blockstate.States[below]
			return b.Block == st.Block && b.Props["half"] == "lower"
		}
		// mayPlaceOn: supports_small_dripleaf タグ || (植物位置が水源 && VegetationBlock.mayPlaceOn)
		if BlockTag("supports_small_dripleaf")[below] {
			return true
		}
		f := blockstate.States[reg.State(p.X, p.Y, p.Z)].Fluid
		return f != nil && f.Type == "minecraft:water" && f.Source && BlockTag("supports_vegetation")[below]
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

// flammableBlocks は FireBlock.bootStrap の setFlammable で igniteOdds > 0 になるブロック(26.3 の javap から)。
var flammableBlocks = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields(`oak_planks spruce_planks birch_planks jungle_planks acacia_planks cherry_planks dark_oak_planks pale_oak_planks poplar_planks mangrove_planks bamboo_planks bamboo_mosaic oak_slab spruce_slab birch_slab jungle_slab acacia_slab cherry_slab dark_oak_slab pale_oak_slab poplar_slab mangrove_slab bamboo_slab bamboo_mosaic_slab oak_fence_gate spruce_fence_gate birch_fence_gate jungle_fence_gate acacia_fence_gate cherry_fence_gate dark_oak_fence_gate pale_oak_fence_gate poplar_fence_gate mangrove_fence_gate bamboo_fence_gate oak_fence spruce_fence birch_fence jungle_fence acacia_fence cherry_fence dark_oak_fence pale_oak_fence poplar_fence mangrove_fence bamboo_fence oak_stairs birch_stairs spruce_stairs jungle_stairs acacia_stairs cherry_stairs dark_oak_stairs pale_oak_stairs poplar_stairs mangrove_stairs bamboo_stairs bamboo_mosaic_stairs oak_log spruce_log birch_log jungle_log acacia_log cherry_log pale_oak_log poplar_log dark_oak_log mangrove_log bamboo_block stripped_oak_log stripped_spruce_log stripped_birch_log stripped_jungle_log stripped_acacia_log stripped_cherry_log stripped_dark_oak_log stripped_pale_oak_log stripped_poplar_log stripped_mangrove_log stripped_bamboo_block stripped_oak_wood stripped_spruce_wood stripped_birch_wood stripped_jungle_wood stripped_acacia_wood stripped_cherry_wood stripped_dark_oak_wood stripped_pale_oak_wood stripped_poplar_wood stripped_mangrove_wood oak_wood spruce_wood birch_wood jungle_wood acacia_wood cherry_wood pale_oak_wood poplar_wood dark_oak_wood mangrove_wood mangrove_roots oak_leaves spruce_leaves birch_leaves jungle_leaves acacia_leaves cherry_leaves dark_oak_leaves pale_oak_leaves mangrove_leaves red_poplar_leaves orange_poplar_leaves yellow_poplar_leaves bookshelf tnt short_grass fern dead_bush short_dry_grass tall_dry_grass sunflower lilac rose_bush peony red_shrub tall_grass large_fern dandelion golden_dandelion poppy open_eyeblossom closed_eyeblossom blue_orchid allium azure_bluet red_tulip orange_tulip white_tulip pink_tulip oxeye_daisy cornflower lily_of_the_valley torchflower pitcher_plant wither_rose pink_petals wildflowers leaf_litter cactus_flower vine coal_block hay_block target pale_moss_block pale_moss_carpet pale_hanging_moss dried_kelp_block bamboo scaffolding lectern composter sweet_berry_bush beehive bee_nest azalea_leaves flowering_azalea_leaves cave_vines cave_vines_plant spore_blossom azalea flowering_azalea big_dripleaf big_dripleaf_stem small_dripleaf hanging_roots glow_lichen firefly_bush bush acacia_shelf bamboo_shelf birch_shelf cherry_shelf dark_oak_shelf jungle_shelf mangrove_shelf poplar_shelf oak_shelf pale_oak_shelf spruce_shelf straw_bed`) {
		m["minecraft:"+n] = true
	}
	// ColorCollection(WOOL / WOOL_STAIRS / WOOL_SLAB / CARPET)の 16 色
	for _, c := range strings.Fields("white orange magenta light_blue yellow lime pink gray light_gray cyan purple blue brown green red black") {
		for _, suf := range []string{"_wool", "_wool_stairs", "_wool_slab", "_carpet"} {
			m["minecraft:"+c+suf] = true
		}
	}
	return m
}()

// canBurn は FireBlock.canBurn(getIgniteOdds > 0。waterlogged は 0)。
func canBurn(s uint16) bool {
	st := &blockstate.States[s]
	if st.Props["waterlogged"] == "true" {
		return false
	}
	return flammableBlocks[st.Block]
}
