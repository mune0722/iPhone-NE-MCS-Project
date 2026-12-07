package command

// /rotate(RotateCommand を javap で確認)。向きだけを変える(位置はそのまま)。
func init() {
	done := func(c *Ctx, e Entity) (int, error) {
		c.Src.SendSuccess(translate("commands.rotate.success", e.DisplayName()), true)
		return 1, nil
	}
	setRot := func(e Entity, yaw, pitch float32) {
		p := e.Pos()
		e.TeleportTo(p.X, p.Y, p.Z, yaw, pitch)
	}
	register("rotate <target> <rotation>", func(c *Ctx) (int, error) {
		e, err := c.Entity("target")
		if err != nil {
			return 0, err
		}
		rc := c.Coords("rotation")
		// getRotation はコマンド実行元の向きを基準にした値。相対なら Entity の向きとの差にして forceSetRotation に渡し、
		// (calculateAbsolute で)足し戻すので、結果は元の値(float の丸めを含む)になる。
		y, x := rc.Rotation(c.Src)
		ey, ex := e.Rot()
		dy, dx := y, x
		if rc.IsYRelative() {
			dy = y - ey
			y = ey + dy
		}
		if rc.IsXRelative() {
			dx = x - ex
			x = ex + dx
		}
		_, _ = dy, dx
		setRot(e, y, x)
		return done(c, e)
	})
	facing := func(c *Ctx, e Entity, to Vec3) (int, error) {
		from := e.Pos()
		if c.Src.Anchor == 1 {
			from.Y += e.EyeHeight()
		}
		yaw, pitch := lookAngles(from, to)
		setRot(e, yaw, pitch)
		return done(c, e)
	}
	register("rotate <target> facing <facingLocation>", func(c *Ctx) (int, error) {
		e, err := c.Entity("target")
		if err != nil {
			return 0, err
		}
		return facing(c, e, c.Vec3("facingLocation"))
	})
	facingEntity := func(c *Ctx, anchor int) (int, error) {
		e, err := c.Entity("target")
		if err != nil {
			return 0, err
		}
		f, err := c.Entity("facingEntity")
		if err != nil {
			return 0, err
		}
		to := f.Pos()
		if anchor == 1 {
			to.Y += f.EyeHeight()
		}
		return facing(c, e, to)
	}
	register("rotate <target> facing entity <facingEntity>", func(c *Ctx) (int, error) { return facingEntity(c, 0) })
	register("rotate <target> facing entity <facingEntity> <facingAnchor>", func(c *Ctx) (int, error) {
		return facingEntity(c, c.args["facingAnchor"].(int))
	})
}
