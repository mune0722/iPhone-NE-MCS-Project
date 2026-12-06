package command

import (
	"math"
	"math/rand/v2"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
)

// /spreadplayers(SpreadPlayersCommand とその Position を javap で確認)。乱数はバニラと同じ列にはならない。
type spreadPos struct{ x, z float64 }

func (p *spreadPos) dist(o *spreadPos) float64 { return math.Hypot(p.x-o.x, p.z-o.z) }
func (p *spreadPos) length() float64           { return math.Sqrt(p.x*p.x + p.z*p.z) }
func (p *spreadPos) normalize() {
	d := p.length()
	p.x /= d
	p.z /= d
}
func (p *spreadPos) moveAway(o *spreadPos) { p.x -= o.x; p.z -= o.z }
func (p *spreadPos) clamp(minX, minZ, maxX, maxZ float64) bool {
	b := false
	if p.x < minX {
		p.x, b = minX, true
	} else if p.x > maxX {
		p.x, b = maxX, true
	}
	if p.z < minZ {
		p.z, b = minZ, true
	} else if p.z > maxZ {
		p.z, b = maxZ, true
	}
	return b
}
func (p *spreadPos) randomize(minX, minZ, maxX, maxZ float64) {
	p.x = minX + rand.Float64()*(maxX-minX)
	p.z = minZ + rand.Float64()*(maxZ-minZ)
}

const worldMinY, worldMaxY = -64, 319

// spawnY は Position.getSpawnY(maxHeight から下へ、足元が固体で上 2 マスが空気の最初の場所の上)。
func (p *spreadPos) spawnY(w World, maxY int) int {
	x, z := int(math.Floor(p.x)), int(math.Floor(p.z))
	air := func(y int) bool {
		st, ok := w.BlockState(x, y, z)
		return !ok || blockstate.States[st].Air
	}
	y := maxY + 1
	a := air(y)
	y--
	b := air(y)
	for y > worldMinY {
		y--
		c := air(y)
		if !c && b && a {
			return y + 1
		}
		a, b = b, c
	}
	return maxY + 1
}

func (p *spreadPos) isSafe(w World, maxY int) bool {
	y := p.spawnY(w, maxY) - 1
	st, ok := w.BlockState(int(math.Floor(p.x)), y, int(math.Floor(p.z)))
	if !ok || y >= maxY {
		return false
	}
	return !blockstate.States[st].Liquid && feature.BlockTag("entities_can_teleport_to")[st]
}

func init() {
	spread := func(c *Ctx, center Vec3, spreadDist, maxRange float32, maxHeight int, respectTeams bool, targets []Entity) (int, error) {
		if maxHeight < worldMinY {
			return 0, fail("commands.spreadplayers.failed.invalid.height", maxHeight, worldMinY)
		}
		cx, cz := float32(center.X), float32(center.Z)
		minX, minZ := float64(cx-maxRange), float64(cz-maxRange)
		maxX, maxZ := float64(cx+maxRange), float64(cz+maxRange)
		sb := c.Src.Env.Scoreboard()
		teamOf := func(e Entity) string {
			if e.AsPlayer() != nil {
				return sb.TeamOf[scoreHolderName(e)]
			}
			return ""
		}
		n := len(targets)
		if respectTeams {
			seen := map[string]bool{}
			for _, e := range targets {
				seen[teamOf(e)] = true
			}
			n = len(seen)
		}
		pos := make([]*spreadPos, n)
		for i := range pos {
			pos[i] = &spreadPos{}
			pos[i].randomize(minX, minZ, maxX, maxZ)
		}
		w := c.Src.Env.World()
		sd := float64(spreadDist)
		closest := math.MaxFloat32
		changed, iter := true, 0
		for ; iter < 10000 && changed; iter++ {
			changed = false
			closest = math.MaxFloat32
			for i, p := range pos {
				nearby := 0
				avg := &spreadPos{}
				for j, o := range pos {
					if i == j {
						continue
					}
					d := p.dist(o)
					closest = math.Min(d, closest)
					if d < sd {
						nearby++
						avg.x += o.x - p.x
						avg.z += o.z - p.z
					}
				}
				if nearby > 0 {
					avg.x /= float64(nearby)
					avg.z /= float64(nearby)
					if avg.length() > 0 {
						avg.normalize()
						p.moveAway(avg)
					} else {
						p.randomize(minX, minZ, maxX, maxZ)
					}
					changed = true
				}
				if p.clamp(minX, minZ, maxX, maxZ) {
					changed = true
				}
			}
			if !changed {
				for _, p := range pos {
					if !p.isSafe(w, maxHeight) {
						p.randomize(minX, minZ, maxX, maxZ)
						changed = true
					}
				}
			}
		}
		if closest == math.MaxFloat32 {
			closest = 0
		}
		if iter >= 10000 {
			key := "commands.spreadplayers.failed.entities"
			if respectTeams {
				key = "commands.spreadplayers.failed.teams"
			}
			return 0, fail(key, len(pos), cx, cz, formatFixed(closest, 2))
		}
		// setPlayerPositions
		sum := 0.0
		idx := 0
		byTeam := map[string]*spreadPos{}
		for _, e := range targets {
			var p *spreadPos
			if respectTeams {
				t := teamOf(e)
				if _, ok := byTeam[t]; !ok {
					byTeam[t] = pos[idx]
					idx++
				}
				p = byTeam[t]
			} else {
				p = pos[idx]
				idx++
			}
			yaw, pitch := e.Rot()
			e.TeleportTo(math.Floor(p.x)+0.5, float64(p.spawnY(w, maxHeight)), math.Floor(p.z)+0.5, yaw, pitch)
			d := math.MaxFloat64
			for _, o := range pos {
				if o != p {
					d = math.Min(p.dist(o), d)
				}
			}
			sum += d
		}
		avgDist := 0.0
		if len(targets) >= 2 {
			avgDist = sum / float64(len(targets))
		}
		kind := "entities"
		if respectTeams {
			kind = "teams"
		}
		c.Src.SendSuccess(translate("commands.spreadplayers.success."+kind, len(pos), cx, cz, formatFixed(avgDist, 2)), true)
		return len(pos), nil
	}
	run := func(c *Ctx, withHeight bool) (int, error) {
		v := c.Vec3("center")
		maxH := worldMaxY
		if withHeight {
			maxH = c.Int("maxHeight")
		}
		ts, err := c.Entities("targets")
		if err != nil {
			return 0, err
		}
		return spread(c, v, c.Float("spreadDistance"), c.Float("maxRange"), maxH, c.Bool("respectTeams"), ts)
	}
	register("spreadplayers <center> <spreadDistance> <maxRange> <respectTeams> <targets>", func(c *Ctx) (int, error) { return run(c, false) })
	register("spreadplayers <center> <spreadDistance> <maxRange> under <maxHeight> <respectTeams> <targets>", func(c *Ctx) (int, error) { return run(c, true) })
}
