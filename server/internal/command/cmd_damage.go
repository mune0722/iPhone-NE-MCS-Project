package command

// /damage(DamageCommand を javap で確認)。
// 攻撃者(by / from)や位置(at)は Hurt に渡す先がないので無視する(死亡メッセージの「〜に殺された」などは出ない。未対応)。
func init() {
	damage := func(c *Ctx, dt string) (int, error) {
		e, err := c.Entity("target")
		if err != nil {
			return 0, err
		}
		amount := c.Float("amount")
		if l, ok := e.(Living); ok && l.Hurt(dt, amount) {
			c.Src.SendSuccess(translate("commands.damage.success", amount, e.DisplayName()), true)
			return 1, nil
		}
		return 0, fail("commands.damage.invulnerable")
	}
	typ := func(c *Ctx) string { return c.Arg("damageType").(*ResourceArg).ID }
	register("damage <target> <amount>", func(c *Ctx) (int, error) { return damage(c, "minecraft:generic") })
	register("damage <target> <amount> <damageType>", func(c *Ctx) (int, error) { return damage(c, typ(c)) })
	register("damage <target> <amount> <damageType> at <location>", func(c *Ctx) (int, error) { return damage(c, typ(c)) })
	register("damage <target> <amount> <damageType> by <entity>", func(c *Ctx) (int, error) { return damage(c, typ(c)) })
	register("damage <target> <amount> <damageType> by <entity> from <cause>", func(c *Ctx) (int, error) { return damage(c, typ(c)) })
}
