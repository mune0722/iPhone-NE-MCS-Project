package command

import "strings"

// Summoner は /summon を実行できる環境(エンティティを持つサーバー)。
type Summoner interface {
	// Summon は種類(minecraft: 付きの名前)を座標に出す。種類がなければ false。
	Summon(kind string, x, y, z float64) bool
}

func summonAt(c *Ctx, pos Vec3) (int, error) {
	kind := c.args["entity"].(*ResourceArg).ID
	if !strings.Contains(kind, ":") {
		kind = "minecraft:" + kind
	}
	sm, ok := c.Src.Env.(Summoner)
	if !ok || !sm.Summon(kind, pos.X, pos.Y, pos.Z) {
		return 0, fail("commands.summon.failed")
	}
	c.Src.SendSuccess(translate("commands.summon.success", translate("entity."+strings.Replace(strings.TrimPrefix(kind, "minecraft:"), ":", ".", 1))), true)
	return 1, nil
}

func init() {
	register("summon <entity>", func(c *Ctx) (int, error) { return summonAt(c, c.Src.Pos) })
	register("summon <entity> <pos>", func(c *Ctx) (int, error) { return summonAt(c, c.Vec3("pos")) })
}
