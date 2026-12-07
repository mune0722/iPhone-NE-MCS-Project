package command

// /spectate(SpectateCommand.spectate を javap で確認)。
// 対象が自分自身 → self、実行者(観戦する側)がスペクテイターでない → not_spectator、
// 対象の型の clientTrackingRange が 0 → cannot_spectate。その後 ServerPlayer.setCamera。

// CameraSetter はカメラを他のエンティティに移せるプレイヤー(ServerPlayer.setCamera。target が nil なら自分に戻す)。
type CameraSetter interface {
	SetCamera(target Entity)
}

func init() {
	run := func(c *Ctx) (int, error) {
		var target Entity
		if c.Has("target") {
			t, err := c.Entity("target")
			if err != nil {
				return 0, err
			}
			target = t
		}
		var spec Player
		if c.Has("player") {
			p, err := c.Player("player")
			if err != nil {
				return 0, err
			}
			spec = p
		} else {
			p, err := c.SelfPlayer()
			if err != nil {
				return 0, err
			}
			spec = p
		}
		if target != nil && target.ID() == spec.ID() {
			return 0, fail("commands.spectate.self")
		}
		if spec.GameMode() != 3 {
			return 0, fail("commands.spectate.not_spectator", spec.DisplayName())
		}
		if target != nil && target.Type() == "minecraft:marker" { // clientTrackingRange が 0 の型
			return 0, fail("commands.spectate.cannot_spectate", target.DisplayName())
		}
		if cs, ok := spec.(CameraSetter); ok {
			cs.SetCamera(target)
		}
		if target != nil {
			c.Src.SendSuccess(translate("commands.spectate.success.started", target.DisplayName()), false)
		} else {
			c.Src.SendSuccess(translate("commands.spectate.success.stopped"), false)
		}
		return 1, nil
	}
	register("spectate", run)
	register("spectate <target>", run)
	register("spectate <target> <player>", run)
}
