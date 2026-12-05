package world

import (
	"fmt"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

func st(block string, props map[string]string) int32 {
	id, ok := blockstate.ID("minecraft:"+block, props)
	if !ok {
		panic(fmt.Sprintf("ブロック状態が見つからない: %s %v", block, props))
	}
	return id
}

func item(name string) int32 {
	id, ok := vanilla.Registries["minecraft:item"]["minecraft:"+name]
	if !ok {
		panic("アイテムが見つからない: " + name)
	}
	return id
}

// 26.3 のブロック状態番号(公式データから引く)。
var (
	StAir         = st("air", nil)
	StStone       = st("stone", nil)
	StGrass       = st("grass_block", map[string]string{"snowy": "false"})
	StDirt        = st("dirt", nil)
	StBedrock     = st("bedrock", nil)
	StLeaves      = st("oak_leaves", map[string]string{"distance": "1", "persistent": "true", "waterlogged": "false"})
	StGlass       = st("glass", nil)
	StTorch       = st("torch", nil)
	StFarmland7   = st("farmland", map[string]string{"moisture": "7"})
	StGlowstone   = st("glowstone", nil)
	StLampLit     = st("redstone_lamp", map[string]string{"lit": "true"})
	StLampUnlit   = st("redstone_lamp", map[string]string{"lit": "false"})
	StRedstoneBlk = st("redstone_block", nil)
	stWater       [16]int32
	stWheat       [8]int32
)

func init() {
	for i := range stWater {
		stWater[i] = st("water", map[string]string{"level": fmt.Sprint(i)})
	}
	for i := range stWheat {
		stWheat[i] = st("wheat", map[string]string{"age": fmt.Sprint(i)})
	}
}

func WaterState(level int) int32 { return stWater[level] }
func WheatState(age int) int32   { return stWheat[age] }

var wireSides = [3]string{"up", "side", "none"}

var wireTable [3][3][16][3][3]int32

func init() {
	for e := 0; e < 3; e++ {
		for n := 0; n < 3; n++ {
			for p := 0; p < 16; p++ {
				for s := 0; s < 3; s++ {
					for w := 0; w < 3; w++ {
						wireTable[e][n][p][s][w] = st("redstone_wire", map[string]string{
							"east": wireSides[e], "north": wireSides[n], "south": wireSides[s], "west": wireSides[w],
							"power": fmt.Sprint(p),
						})
					}
				}
			}
		}
	}
}

// WireState は redstone_wire の状態番号。向きは 0=up 1=side 2=none。
func WireState(east, north, power, south, west int) int32 {
	return wireTable[east][north][power][south][west]
}

// 26.3 のアイテム番号。
var (
	ItemStone       = item("stone")
	ItemGrass       = item("grass_block")
	ItemDirt        = item("dirt")
	ItemLeaves      = item("oak_leaves")
	ItemGlass       = item("glass")
	ItemTorch       = item("torch")
	ItemGlowstone   = item("glowstone")
	ItemRedstone    = item("redstone")
	ItemRedstoneBlk = item("redstone_block")
	ItemLamp        = item("redstone_lamp")
	ItemDiamondHoe  = item("diamond_hoe")
	ItemSeeds       = item("wheat_seeds")
	ItemBucket      = item("bucket")
	ItemWaterBucket = item("water_bucket")
)
