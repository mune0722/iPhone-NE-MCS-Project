package feature

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"

func init() { featureTypes["random_neighbor_spread"] = parseNeighborSpread }

// neighborSpread は RandomNeighborSpreadFeature(グロウストーンの塊など)。
type neighborSpread struct {
	block      stateProvider
	set        map[string]bool
	tag        []bool
	canReplace BlockPredicate
	attempts   IntProvider
	xz, y      IntProvider
}

func parseNeighborSpread(m map[string]any) Feature {
	n := &neighborSpread{
		block:      parseStateProvider(m["block"]),
		canReplace: ParseBlockPredicate(m["can_replace"]),
		attempts:   ParseIntProvider(m["attempts"]),
		xz:         ParseIntProvider(m["xz_offset"]),
		y:          ParseIntProvider(m["y_offset"]),
	}
	n.set, n.tag = parseBlockSet(m["accepted_neighbors"])
	return n
}

func (n *neighborSpread) accepted(s uint16) bool {
	if n.tag != nil {
		return n.tag[s]
	}
	return n.set[blockstate.States[s].Block]
}

func (n *neighborSpread) Place(reg *Region, r Random, origin Pos) bool {
	s, _ := n.block.state(reg, r, origin)
	reg.SetBlock(origin.X, origin.Y, origin.Z, s)
	cnt := n.attempts.Sample(r)
	for i := int32(0); i < cnt; i++ {
		dx := n.xz.Sample(r)
		dy := n.y.Sample(r)
		dz := n.xz.Sample(r)
		p := origin.Add(dx, dy, dz)
		if !n.canReplace.Test(reg, p) {
			continue
		}
		c := 0
		for d := 0; d < 6; d++ {
			q := p.Rel(d)
			if n.accepted(reg.State(q.X, q.Y, q.Z)) {
				c++
			}
			if c > 1 {
				break
			}
		}
		if c == 1 {
			s, _ := n.block.state(reg, r, p)
			reg.SetBlock(p.X, p.Y, p.Z, s)
		}
	}
	return true
}
