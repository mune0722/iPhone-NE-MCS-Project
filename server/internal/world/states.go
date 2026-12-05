package world

// 1.21.4 のブロック状態IDとアイテムID(minecraft-data の blocks.json / items.json から)。
const (
	StAir         = 0
	StStone       = 1
	StGrass       = 9 // snowy=false
	StDirt        = 10
	StBedrock     = 85
	StWater0      = 86  // + level(0〜15)
	StLeaves      = 253 // oak_leaves distance=1 persistent=true waterlogged=false
	StGlass       = 562
	StTorch       = 2398
	StWire0       = 3033 // redstone_wire の先頭
	StWheat0      = 4333 // + age
	StFarmland7   = 4348 // moisture=7
	StGlowstone   = 6032
	StLampLit     = 8191
	StLampUnlit   = 8192
	StRedstoneBlk = 10022
)

// WireState は redstone_wire の状態ID。向きは 0=up 1=side 2=none。
func WireState(east, north, power, south, west int) int32 {
	return int32(StWire0 + east*432 + north*144 + power*9 + south*3 + west)
}

const (
	ItemStone       = 1
	ItemGrass       = 27
	ItemDirt        = 28
	ItemLeaves      = 182
	ItemGlass       = 195
	ItemTorch       = 304
	ItemGlowstone   = 347
	ItemRedstone    = 680
	ItemRedstoneBlk = 682
	ItemLamp        = 703
	ItemDiamondHoe  = 873
	ItemSeeds       = 884
	ItemBucket      = 941
	ItemWaterBucket = 942
)
