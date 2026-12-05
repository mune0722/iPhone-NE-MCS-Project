// Package palette は検証用のブロックパレット(npumc/blocks.py と同じ内容)。
package palette

const (
	Air = iota
	Stone
	Dirt
	Grass
	Glass
	Leaves
	Torch
	Glowstone
	RedstoneBlock
	RedstoneDust
	RedstoneLamp
	Wheat
	Farmland
	WaterSource
	NumBlocks
)

// Props はブロックの性質。
type Props struct {
	Opacity  int
	Emission int
	Solid    bool
	Flowable bool // 水が流れ込める(空気だけ)
}

var Table = [NumBlocks]Props{
	Air:           {0, 0, false, true},
	Stone:         {15, 0, true, false},
	Dirt:          {15, 0, true, false},
	Grass:         {15, 0, true, false},
	Glass:         {0, 0, true, false},
	Leaves:        {1, 0, true, false},
	Torch:         {0, 14, false, false},
	Glowstone:     {15, 15, true, false},
	RedstoneBlock: {15, 0, true, false},
	RedstoneDust:  {0, 0, false, false},
	RedstoneLamp:  {15, 0, true, false},
	Wheat:         {0, 0, false, false},
	Farmland:      {15, 0, true, false},
	WaterSource:   {1, 0, false, false},
}

var Names = [NumBlocks]string{
	"air", "stone", "dirt", "grass", "glass", "leaves", "torch", "glowstone",
	"redstone_block", "redstone_dust", "redstone_lamp", "wheat", "farmland", "water_source",
}
