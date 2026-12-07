package structure

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

var _ = blockstate.ID

// Start は StructureStart(ジグソー構造物)。
type Start struct {
	Structure  string // "village_plains"
	ChunkX     int32
	ChunkZ     int32
	References int32
	Pieces     []*Piece
}

// BBox は全ピースを囲むボックス。
func (s *Start) BBox() BBox {
	b := s.Pieces[0].BB
	for _, p := range s.Pieces[1:] {
		b.Encapsulate(p.BB.MinX, p.BB.MinY, p.BB.MinZ)
		b.Encapsulate(p.BB.MaxX, p.BB.MaxY, p.BB.MaxZ)
	}
	return b
}

// NBT は StructureStart.createTag(チャンクの structures.starts に入る形)。
func (s *Start) NBT() map[string]any {
	ch := make([]any, len(s.Pieces))
	for i, p := range s.Pieces {
		ch[i] = p.NBT()
	}
	return map[string]any{
		"id":         "minecraft:" + s.Structure,
		"ChunkX":     s.ChunkX,
		"ChunkZ":     s.ChunkZ,
		"references": s.References,
		"Children":   ch,
	}
}

// NBT は PoolElementStructurePiece.addAdditionalSaveData + StructurePiece.createTag。
func (p *Piece) NBT() map[string]any {
	if p.Impl != nil {
		id, m := p.Impl.Tag()
		o := int32(-1)
		if p.Orient.Has {
			o = dataValue2D(p.Orient.Dir)
		}
		m["id"], m["BB"], m["O"], m["GD"] = id, p.BB.Ints(), o, p.GenDepth
		return m
	}
	j := make([]any, len(p.Junctions))
	for i, x := range p.Junctions {
		j[i] = map[string]any{
			"source_x": x.SourceX, "source_ground_y": x.SourceGroundY, "source_z": x.SourceZ,
			"delta_y": x.DeltaY, "dest_proj": x.DestProj,
		}
	}
	return map[string]any{
		"id": "minecraft:jigsaw", "GD": p.GenDepth, "O": int32(-1),
		"BB":   p.BB.Ints(),
		"PosX": p.X, "PosY": p.Y, "PosZ": p.Z,
		"ground_level_delta": p.GroundLevelDelta,
		"pool_element":       p.Element.Raw,
		"rotation":           p.Rot.String(),
		"junctions":          j,
	}
}
