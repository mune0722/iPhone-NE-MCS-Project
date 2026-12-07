package structure

import (
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
)

// ---- イグルー(IglooStructure / IglooPieces) ----

// イグルーのテンプレートごとの回転の軸(PIVOTS)とずれ(OFFSETS)。
var iglooPivots = map[string][3]int32{
	"igloo/top": {3, 5, 5}, "igloo/middle": {1, 3, 1}, "igloo/bottom": {3, 6, 7},
}
var iglooOffsets = map[string][3]int32{
	"igloo/top": {0, 0, 0}, "igloo/middle": {2, -3, 4}, "igloo/bottom": {0, -3, -2},
}

type iglooPiece struct {
	templatePiece
}

var (
	iglooOnce sync.Once
	iglooSnow uint16
)

func iglooStates() {
	iglooOnce.Do(func() {
		iglooSnow = mustID("snow_block")
	})
}

// newIglooPiece は IglooPiece のコンストラクタ(位置 = pos + OFFSETS[name] を yOffset だけ下げる)。
func newIglooPiece(name string, pos [3]int32, rot Rotation, yOffset int32) *Piece {
	off := iglooOffsets[name]
	ip := &iglooPiece{templatePiece{
		id: "minecraft:iglu", name: name, rot: rot, pivot: iglooPivots[name],
		processors: []processor{blockIgnore{[]string{"minecraft:structure_block"}}},
		data:       iglooData,
	}}
	p := newTemplatePiece(&ip.templatePiece, [3]int32{pos[0] + off[0], pos[1] + off[1] - yOffset, pos[2] + off[2]})
	p.Impl = ip
	return p
}

// iglooData は IglooPiece.handleDataMarker("chest": 目印を空気にし、その下のチェストに戦利品表を設定する)。
func iglooData(e *pieceEnv, meta string, pos [3]int32) {
	if meta != "chest" {
		return
	}
	e.reg.SetBlock(pos[0], pos[1], pos[2], mustID("air"))
	be := e.reg.BlockEntity(pos[0], pos[1]-1, pos[2])
	if be != nil {
		be["LootTable"] = "minecraft:chests/igloo_chest"
		be["LootTableSeed"] = e.rnd.NextLong()
		return
	}
	// ブロックエンティティが見つからない(チェストがない)ときは何もしない
}

// newIglooPieces は IglooStructure.generatePieces + IglooPieces.addPieces。
func newIglooPieces(_ *Structure, _ *GenContext, rnd feature.Random, x, z int32) []*Piece {
	pos := [3]int32{x, 90, z}
	rot := [4]Rotation{RotNone, RotCW90, RotCW180, RotCCW90}[rnd.NextIntN(4)]
	var out []*Piece
	if rnd.NextDouble() < 0.5 {
		n := rnd.NextIntN(8) + 4
		out = append(out, newIglooPiece("igloo/bottom", pos, rot, n*3))
		for i := int32(0); i < n-1; i++ {
			out = append(out, newIglooPiece("igloo/middle", pos, rot, i*3))
		}
	}
	out = append(out, newIglooPiece("igloo/top", pos, rot, 0))
	return out
}

// PostProcess は IglooPiece.postProcess(地表の高さに合わせて下げてから置く。上のピースは入口の下に雪ブロック)。
func (ip *iglooPiece) PostProcess(e *pieceEnv) {
	iglooStates()
	t := &ip.templatePiece
	off := iglooOffsets[t.name]
	pos := [3]int32{e.p.X, e.p.Y, e.p.Z}
	rel := t.relPos([3]int32{3 - off[0], 0, -off[2]})
	h := e.reg.Height(feature.WorldSurfaceWG, pos[0]+rel[0], pos[2]+rel[2])
	e.p.Y += h - 90 - 1
	t.place(e)
	if t.name == "igloo/top" {
		r := t.relPos([3]int32{3, 0, 5})
		q := [3]int32{e.p.X + r[0], e.p.Y + r[1], e.p.Z + r[2]}
		below := e.reg.State(q[0], q[1]-1, q[2])
		if !isAirState(below) && !blockstate_is(below, "minecraft:ladder") {
			e.reg.SetBlock(q[0], q[1], q[2], iglooSnow)
		}
	}
	e.p.Y = pos[1]
}
