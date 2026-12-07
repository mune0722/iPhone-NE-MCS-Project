package structure

import (
	"fmt"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// ---- 海底遺跡(OceanRuinStructure / OceanRuinPieces) ----

// finalizer は StructureProcessor.finalizeProcessing を持つプロセッサー(元の並びと処理後の並びを両方見る)。
type finalizer interface {
	finalize(c *procCtx, origin [3]int32, origs []*TemplateBlock, infos []*BlockInfo) []*BlockInfo
}

// cappedAppendLoot は OceanRuinPieces.archyRuleProcessor
// (CappedProcessor(RuleProcessor(from -> to, AppendLoot(loot)), 5): from のうち最大 5 つを to にして戦利品表をつける)。
type cappedAppendLoot struct {
	from, to string
	loot     string
	limit    int
}

func (cappedAppendLoot) process(_ *procCtx, _ [3]int32, b *BlockInfo) *BlockInfo { return b }

func (p cappedAppendLoot) finalize(c *procCtx, _ [3]int32, origs []*TemplateBlock, infos []*BlockInfo) []*BlockInfo {
	if len(origs) != len(infos) {
		return infos
	}
	// 乱数は SingleThreadedRandomSource(レベルのシード).forkPositional().at(templatePosition)
	r := rng.NewLegacy(c.reg.Seed()).ForkPositional().At(c.pivot[0], c.pivot[1], c.pivot[2])
	n := min(p.limit, len(infos))
	if n < 1 {
		return infos
	}
	// Util.toShuffledList(IntStream.range(0, size), random): 後ろから交換する
	idx := make([]int, len(infos))
	for i := range idx {
		idx[i] = i
	}
	for i := len(idx); i > 1; i-- {
		j := int(r.NextIntN(int32(i)))
		idx[i-1], idx[j] = idx[j], idx[i-1]
	}
	from := blockstate.States[mustIDFull(p.from)].Block
	to := int32(mustIDFull(p.to))
	changed := 0
	for _, i := range idx {
		if changed >= n {
			break
		}
		in := infos[i]
		if blockstate.States[in.State].Block != from || in.State == to {
			continue
		}
		nbt := map[string]any{"LootTable": p.loot}
		for k, v := range in.NBT {
			nbt[k] = v
		}
		nbt["LootTable"] = p.loot
		infos[i] = &BlockInfo{X: in.X, Y: in.Y, Z: in.Z, State: to, NBT: nbt}
		changed++
	}
	return infos
}

func mustIDFull(block string) uint16 { return mustID(block[len("minecraft:"):]) }

var oceanRuinNames = struct{ warm, bigWarm, brick, cracked, mossy, bigBrick, bigCracked, bigMossy []string }{
	warm:       seq("warm_", 1, 8),
	bigWarm:    seq("big_warm_", 4, 7),
	brick:      seq("brick_", 1, 8),
	cracked:    seq("cracked_", 1, 8),
	mossy:      seq("mossy_", 1, 8),
	bigBrick:   []string{"big_brick_1", "big_brick_2", "big_brick_3", "big_brick_8"},
	bigCracked: []string{"big_cracked_1", "big_cracked_2", "big_cracked_3", "big_cracked_8"},
	bigMossy:   []string{"big_mossy_1", "big_mossy_2", "big_mossy_3", "big_mossy_8"},
}

func seq(prefix string, a, b int) []string {
	var out []string
	for i := a; i <= b; i++ {
		out = append(out, fmt.Sprintf("%s%d", prefix, i))
	}
	return out
}

type oceanRuin struct {
	templatePiece
	integrity float32
	cold      bool
	large     bool
}

func (o *oceanRuin) Tag() (string, map[string]any) {
	biome := "warm"
	if o.cold {
		biome = "cold"
	}
	return "minecraft:orp", map[string]any{
		"Template": o.templatePiece.name, "Rot": o.rot.String(),
		"Integrity": o.integrity, "BiomeType": biome, "IsLarge": b8(o.large),
	}
}

// newOceanRuinPiece は OceanRuinPiece のコンストラクタ(位置は pos そのまま、回転の軸なし)。
func newOceanRuinPiece(name string, pos [3]int32, rot Rotation, integrity float32, cold, large bool) *Piece {
	var proc processor
	if cold {
		proc = cappedAppendLoot{"minecraft:gravel", "minecraft:suspicious_gravel", "minecraft:archaeology/ocean_ruin_cold", 5}
	} else {
		proc = cappedAppendLoot{"minecraft:sand", "minecraft:suspicious_sand", "minecraft:archaeology/ocean_ruin_warm", 5}
	}
	o := &oceanRuin{integrity: integrity, cold: cold, large: large}
	o.templatePiece = templatePiece{
		name: "underwater_ruin/" + name, rot: rot, waterlog: true,
		processors: []processor{blockRot{integrity: integrity}, blockIgnore{[]string{"minecraft:air", "minecraft:structure_block"}}, proc},
		data:       o.dataMarker,
	}
	p := newTemplatePiece(&o.templatePiece, pos)
	p.Impl = o
	return p
}

// dataMarker は OceanRuinPiece.handleDataMarker。
func (o *oceanRuin) dataMarker(e *pieceEnv, meta string, pos [3]int32) {
	switch meta {
	case "chest":
		water := false
		if f := blockstate.States[e.reg.State(pos[0], pos[1], pos[2])].Fluid; f != nil && f.Type == "minecraft:water" {
			water = true
		}
		wl := "false"
		if water {
			wl = "true"
		}
		e.reg.SetBlock(pos[0], pos[1], pos[2], mustID("chest", "facing", "north", "type", "single", "waterlogged", wl))
		loot := "minecraft:chests/underwater_ruin_small"
		if o.large {
			loot = "minecraft:chests/underwater_ruin_big"
		}
		e.reg.SetBlockEntity(pos[0], pos[1], pos[2], map[string]any{
			"id": "minecraft:chest", "LootTable": loot, "LootTableSeed": e.rnd.NextLong(),
		})
	case "drowned":
		// ドラウンドは置かない(エンティティは未対応)。目印は海面より上なら空気、そうでなければ水
		if pos[1] > 63 {
			e.reg.SetBlock(pos[0], pos[1], pos[2], mustID("air"))
		} else {
			e.reg.SetBlock(pos[0], pos[1], pos[2], mustID("water", "level", "0"))
		}
	}
}

var oceanIceTag []bool
var oceanIceOnce sync.Once

// PostProcess は OceanRuinPiece.postProcess(海底の高さに合わせてから置く)。templatePosition は戻さない。
func (o *oceanRuin) PostProcess(e *pieceEnv) {
	oceanIceOnce.Do(func() { oceanIceTag = feature.BlockTag("ice") })
	tpl, err := LoadTemplate(o.templatePiece.name)
	if err != nil || tpl == nil {
		return
	}
	x, z := e.p.X, e.p.Z
	y := e.reg.Height(feature.OceanFloorWG, x, z)
	// corner = transform((sx-1, 0, sz-1)) + templatePosition(y は今の高さ)
	cx, _, cz := o.rot.Transform(tpl.Size[0]-1, 0, tpl.Size[2]-1)
	cx, cz = cx+x, cz+z
	e.p.Y = o.floorHeight(e, x, y, z, cx, cz)
	o.templatePiece.place(e)
}

// floorHeight は OceanRuinPiece.getHeight(pos, level, corner)。
func (o *oceanRuin) floorHeight(e *pieceEnv, px, py, pz, cx, cz int32) int32 {
	y := py
	minY := int32(512)
	top := py - 1
	count := int32(0)
	for xx := min(px, cx); xx <= max(px, cx); xx++ {
		for zz := min(pz, cz); zz <= max(pz, cz); zz++ {
			yy := py - 1
			for yy > feature.MinY+1 {
				s := e.reg.State(xx, yy, zz)
				st := &blockstate.States[s]
				isWater := st.Fluid != nil && st.Fluid.Type == "minecraft:water"
				if !(st.Air || isWater || oceanIceTag[s]) {
					break
				}
				yy--
			}
			minY = min(minY, yy)
			if yy < top-2 {
				count++
			}
		}
	}
	d := px - cx
	if d < 0 {
		d = -d
	}
	if top-minY > 2 && count > d-2 {
		y = minY + 1
	}
	return y
}

// newOceanRuinPieces は OceanRuinStructure.generatePieces + OceanRuinPieces.addPieces。
func newOceanRuinPieces(s *Structure, _ *GenContext, rnd feature.Random, x, z int32) []*Piece {
	pos := [3]int32{x, 90, z}
	rot := [4]Rotation{RotNone, RotCW90, RotCW180, RotCCW90}[rnd.NextIntN(4)]
	cold := s.Raw["biome_temp"] == "cold"
	large, _ := s.Raw["large_probability"].(float64)
	cluster, _ := s.Raw["cluster_probability"].(float64)
	var out []*Piece
	isLarge := rnd.NextFloat() <= float32(large)
	integrity := float32(0.8)
	if isLarge {
		integrity = 0.9
	}
	out = addOceanRuin(out, pos, rot, rnd, cold, isLarge, integrity)
	if isLarge && rnd.NextFloat() <= float32(cluster) {
		out = addOceanCluster(out, rnd, rot, pos, cold)
	}
	return out
}

func addOceanRuin(out []*Piece, pos [3]int32, rot Rotation, rnd feature.Random, cold, large bool, integrity float32) []*Piece {
	n := &oceanRuinNames
	if !cold {
		list := n.warm
		if large {
			list = n.bigWarm
		}
		return append(out, newOceanRuinPiece(list[rnd.NextIntN(int32(len(list)))], pos, rot, integrity, false, large))
	}
	brick, cracked, mossy := n.brick, n.cracked, n.mossy
	if large {
		brick, cracked, mossy = n.bigBrick, n.bigCracked, n.bigMossy
	}
	i := rnd.NextIntN(int32(len(brick)))
	out = append(out, newOceanRuinPiece(brick[i], pos, rot, integrity, true, large))
	out = append(out, newOceanRuinPiece(cracked[i], pos, rot, 0.7, true, large))
	out = append(out, newOceanRuinPiece(mossy[i], pos, rot, 0.5, true, large))
	return out
}

// mthNextInt は Mth.nextInt(random, min, max)。
func mthNextInt(rnd feature.Random, lo, hi int32) int32 {
	if lo >= hi {
		return lo
	}
	return rnd.NextIntN(hi-lo+1) + lo
}

func cornerBox(a [3]int32, rot Rotation, sx, sz int32) BBox {
	rx, _, rz := rot.Transform(sx, 0, sz)
	b := [3]int32{a[0] + rx, a[1], a[2] + rz}
	return BBox{min(a[0], b[0]), a[1], min(a[2], b[2]), max(a[0], b[0]), a[1], max(a[2], b[2])}
}

// addOceanCluster は OceanRuinPieces.addClusterRuins。
func addOceanCluster(out []*Piece, rnd feature.Random, rot Rotation, pos [3]int32, cold bool) []*Piece {
	base := [3]int32{pos[0], 90, pos[2]}
	box := cornerBox(base, rot, 15, 15)
	origin := [3]int32{box.MinX, base[1], box.MinZ}
	// allPositions(random, origin)
	off := func(dx, dz int32) [3]int32 { return [3]int32{origin[0] + dx, 0, origin[2] + dz} }
	var cand [][3]int32
	add := func(dx, dz int32) { cand = append(cand, off(dx, dz)) }
	add(-16+mthNextInt(rnd, 1, 8), 16+mthNextInt(rnd, 1, 7))
	add(-16+mthNextInt(rnd, 1, 8), mthNextInt(rnd, 1, 7))
	add(-16+mthNextInt(rnd, 1, 8), -16+mthNextInt(rnd, 4, 8))
	add(mthNextInt(rnd, 1, 7), 16+mthNextInt(rnd, 1, 7))
	add(mthNextInt(rnd, 1, 7), -16+mthNextInt(rnd, 4, 6))
	add(16+mthNextInt(rnd, 1, 7), 16+mthNextInt(rnd, 3, 8))
	add(16+mthNextInt(rnd, 1, 7), mthNextInt(rnd, 1, 7))
	add(16+mthNextInt(rnd, 1, 7), -16+mthNextInt(rnd, 4, 8))
	for i := mthNextInt(rnd, 4, 8); i > 0; i-- {
		if len(cand) == 0 {
			continue
		}
		k := int(rnd.NextIntN(int32(len(cand))))
		p := cand[k]
		cand = append(cand[:k], cand[k+1:]...)
		p[1] = origin[1]
		r := [4]Rotation{RotNone, RotCW90, RotCW180, RotCCW90}[rnd.NextIntN(4)]
		if cornerBox(p, r, 5, 6).Intersects(box) {
			continue
		}
		out = addOceanRuin(out, p, r, rnd, cold, false, 0.8)
	}
	return out
}
