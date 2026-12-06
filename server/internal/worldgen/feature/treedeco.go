package feature

import (
	"sort"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// decoCtx は TreeDecorator.Context。logs/leaves/roots は HashSet の走査順から Y の昇順に安定ソートした並び。
type decoCtx struct {
	c                   *treeCtx
	logs, leaves, roots []Pos
}

func sortedByY(s *JSet) []Pos {
	l := s.Slice()
	sort.SliceStable(l, func(i, j int) bool { return l[i].Y < l[j].Y })
	return l
}

func newDecoCtx(c *treeCtx) *decoCtx {
	return &decoCtx{c, sortedByY(c.trunk), sortedByY(c.foliage), sortedByY(c.roots)}
}

func (d *decoCtx) isAir(p Pos) bool { return blockstate.States[d.c.reg.State(p.X, p.Y, p.Z)].Air }

func (d *decoCtx) setBlock(p Pos, s uint16) { d.c.decoSet(p, s) }

func (d *decoCtx) placeVine(p Pos, face string) {
	id, _ := blockstate.ID("minecraft:vine", map[string]string{face: "true"})
	d.setBlock(p, uint16(id))
}

type treeDecorator interface{ place(d *decoCtx) }

func parseTreeDecorator(m map[string]any) treeDecorator {
	switch typeOf(m) {
	case "trunk_vine":
		return trunkVine{}
	case "leave_vine":
		return leaveVine{float32(asFloat(m["probability"]))}
	case "alter_ground":
		return alterGround{parseStateProvider(m["provider"])}
	case "place_on_ground":
		return placeOnGround{optInt(m, "tries", 128), optInt(m, "radius", 2), optInt(m, "height", 1), parseStateProvider(m["block_state_provider"])}
	case "beehive":
		return beehive{float32(asFloat(m["probability"]))}
	case "attached_to_logs":
		a := attachedToLogs{prob: float32(asFloat(m["probability"])), provider: parseStateProvider(m["block_provider"])}
		for _, v := range asList(m["directions"]) {
			a.dirs = append(a.dirs, dirIndex(v.(string)))
		}
		return a
	case "cocoa":
		return cocoa{float32(asFloat(m["probability"]))}
	}
	panic(ErrUnsupported{"tree decorator " + typeOf(m)})
}

// lowestTrunkOrRoot は TreeFeature.getLowestTrunkOrRootOfTree。
func (d *decoCtx) lowestTrunkOrRoot() []Pos {
	var out []Pos
	switch {
	case len(d.roots) == 0:
		out = append(out, d.logs...)
	case len(d.logs) > 0 && d.roots[0].Y == d.logs[0].Y:
		out = append(out, d.logs...)
		out = append(out, d.roots...)
	default:
		out = append(out, d.roots...)
	}
	return out
}

type trunkVine struct{}

func (trunkVine) place(d *decoCtx) {
	r := d.c.r
	for _, p := range d.logs {
		if r.NextIntN(3) > 0 {
			if q := p.Move(dirWest, 1); d.isAir(q) {
				d.placeVine(q, "east")
			}
		}
		if r.NextIntN(3) > 0 {
			if q := p.Move(dirEast, 1); d.isAir(q) {
				d.placeVine(q, "west")
			}
		}
		if r.NextIntN(3) > 0 {
			if q := p.Move(dirNorth, 1); d.isAir(q) {
				d.placeVine(q, "south")
			}
		}
		if r.NextIntN(3) > 0 {
			if q := p.Move(dirSouth, 1); d.isAir(q) {
				d.placeVine(q, "north")
			}
		}
	}
}

type leaveVine struct{ prob float32 }

func (v leaveVine) addHanging(d *decoCtx, p Pos, face string) {
	d.placeVine(p, face)
	n := 4
	p = p.Below(1)
	for d.isAir(p) && n > 0 {
		d.placeVine(p, face)
		p = p.Below(1)
		n--
	}
}

func (v leaveVine) place(d *decoCtx) {
	r := d.c.r
	for _, p := range d.leaves {
		if r.NextFloat() < v.prob {
			if q := p.Move(dirWest, 1); d.isAir(q) {
				v.addHanging(d, q, "east")
			}
		}
		if r.NextFloat() < v.prob {
			if q := p.Move(dirEast, 1); d.isAir(q) {
				v.addHanging(d, q, "west")
			}
		}
		if r.NextFloat() < v.prob {
			if q := p.Move(dirNorth, 1); d.isAir(q) {
				v.addHanging(d, q, "south")
			}
		}
		if r.NextFloat() < v.prob {
			if q := p.Move(dirSouth, 1); d.isAir(q) {
				v.addHanging(d, q, "north")
			}
		}
	}
}

type alterGround struct{ provider stateProvider }

func (a alterGround) placeBlockAt(d *decoCtx, pos Pos) {
	for y := int32(2); y >= -3; y-- {
		p := pos.Above(y)
		if s, ok := a.provider.state(d.c.reg, d.c.r, p); ok {
			d.setBlock(p, s)
			break
		}
		if !d.isAir(p) && y < 0 {
			break
		}
	}
}

func (a alterGround) placeCircle(d *decoCtx, pos Pos) {
	for x := int32(-2); x <= 2; x++ {
		for z := int32(-2); z <= 2; z++ {
			if absI(x) != 2 || absI(z) != 2 {
				a.placeBlockAt(d, pos.Add(x, 0, z))
			}
		}
	}
}

func (a alterGround) place(d *decoCtx) {
	lowest := d.lowestTrunkOrRoot()
	if len(lowest) == 0 {
		return
	}
	y0 := lowest[0].Y
	for _, pos := range lowest {
		if pos.Y != y0 {
			continue
		}
		a.placeCircle(d, pos.Move(dirWest, 1).Move(dirNorth, 1))
		a.placeCircle(d, pos.Move(dirEast, 2).Move(dirNorth, 1))
		a.placeCircle(d, pos.Move(dirWest, 1).Move(dirSouth, 2))
		a.placeCircle(d, pos.Move(dirEast, 2).Move(dirSouth, 2))
		for i := 0; i < 5; i++ {
			n := d.c.r.NextIntN(64)
			x, z := n%8, n/8
			if x == 0 || x == 7 || z == 0 || z == 7 {
				a.placeCircle(d, pos.Add(-3+x, 0, -3+z))
			}
		}
	}
}

type placeOnGround struct {
	tries, radius, height int32
	provider              stateProvider
}

func isSolidRender(s uint16) bool {
	st := &blockstate.States[s]
	return st.Occlude && st.OccFaces == "FFFFFF"
}

func (g placeOnGround) place(d *decoCtx) {
	lowest := d.lowestTrunkOrRoot()
	if len(lowest) == 0 {
		return
	}
	r := d.c.r
	first := lowest[0]
	y := first.Y
	minX, maxX, minZ, maxZ := first.X, first.X, first.Z, first.Z
	for _, p := range lowest {
		if p.Y == y {
			minX, maxX = min(minX, p.X), max(maxX, p.X)
			minZ, maxZ = min(minZ, p.Z), max(maxZ, p.Z)
		}
	}
	// BoundingBox.inflatedBy(radius, height, radius)
	bx0, bx1 := minX-g.radius, maxX+g.radius
	by0, by1 := y-g.height, y+g.height
	bz0, bz1 := minZ-g.radius, maxZ+g.radius
	for i := int32(0); i < g.tries; i++ {
		x := r.NextIntN(bx1-bx0+1) + bx0
		yy := r.NextIntN(by1-by0+1) + by0
		z := r.NextIntN(bz1-bz0+1) + bz0
		g.attempt(d, Pos{x, yy, z})
	}
}

func (g placeOnGround) attempt(d *decoCtx, pos Pos) {
	above := pos.Above(1)
	reg := d.c.reg
	as := reg.State(above.X, above.Y, above.Z)
	if (blockstate.States[as].Air || blockstate.States[as].Block == "minecraft:vine") &&
		isSolidRender(reg.State(pos.X, pos.Y, pos.Z)) &&
		reg.Height(MotionBlockingNoLeaves, pos.X, pos.Z) <= above.Y {
		s, _ := g.provider.state(reg, d.c.r, above)
		d.setBlock(above, s)
	}
}

type cocoa struct{ prob float32 }

func (c cocoa) place(d *decoCtx) {
	r := d.c.r
	if r.NextFloat() >= c.prob {
		return
	}
	if len(d.logs) == 0 {
		return
	}
	y0 := d.logs[0].Y
	for _, p := range d.logs {
		if p.Y-y0 > 2 {
			continue
		}
		for _, dir := range horizontalDirs {
			if r.NextFloat() <= 0.25 {
				opp := opposite(dir)
				pos := p.Add(dirVec[opp][0], 0, dirVec[opp][2])
				if d.isAir(pos) {
					age := itoa32(r.NextIntN(3))
					id, _ := blockstate.ID("minecraft:cocoa", map[string]string{"age": age, "facing": dirName(dir)})
					d.setBlock(pos, uint16(id))
				}
			}
		}
	}
}

func dirName(d int) string { return [6]string{"down", "up", "north", "south", "west", "east"}[d] }

type beehive struct{ prob float32 }

func (b beehive) place(d *decoCtx) {
	r := d.c.r
	if len(d.logs) == 0 {
		return
	}
	if r.NextFloat() >= b.prob {
		return
	}
	var y int32
	if len(d.leaves) > 0 {
		y = max(d.leaves[0].Y-1, d.logs[0].Y+1)
	} else {
		y = min(d.logs[0].Y+1+r.NextIntN(3), d.logs[len(d.logs)-1].Y)
	}
	var list []Pos
	for _, p := range d.logs {
		if p.Y != y {
			continue
		}
		for _, dir := range []int{dirEast, dirSouth, dirWest} { // 水平のうち WORLDGEN_FACING(南) の反対(北)以外
			list = append(list, p.Move(dir, 1))
		}
	}
	if len(list) == 0 {
		return
	}
	// Util.shuffle
	for i := len(list); i > 1; i-- {
		j := int(r.NextIntN(int32(i)))
		list[i-1], list[j] = list[j], list[i-1]
	}
	var at *Pos
	for i := range list {
		if d.isAir(list[i]) && d.isAir(list[i].Move(dirSouth, 1)) {
			at = &list[i]
			break
		}
	}
	if at == nil {
		return
	}
	id, _ := blockstate.ID("minecraft:bee_nest", map[string]string{"facing": "south"})
	d.setBlock(*at, uint16(id))
	n := 2 + r.NextIntN(2)
	var bees []any
	for k := int32(0); k < n; k++ {
		bees = append(bees, map[string]any{
			"entity_data":       map[string]any{"id": "minecraft:bee"},
			"min_ticks_in_hive": int32(600),
			"ticks_in_hive":     r.NextIntN(599),
		})
	}
	d.c.reg.SetBlockEntity(at.X, at.Y, at.Z, map[string]any{"id": "minecraft:beehive", "bees": bees})
}

// attachedToLogs は AttachedToLogsDecorator(丸太の隣にブロックを付ける。倒木の log_decorators 用)。
type attachedToLogs struct {
	prob     float32
	provider stateProvider
	dirs     []int
}

func (a attachedToLogs) place(d *decoCtx) {
	r := d.c.r
	logs := append([]Pos(nil), d.logs...)
	// Util.shuffledCopy
	for i := len(logs); i > 1; i-- {
		j := int(r.NextIntN(int32(i)))
		logs[i-1], logs[j] = logs[j], logs[i-1]
	}
	for _, p := range logs {
		dir := a.dirs[r.NextIntN(int32(len(a.dirs)))]
		q := p.Rel(dir)
		if r.NextFloat() <= a.prob && d.isAir(q) {
			if s, ok := a.provider.state(d.c.reg, r, q); ok {
				d.setBlock(q, s)
			}
		}
	}
}
