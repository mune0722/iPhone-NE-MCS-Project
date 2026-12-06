package feature

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"

func init() {
	featureTypes["disk"] = parseDisk
	featureTypes["block_column"] = parseBlockColumn
}

// ---- disk ----

type disk struct {
	provider   stateProvider
	target     BlockPredicate
	radius     IntProvider
	halfHeight int32
}

func parseDisk(m map[string]any) Feature {
	return &disk{parseStateProvider(m["state_provider"]), ParseBlockPredicate(m["target"]), ParseIntProvider(m["radius"]), asInt(m["half_height"])}
}

func (d *disk) Place(reg *Region, r Random, pos Pos) bool {
	placed := false
	top := pos.Y + d.halfHeight
	bottom := pos.Y - d.halfHeight - 1
	rad := d.radius.Sample(r)
	// BlockPos.betweenClosed の並び(x が最も速く、次に y、最後に z)
	for z := pos.Z - rad; z <= pos.Z+rad; z++ {
		for x := pos.X - rad; x <= pos.X+rad; x++ {
			dx, dz := x-pos.X, z-pos.Z
			if dx*dx+dz*dz <= rad*rad {
				if d.placeColumn(reg, r, top, bottom, x, z) {
					placed = true
				}
			}
		}
	}
	return placed
}

func (d *disk) placeColumn(reg *Region, r Random, top, bottom, x, z int32) bool {
	placed := false
	for y := top; y > bottom; y-- {
		p := Pos{x, y, z}
		if d.target.Test(reg, p) {
			if s, ok := d.provider.state(reg, r, p); ok {
				reg.SetBlock(x, y, z, s)
				placed = true
			}
		}
	}
	return placed
}

// ---- block_column ----

type columnLayer struct {
	height   IntProvider
	provider stateProvider
}

type blockColumn struct {
	layers  []columnLayer
	dir     int
	allowed BlockPredicate
	prioTip bool
}

func parseBlockColumn(m map[string]any) Feature {
	b := &blockColumn{dir: dirNames[m["direction"].(string)], allowed: ParseBlockPredicate(m["allowed_placement"])}
	if v, ok := m["prioritize_tip"].(bool); ok {
		b.prioTip = v
	}
	for _, e := range asList(m["layers"]) {
		em := asMap(e)
		b.layers = append(b.layers, columnLayer{ParseIntProvider(em["height"]), parseStateProvider(em["provider"])})
	}
	return b
}

func (b *blockColumn) Place(reg *Region, r Random, pos Pos) bool {
	n := len(b.layers)
	heights := make([]int32, n)
	total := int32(0)
	for i, l := range b.layers {
		heights[i] = l.height.Sample(r)
		total += heights[i]
	}
	if total == 0 {
		return false
	}
	cursor := pos
	checker := pos.Rel(b.dir)
	for i := int32(0); i < total; i++ {
		if !b.allowed.Test(reg, checker) {
			truncate(heights, total, i, b.prioTip)
			break
		}
		checker = checker.Rel(b.dir)
	}
	for i, l := range b.layers {
		h := heights[i]
		if h == 0 {
			continue
		}
		for k := int32(0); k < h; k++ {
			s, _ := l.provider.state(reg, r, cursor)
			reg.SetBlock(cursor.X, cursor.Y, cursor.Z, s)
			cursor = cursor.Rel(b.dir)
		}
	}
	return true
}

// truncate は BlockColumnFeature.truncate。
func truncate(h []int32, total, placed int32, prioritizeTip bool) {
	remove := total - placed
	step, start, end := int32(-1), int32(len(h)-1), int32(-1)
	if prioritizeTip {
		step, start, end = 1, 0, int32(len(h))
	}
	for idx := start; idx != end && remove > 0; idx += step {
		x := min(h[idx], remove)
		remove -= x
		h[idx] -= x
	}
}

var _ = blockstate.States
