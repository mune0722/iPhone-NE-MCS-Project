package command

// /ride(RideCommand を javap で確認)。
// mount: 既に乗っている → already_riding、乗られる側がプレイヤー → cant_ride_players、
// 乗る側の一族に乗られる側がいる(自分自身を含む) → loop、世界が違う → wrong_dimension、
// startRiding(vehicle, force=true, sendEvent=true) が false → generic。dismount: 乗っていなければ not_riding。

// Rider はエンティティの乗り降り(Entity.startRiding / stopRiding)を持つ環境。
type Rider interface {
	Vehicle(e Entity) Entity
	// SelfAndPassengers は Entity.getSelfAndPassengers(自分と、その上に乗っているものすべて)。
	SelfAndPassengers(e Entity) []Entity
	StartRiding(passenger, vehicle Entity, force, sendEvent bool) bool
	StopRiding(passenger Entity)
}

func init() {
	register("ride <target> mount <vehicle>", func(c *Ctx) (int, error) {
		target, err := c.Entity("target")
		if err != nil {
			return 0, err
		}
		vehicle, err := c.Entity("vehicle")
		if err != nil {
			return 0, err
		}
		r, ok := c.Src.Env.(Rider)
		if !ok {
			c.Src.Env.Unimplemented("ride mount")
			return 0, nil
		}
		if v := r.Vehicle(target); v != nil {
			return 0, fail("commands.ride.already_riding", target.DisplayName(), v.DisplayName())
		}
		if vehicle.Type() == "minecraft:player" {
			return 0, fail("commands.ride.mount.failure.cant_ride_players")
		}
		for _, e := range r.SelfAndPassengers(target) {
			if e.ID() == vehicle.ID() {
				return 0, fail("commands.ride.mount.failure.loop")
			}
		}
		if !r.StartRiding(target, vehicle, true, true) {
			return 0, fail("commands.ride.mount.failure.generic", target.DisplayName(), vehicle.DisplayName())
		}
		c.Src.SendSuccess(translate("commands.ride.mount.success", target.DisplayName(), vehicle.DisplayName()), true)
		return 1, nil
	})
	register("ride <target> dismount", func(c *Ctx) (int, error) {
		target, err := c.Entity("target")
		if err != nil {
			return 0, err
		}
		r, ok := c.Src.Env.(Rider)
		if !ok {
			c.Src.Env.Unimplemented("ride dismount")
			return 0, nil
		}
		v := r.Vehicle(target)
		if v == nil {
			return 0, fail("commands.ride.not_riding", target.DisplayName())
		}
		r.StopRiding(target)
		c.Src.SendSuccess(translate("commands.ride.dismount.success", target.DisplayName(), v.DisplayName()), true)
		return 1, nil
	})
}
