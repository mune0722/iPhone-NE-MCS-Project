package command

import "math"

// /locate poi(LocateCommand.locatePoi を javap で確認: PoiManager.findClosestWithType(判定, 位置, 256, ANY))。
// POI 種類(point_of_interest_type)のタグは jar の data/minecraft/tags/point_of_interest_type から。

var poiTypes = []string{
	"minecraft:armorer", "minecraft:butcher", "minecraft:cartographer", "minecraft:cleric", "minecraft:farmer",
	"minecraft:fisherman", "minecraft:fletcher", "minecraft:leatherworker", "minecraft:librarian", "minecraft:mason",
	"minecraft:shepherd", "minecraft:toolsmith", "minecraft:weaponsmith", "minecraft:home", "minecraft:meeting",
	"minecraft:beehive", "minecraft:bee_nest", "minecraft:nether_portal", "minecraft:lodestone",
	"minecraft:lightning_rod", "minecraft:test_instance",
}

var poiTags = map[string][]string{
	"minecraft:acquirable_job_site": {"minecraft:armorer", "minecraft:butcher", "minecraft:cartographer", "minecraft:cleric",
		"minecraft:farmer", "minecraft:fisherman", "minecraft:fletcher", "minecraft:leatherworker", "minecraft:librarian",
		"minecraft:mason", "minecraft:shepherd", "minecraft:toolsmith", "minecraft:weaponsmith"},
	"minecraft:bee_home": {"minecraft:beehive", "minecraft:bee_nest"},
	"minecraft:village": {"minecraft:armorer", "minecraft:butcher", "minecraft:cartographer", "minecraft:cleric",
		"minecraft:farmer", "minecraft:fisherman", "minecraft:fletcher", "minecraft:leatherworker", "minecraft:librarian",
		"minecraft:mason", "minecraft:shepherd", "minecraft:toolsmith", "minecraft:weaponsmith",
		"minecraft:home", "minecraft:meeting"},
}

// PoiLocator は兵(POI)を探せる世界。match は POI の種類(minecraft:armorer など)の判定。
type PoiLocator interface {
	LocatePoi(match func(typ string) bool, px, py, pz, radius int) (x, y, z int, typ string, ok bool)
}

func init() {
	register("locate poi <poi>", func(c *Ctx) (int, error) {
		arg := c.Arg("poi").(*ResourceArg)
		printable := arg.ID
		match := func(t string) bool { return t == arg.ID }
		if arg.Tag {
			printable = "#" + arg.ID
			set := map[string]bool{}
			for _, t := range poiTags[arg.ID] {
				set[t] = true
			}
			match = func(t string) bool { return set[t] }
		}
		p := c.Src.Pos
		var x, y, z int
		var typ string
		found := false
		if loc, ok := c.Src.Env.World().(PoiLocator); ok {
			x, y, z, typ, found = loc.LocatePoi(match, int(math.Floor(p.X)), int(math.Floor(p.Y)), int(math.Floor(p.Z)), 256)
		}
		_ = y
		if !found {
			return 0, fail("commands.locate.poi.not_found", printable)
		}
		name := printable
		if arg.Tag {
			name = printable + " (" + typ + ")"
		}
		return showLocate(c, "commands.locate.poi.success", name, x, "~", z, false), nil
	})
}
