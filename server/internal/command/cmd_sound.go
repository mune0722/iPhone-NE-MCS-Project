package command

import (
	"math"
	"math/rand/v2"
)

// 音の種類(SoundSource の宣言順)。
var soundSources = []string{"master", "music", "record", "weather", "block", "hostile", "neutral", "player", "ambient", "voice", "ui"}

type soundPlayer interface {
	SendSound(id string, source int, x, y, z float64, volume, pitch float32, seed int64)
	StopSound(source int, sound string)
}

type particlePlayer interface {
	SendParticle(id string, hasData, force bool, x, y, z float64, dx, dy, dz, speed float32, count int) bool
}

func idArg(c *Ctx, name string) string {
	switch v := c.Arg(name).(type) {
	case string:
		return v
	}
	return ""
}

// /playsound /stopsound /particle(PlaySoundCommand・StopSoundCommand・ParticleCommand を javap で確認)。
func init() {
	playSound := func(c *Ctx, ps []Player, sound string, source int, pos Vec3, volume, pitch, minVolume float32) (int, error) {
		rng := float32(16)
		if volume > 1 {
			rng = 16 * volume
		}
		maxDistSq := float64(rng * rng)
		seed := int64(rand.Uint64())
		var t tracker
		for _, p := range ps {
			pp := p.Pos()
			dx, dy, dz := pos.X-pp.X, pos.Y-pp.Y, pos.Z-pp.Z
			d2 := dx*dx + dy*dy + dz*dz
			v := volume
			at := pos
			if d2 > maxDistSq {
				if minVolume <= 0 {
					continue
				}
				d := math.Sqrt(d2)
				at = Vec3{pp.X + dx/d*2, pp.Y + dy/d*2, pp.Z + dz/d*2}
				v = minVolume
			}
			if sp, ok := p.(soundPlayer); ok {
				sp.SendSound(sound, source, at.X, at.Y, at.Z, v, pitch, seed)
			}
			t.trackBool(p.DisplayName(), true)
		}
		return t.feedback(c,
			func(el any, _ int) Msg { return translate("commands.playsound.success.single", sound, el) },
			func(n, _ int) Msg { return translate("commands.playsound.success.multiple", sound, n) },
			fail("commands.playsound.failed"))
	}
	caller := func(c *Ctx) []Player {
		if c.Src.Entity != nil {
			if p := c.Src.Entity.AsPlayer(); p != nil {
				return []Player{p}
			}
		}
		return nil
	}
	register("playsound <sound>", func(c *Ctx) (int, error) {
		return playSound(c, caller(c), idArg(c, "sound"), 0, c.Src.Pos, 1, 1, 0)
	})
	for i, name := range soundSources {
		i := i
		base := "playsound <sound> " + name
		register(base, func(c *Ctx) (int, error) {
			return playSound(c, caller(c), idArg(c, "sound"), i, c.Src.Pos, 1, 1, 0)
		})
		register(base+" <targets>", func(c *Ctx) (int, error) {
			ps, err := c.Players("targets")
			if err != nil {
				return 0, err
			}
			return playSound(c, ps, idArg(c, "sound"), i, c.Src.Pos, 1, 1, 0)
		})
		reg := func(path string, withVol, withPitch, withMin bool) {
			register(path, func(c *Ctx) (int, error) {
				ps, err := c.Players("targets")
				if err != nil {
					return 0, err
				}
				v, p, m := float32(1), float32(1), float32(0)
				if withVol {
					v = c.Float("volume")
				}
				if withPitch {
					p = c.Float("pitch")
				}
				if withMin {
					m = c.Float("minVolume")
				}
				return playSound(c, ps, idArg(c, "sound"), i, c.Vec3("pos"), v, p, m)
			})
		}
		reg(base+" <targets> <pos>", false, false, false)
		reg(base+" <targets> <pos> <volume>", true, false, false)
		reg(base+" <targets> <pos> <volume> <pitch>", true, true, false)
		reg(base+" <targets> <pos> <volume> <pitch> <minVolume>", true, true, true)
	}

	stop := func(c *Ctx, source int, sound string) (int, error) {
		ps, err := c.Players("targets")
		if err != nil {
			return 0, err
		}
		for _, p := range ps {
			if sp, ok := p.(soundPlayer); ok {
				sp.StopSound(source, sound)
			}
		}
		switch {
		case source >= 0 && sound != "":
			c.Src.SendSuccess(translate("commands.stopsound.success.source.sound", sound, soundSources[source]), true)
		case source >= 0:
			c.Src.SendSuccess(translate("commands.stopsound.success.source.any", soundSources[source]), true)
		case sound != "":
			c.Src.SendSuccess(translate("commands.stopsound.success.sourceless.sound", sound), true)
		default:
			c.Src.SendSuccess(translate("commands.stopsound.success.sourceless.any"), true)
		}
		return len(ps), nil
	}
	register("stopsound <targets>", func(c *Ctx) (int, error) { return stop(c, -1, "") })
	register("stopsound <targets> *", func(c *Ctx) (int, error) { return stop(c, -1, "") })
	register("stopsound <targets> * <sound>", func(c *Ctx) (int, error) { return stop(c, -1, idArg(c, "sound")) })
	for i, name := range soundSources {
		i := i
		register("stopsound <targets> "+name, func(c *Ctx) (int, error) { return stop(c, i, "") })
		register("stopsound <targets> "+name+" <sound>", func(c *Ctx) (int, error) { return stop(c, i, idArg(c, "sound")) })
	}

	// particle: 付随データのある粒子(ParticleArgument の options)
	dataful := map[string]bool{"minecraft:block": true, "minecraft:block_marker": true, "minecraft:falling_dust": true,
		"minecraft:dust_pillar": true, "minecraft:block_crumble": true, "minecraft:dust": true,
		"minecraft:dust_color_transition": true, "minecraft:item": true, "minecraft:sculk_charge": true,
		"minecraft:shriek": true, "minecraft:power": true, "minecraft:entity_effect": true, "minecraft:tinted_leaves": true,
		"minecraft:flash": true, "minecraft:dragon_breath": true, "minecraft:trail": true, "minecraft:vibration": true}
	particle := func(c *Ctx, pos, delta Vec3, speed float32, count int, force bool, viewers []Player) (int, error) {
		pa := c.Arg("name").(*ParticleArg)
		n := 0
		for _, p := range viewers {
			if pp, ok := p.(particlePlayer); ok {
				if pp.SendParticle(pa.ID, dataful[pa.ID], force, pos.X, pos.Y, pos.Z, float32(delta.X), float32(delta.Y), float32(delta.Z), speed, count) {
					n++
				}
			} else {
				n++
			}
		}
		if n == 0 {
			return 0, fail("commands.particle.failed")
		}
		c.Src.SendSuccess(translate("commands.particle.success", pa.ID), true)
		return n, nil
	}
	all := func(c *Ctx) []Player { return c.Src.Env.Players() }
	register("particle <name>", func(c *Ctx) (int, error) { return particle(c, c.Src.Pos, Vec3{}, 0, 0, false, all(c)) })
	register("particle <name> <pos>", func(c *Ctx) (int, error) { return particle(c, c.Vec3("pos"), Vec3{}, 0, 0, false, all(c)) })
	full := func(c *Ctx, force bool, viewers []Player) (int, error) {
		return particle(c, c.Vec3("pos"), c.Vec3("delta"), c.Float("speed"), c.Int("count"), force, viewers)
	}
	register("particle <name> <pos> <delta> <speed> <count>", func(c *Ctx) (int, error) { return full(c, false, all(c)) })
	register("particle <name> <pos> <delta> <speed> <count> normal", func(c *Ctx) (int, error) { return full(c, false, all(c)) })
	register("particle <name> <pos> <delta> <speed> <count> force", func(c *Ctx) (int, error) { return full(c, true, all(c)) })
	register("particle <name> <pos> <delta> <speed> <count> normal <viewers>", func(c *Ctx) (int, error) {
		ps, err := c.Players("viewers")
		if err != nil {
			return 0, err
		}
		return full(c, false, ps)
	})
	register("particle <name> <pos> <delta> <speed> <count> force <viewers>", func(c *Ctx) (int, error) {
		ps, err := c.Players("viewers")
		if err != nil {
			return 0, err
		}
		return full(c, true, ps)
	})
}
