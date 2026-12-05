// Package fluid は水と溶岩の流れ(バニラ 26.3 の FlowingFluid / WaterFluid / LavaFluid 相当)。
//
// 毎 tick の流れは「予約された液体ティック」を時刻順に処理して進める。ブロックを置き換えると、
// そのブロックと周りに液体ティックが予約される(バニラの onPlace / neighborChanged / updateShape と同じ順番)。
// ブロックの形・性質は internal/blockstate(バニラから取り出した表)を使い、Mojang のコードは含まない。
package fluid

import (
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// Kind は液体の種類。
type Kind uint8

const (
	None Kind = iota
	Water
	Lava
)

// FState はバニラの FluidState 相当(種類・量・水源か・落下中か)。
type FState struct {
	Kind    Kind
	Amount  int8 // 1..8(水源は 8)
	Source  bool
	Falling bool
}

// Empty は液体がないこと。
func (f FState) Empty() bool { return f.Kind == None }

// ftype は液体ティックの予約に使う種類(バニラは水源と流れを別の Fluid として扱う)。
type ftype uint8

func mkType(k Kind, source bool) ftype {
	t := ftype(k) << 1
	if source {
		t |= 1
	}
	return t
}

func (f FState) ftype() ftype { return mkType(f.Kind, f.Source) }

// height は液体の高さ(0..1)。真上に同じ液体があれば 1。
func (f FState) ownHeight() float32 { return float32(f.Amount) / 9 }

// 方向(バニラの Direction の順番: 下・上・北・南・西・東)
const (
	Down = iota
	Up
	North
	South
	West
	East
)

var off = [6][3]int{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}

func opposite(d int) int { return d ^ 1 }

// 水平方向を回す順番(バニラの Direction.Plane.HORIZONTAL: 北・東・南・西)
var horizontal = [4]int{North, East, South, West}

// ブロック状態ごとの前計算。
var (
	fluidOf     []FState // 状態番号 → 液体
	isLiquid    []bool   // 水・溶岩のブロック(LiquidBlock)
	isContainer []bool   // 液体を入れられるブロック(LiquidBlockContainer: 水張り可能なもの+昆布・海草)
	canHoldAny  []bool   // 液体に押し流される/入れるブロック(LiquidBlockContainer またはタグ)
	waterlogged []bool   // waterlogged=true の状態
	solidOf     []bool

	idAir, idVoidAir                        uint16
	idStone, idCobble, idObsidian, idBasalt uint16
	idSoulSoil, idBlueIce                   uint16
	idWater0, idLava0                       uint16
	legacyWater, legacyLava                 [16]uint16 // LiquidBlock の level 0..15
)

func mustID(name string, props map[string]string) uint16 {
	id, ok := blockstate.ID(name, props)
	if !ok {
		panic("ブロックが見つからない: " + name)
	}
	return uint16(id)
}

func init() {
	n := len(blockstate.States)
	fluidOf = make([]FState, n)
	isLiquid = make([]bool, n)
	isContainer = make([]bool, n)
	canHoldAny = make([]bool, n)
	waterlogged = make([]bool, n)
	solidOf = make([]bool, n)
	washed := map[string]bool{}
	for _, nm := range washedAwayNames {
		washed[nm] = true
	}
	for i := range blockstate.States {
		s := &blockstate.States[i]
		if f := s.Fluid; f != nil {
			k := Water
			if strings.HasSuffix(f.Type, "lava") {
				k = Lava
			}
			fluidOf[i] = FState{Kind: k, Amount: int8(f.Amount), Source: f.Source, Falling: f.Falling}
		}
		isLiquid[i] = s.Liquid
		_, hasWl := s.Props["waterlogged"]
		switch s.Block {
		case "minecraft:kelp", "minecraft:kelp_plant", "minecraft:seagrass", "minecraft:tall_seagrass":
			isContainer[i] = true
		}
		if hasWl {
			isContainer[i] = true
			waterlogged[i] = s.Props["waterlogged"] == "true"
		}
		canHoldAny[i] = isContainer[i] || washed[s.Block]
		solidOf[i] = s.Solid
	}
	idAir = mustID("minecraft:air", nil)
	idVoidAir = mustID("minecraft:void_air", nil)
	idStone = mustID("minecraft:stone", nil)
	idCobble = mustID("minecraft:cobblestone", nil)
	idObsidian = mustID("minecraft:obsidian", nil)
	idBasalt = mustID("minecraft:basalt", map[string]string{"axis": "y"})
	idSoulSoil = mustID("minecraft:soul_soil", nil)
	idBlueIce = mustID("minecraft:blue_ice", nil)
	for l := 0; l < 16; l++ {
		p := map[string]string{"level": itoa(l)}
		legacyWater[l] = mustID("minecraft:water", p)
		legacyLava[l] = mustID("minecraft:lava", p)
	}
	idWater0, idLava0 = legacyWater[0], legacyLava[0]
}

func itoa(v int) string {
	if v < 10 {
		return string(rune('0' + v))
	}
	return string(rune('0'+v/10)) + string(rune('0'+v%10))
}

// FluidOf はブロック状態の液体。
func FluidOf(id uint16) FState { return fluidOf[id] }

// legacyLevel は LiquidBlock の level(水源 0、流れ 8-量、落下中は +8)。
func legacyLevel(f FState) int {
	if f.Source {
		return 0
	}
	l := 8 - int(min(f.Amount, 8))
	if f.Falling {
		l += 8
	}
	return l
}

// LegacyBlock は液体を表すブロック状態(createLegacyBlock)。
func LegacyBlock(f FState) uint16 {
	switch f.Kind {
	case Water:
		return legacyWater[legacyLevel(f)]
	case Lava:
		return legacyLava[legacyLevel(f)]
	}
	return idAir
}

func flowing(k Kind, amount int, falling bool) FState {
	return FState{Kind: k, Amount: int8(amount), Falling: falling}
}

func sourceOf(k Kind) FState { return FState{Kind: k, Amount: 8, Source: true} }

var (
	isWaterloggable []bool
	waterloggedTo   []uint16 // waterlogged=false の状態 → true の状態
)

func init() {
	n := len(blockstate.States)
	isWaterloggable = make([]bool, n)
	waterloggedTo = make([]uint16, n)
	for i := range blockstate.States {
		s := &blockstate.States[i]
		if v, ok := s.Props["waterlogged"]; ok {
			isWaterloggable[i] = true
			if v == "false" {
				if id, ok := blockstate.With(int32(i), "waterlogged", "true"); ok {
					waterloggedTo[i] = uint16(id)
				}
			}
		}
	}
}

func waterloggedOf(id uint16) (uint16, bool) {
	if !isWaterloggable[id] || waterlogged[id] {
		return 0, false
	}
	return waterloggedTo[id], true
}
