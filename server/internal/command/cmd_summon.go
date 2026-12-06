package command

import "math"

// Summoner は実体を出せる世界(まだモブがないので実装されていない。入ったらここから出す)。
type Summoner interface {
	// Summon は実体を出す。出せなければ ok=false(commands.summon.failed)。
	Summon(id string, pos Vec3, nbt any) (e Entity, ok bool)
}

// /summon(SummonCommand を javap で確認)。
// 先にチェックするのは位置(isInSpawnableBounds)だけ。ピースフルでのモンスターの拒否(failed.peaceful)は実体の種類の情報がないので未対応。
func init() {
	summon := func(c *Ctx, pos Vec3, nbt any) (int, error) {
		w := c.Src.Env.World()
		if !w.InSpawnableBounds(int(math.Floor(pos.X)), int(math.Floor(pos.Y)), int(math.Floor(pos.Z))) {
			return 0, fail("commands.summon.invalidPosition")
		}
		id := ""
		if r, ok := c.Arg("entity").(*ResourceArg); ok {
			id = r.ID
		}
		s, ok := w.(Summoner)
		if !ok {
			return 0, fail("commands.summon.failed")
		}
		e, ok := s.Summon(id, pos, nbt)
		if !ok {
			return 0, fail("commands.summon.failed")
		}
		c.Src.SendSuccess(translate("commands.summon.success", e.DisplayName()), true)
		return 1, nil
	}
	register("summon <entity>", func(c *Ctx) (int, error) { return summon(c, c.Src.Pos, nil) })
	register("summon <entity> <pos>", func(c *Ctx) (int, error) { return summon(c, c.Vec3("pos"), nil) })
	register("summon <entity> <pos> <nbt>", func(c *Ctx) (int, error) { return summon(c, c.Vec3("pos"), c.Arg("nbt")) })
}
