package command

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"io"
	"math"
	"strconv"
	"sync"
)

//go:embed biome_tags.json.gz
var biomeTagsGz []byte

var (
	biomeTagsOnce sync.Once
	biomeTags     map[string][]string
)

// biomeTagMembers はバイオームタグ(入れ子は展開済み)の中身。tools/gen_command_biome_tags.py で作る。
func biomeTagMembers(tag string) []string {
	biomeTagsOnce.Do(func() {
		r, err := gzip.NewReader(bytes.NewReader(biomeTagsGz))
		if err != nil {
			return
		}
		b, _ := io.ReadAll(r)
		json.Unmarshal(b, &biomeTags)
	})
	return biomeTags[tag]
}

// BiomeLocator はバイオームを探せる世界(findClosestBiome3d)。
type BiomeLocator interface {
	// LocateBiome は origin から radius ブロック以内で match に合うバイオームの最も近い場所を返す。
	LocateBiome(match func(biome string) bool, ox, oy, oz, radius, hStep, vStep int) (x, y, z int, biome string, ok bool)
}

// /locate biome(LocateCommand.locateBiome・showLocateResult を javap で確認)。
// 探す範囲は半径 6400・水平 32・垂直 64 刻み。poi は未対応。
func init() {
	register("locate biome <biome>", func(c *Ctx) (int, error) {
		arg := c.Arg("biome").(*ResourceArg)
		printable := arg.ID
		match := func(b string) bool { return b == arg.ID }
		if arg.Tag {
			printable = "#" + arg.ID
			set := map[string]bool{}
			for _, b := range biomeTagMembers(arg.ID) {
				set[b] = true
			}
			match = func(b string) bool { return set[b] }
		}
		loc, ok := c.Src.Env.World().(BiomeLocator)
		var x, y, z int
		var biome string
		found := false
		if ok {
			p := c.Src.Pos
			x, y, z, biome, found = loc.LocateBiome(match, int(math.Floor(p.X)), int(math.Floor(p.Y)), int(math.Floor(p.Z)), 6400, 32, 64)
		}
		if !found {
			return 0, fail("commands.locate.biome.not_found", printable)
		}
		name := printable
		if arg.Tag {
			name = printable + " (" + biome + ")"
		}
		return showLocate(c, "commands.locate.biome.success", name, x, strconv.Itoa(y), z, true), nil
	})
}

// showLocate は LocateCommand.showLocateResult(座標の部品と距離。absoluteY なら高さも含めた距離、そうでなければ水平の距離で高さは ~)。
func showLocate(c *Ctx, key, name string, x int, ys string, z int, absoluteY bool) int {
	p := c.Src.Pos
	ox, oy, oz := int(math.Floor(p.X)), int(math.Floor(p.Y)), int(math.Floor(p.Z))
	var dist int
	if absoluteY {
		dx, dy, dz := float64(x-ox), float64(atoiY(ys)-oy), float64(z-oz)
		dist = int(math.Floor(float64(float32(math.Sqrt(float64(float32(dx*dx + dy*dy + dz*dz)))))))
	} else {
		dx, dz := int32(x-ox), int32(z-oz)
		dist = int(math.Floor(float64(float32(math.Sqrt(float64(float32(dx*dx + dz*dz)))))))
	}
	coords := Msg{"translate": "chat.square_brackets", "color": "green",
		"with":        []any{Msg{"translate": "chat.coordinates", "with": []any{int32(x), ys, int32(z)}}},
		"click_event": Msg{"action": "suggest_command", "command": "/tp @s " + strconv.Itoa(x) + " " + ys + " " + strconv.Itoa(z)},
		"hover_event": Msg{"action": "show_text", "value": Msg{"translate": "chat.coordinates.tooltip"}}}
	c.Src.SendSuccess(translate(key, name, coords, int32(dist)), false)
	return dist
}

func atoiY(ys string) int {
	v, _ := strconv.Atoi(ys)
	return v
}

//go:embed structure_tags.json.gz
var structureTagsGz []byte

var (
	structureTagsOnce sync.Once
	structureTags     map[string][]string
	structureIDs      map[string]bool
)

// structureTagMembers は構造物タグの中身(バニラの並び)。tools/gen_structure_tags.py で作る。ok=false ならタグがない。
func structureTagMembers(tag string) ([]string, bool) {
	structureTagsOnce.Do(func() {
		r, err := gzip.NewReader(bytes.NewReader(structureTagsGz))
		if err != nil {
			return
		}
		b, _ := io.ReadAll(r)
		var j struct {
			Tags       map[string][]string `json:"tags"`
			Structures []string            `json:"structures"`
		}
		json.Unmarshal(b, &j)
		structureTags = j.Tags
		structureIDs = map[string]bool{}
		for _, id := range j.Structures {
			structureIDs[id] = true
		}
	})
	m, ok := structureTags[tag]
	return m, ok
}

// structureExists は構造物のレジストリにその id があるか。
func structureExists(id string) bool {
	structureTagMembers("")
	return structureIDs[id]
}

// StructureLocator は構造物を探せる世界(ChunkGenerator.findNearestMapStructure)。
type StructureLocator interface {
	// LocateStructure は holders(構造物の id、HolderSet の並び)のうち pos から最も近い開始の位置(getLocatePos)と id を返す。
	LocateStructure(holders []string, px, py, pz int) (x, z int, id string, ok bool)
}

// /locate structure(LocateCommand.locateStructure・getHolders を javap で確認)。
func init() {
	register("locate structure <structure>", func(c *Ctx) (int, error) {
		arg := c.Arg("structure").(*ResourceArg)
		printable := arg.ID
		var holders []string
		if arg.Tag {
			printable = "#" + arg.ID
			m, ok := structureTagMembers(arg.ID)
			if !ok {
				return 0, fail("commands.locate.structure.invalid", printable)
			}
			holders = m
		} else {
			if !structureExists(arg.ID) {
				return 0, fail("commands.locate.structure.invalid", printable)
			}
			holders = []string{arg.ID}
		}
		p := c.Src.Pos
		var x, z int
		var id string
		found := false
		if loc, ok := c.Src.Env.World().(StructureLocator); ok {
			x, z, id, found = loc.LocateStructure(holders, int(math.Floor(p.X)), int(math.Floor(p.Y)), int(math.Floor(p.Z)))
		}
		if !found {
			return 0, fail("commands.locate.structure.not_found", printable)
		}
		name := printable
		if arg.Tag {
			name = printable + " (" + id + ")"
		}
		return showLocate(c, "commands.locate.structure.success", name, x, "~", z, false), nil
	})
}
