package structure

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// templatePiece は TemplateStructurePiece(テンプレートを 1 つ置くジグソーでないピース)。
// 位置は Piece.X/Y/Z(templatePosition)、回転は rot、回転の軸は pivot(StructurePlaceSettings.rotationPivot)。
type templatePiece struct {
	id         string // createTag の id(例 minecraft:iglu)
	name       string // テンプレート名(例 igloo/top)
	rot        Rotation
	pivot      [3]int32
	processors []processor
	waterlog   bool
	// data は handleDataMarker(メタデータ名・ワールド座標)。nil なら何もしない。
	data func(e *pieceEnv, meta string, pos [3]int32)
	// extra は createTag の追加分
	extra map[string]any
}

func (t *templatePiece) Tag() (string, map[string]any) {
	m := map[string]any{"Template": "minecraft:" + t.name, "Rot": t.rot.String()}
	for k, v := range t.extra {
		m[k] = v
	}
	return t.id, m
}

func (t *templatePiece) MoveExtra(dx, dy, dz int32) {}

// newTemplatePiece は pos にテンプレートを置くピースと、その BB(StructureTemplate.getBoundingBox)を作る。
func newTemplatePiece(t *templatePiece, pos [3]int32) *Piece {
	tpl, err := LoadTemplate(t.name)
	if err != nil || tpl == nil {
		panic("structure: テンプレートが読めない " + t.name)
	}
	x0, z0 := t.relXZ(0, 0)
	x1, z1 := t.relXZ(tpl.Size[0]-1, tpl.Size[2]-1)
	bb := BBox{
		min(x0, x1) + pos[0], pos[1], min(z0, z1) + pos[2],
		max(x0, x1) + pos[0], pos[1] + tpl.Size[1] - 1, max(z0, z1) + pos[2],
	}
	return &Piece{X: pos[0], Y: pos[1], Z: pos[2], Rot: t.rot, BB: bb, Impl: t}
}

// relXZ は StructureTemplate.calculateRelativePosition の XZ(軸 pivot の回転)。
func (t *templatePiece) relXZ(x, z int32) (int32, int32) {
	rx, _, rz := t.rot.Transform(x-t.pivot[0], 0, z-t.pivot[2])
	return rx + t.pivot[0], rz + t.pivot[2]
}

// relPos は calculateRelativePosition(settings, pos)。
func (t *templatePiece) relPos(p [3]int32) [3]int32 {
	x, z := t.relXZ(p[0], p[2])
	return [3]int32{x, p[1], z}
}

// place は TemplateStructurePiece.postProcess の本体(テンプレートを置き、データマーカーを処理する)。
func (t *templatePiece) place(e *pieceEnv) {
	tpl, err := LoadTemplate(t.name)
	if err != nil || tpl == nil {
		return
	}
	pos := [3]int32{e.p.X, e.p.Y, e.p.Z}
	// 軸 pivot の回転は「原点まわりの回転 + ずれ」と同じ
	rpx, _, rpz := t.rot.Transform(t.pivot[0], 0, t.pivot[2])
	origin := [3]int32{pos[0] + t.pivot[0] - rpx, pos[1], pos[2] + t.pivot[2] - rpz}
	clip := e.clip
	set := &placeSettings{bb: &clip, rot: t.rot, waterlog: t.waterlog, processors: t.processors, updateShapes: true}
	if !placeTemplate(e.reg, tpl, origin, pos, set, e.rnd) {
		return
	}
	if t.data == nil || len(tpl.Palettes) == 0 {
		return
	}
	pal := tpl.Palettes[0]
	if len(tpl.Palettes) > 1 {
		pal = tpl.Palettes[paletteIndex(len(tpl.Palettes), pos)]
	}
	for i := range pal {
		b := &pal[i]
		if blockstate.States[b.State].Block != "minecraft:structure_block" || b.NBT == nil {
			continue
		}
		if mode, _ := b.NBT["mode"].(string); mode != "DATA" {
			continue
		}
		rx, ry, rz := t.rot.Transform(b.Pos[0], b.Pos[1], b.Pos[2])
		wp := [3]int32{rx + origin[0], ry + origin[1], rz + origin[2]}
		if !clip.inside(wp) {
			continue
		}
		meta, _ := b.NBT["metadata"].(string)
		t.data(e, meta, wp)
	}
}

// paletteIndex は StructurePlaceSettings.getRandomPalette(palettes, pos) の選び方。
func paletteIndex(n int, pos [3]int32) int {
	return int(rng.NewLegacy(mthGetSeed(pos[0], pos[1], pos[2])).NextIntN(int32(n)))
}

// PostProcess は TemplateStructurePiece.postProcess(既定: そのまま置く)。
func (t *templatePiece) PostProcess(e *pieceEnv) { t.place(e) }
