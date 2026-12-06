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
// 探す範囲は半径 6400・水平 32・垂直 64 刻み。structure と poi は未対応。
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
		p := c.Src.Pos
		ox, oy, oz := int(math.Floor(p.X)), int(math.Floor(p.Y)), int(math.Floor(p.Z))
		dx, dy, dz := float64(x-ox), float64(y-oy), float64(z-oz)
		dist := int(math.Floor(float64(float32(math.Sqrt(float64(float32(dx*dx + dy*dy + dz*dz)))))))
		ys := strconv.Itoa(y)
		coords := Msg{"translate": "chat.square_brackets", "color": "green",
			"with":        []any{Msg{"translate": "chat.coordinates", "with": []any{int32(x), ys, int32(z)}}},
			"click_event": Msg{"action": "suggest_command", "command": "/tp @s " + strconv.Itoa(x) + " " + ys + " " + strconv.Itoa(z)},
			"hover_event": Msg{"action": "show_text", "value": Msg{"translate": "chat.coordinates.tooltip"}}}
		c.Src.SendSuccess(translate("commands.locate.biome.success", name, coords, int32(dist)), false)
		return dist, nil
	})
}
