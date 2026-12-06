package feature

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"

func init() { featureTypes["stepped_column_cluster"] = parseSteppedColumn }

// steppedColumn は SteppedColumnClusterFeature(玄武岩の柱のかたまり)。
type steppedColumn struct {
	block                               stateProvider
	continueThrough, canReplace         BlockPredicate
	cannotPlaceOn                       []bool
	cannotSet                           map[string]bool
	clusterReach, columnCount, colReach IntProvider
	height                              IntProvider
}

func parseSteppedColumn(m map[string]any) Feature {
	s := &steppedColumn{
		block:           parseStateProvider(m["block"]),
		continueThrough: ParseBlockPredicate(m["continue_through"]),
		canReplace:      ParseBlockPredicate(m["can_replace"]),
		clusterReach:    ParseIntProvider(m["cluster_reach"]),
		columnCount:     ParseIntProvider(m["column_count"]),
		colReach:        ParseIntProvider(m["column_reach"]),
		height:          ParseIntProvider(m["height"]),
	}
	s.cannotSet, s.cannotPlaceOn = parseBlockSet(m["cannot_place_on"])
	return s
}

func (s *steppedColumn) cannot(st uint16) bool {
	if s.cannotPlaceOn != nil {
		return s.cannotPlaceOn[st]
	}
	return s.cannotSet[blockstate.States[st].Block]
}

func (s *steppedColumn) canPlaceAt(reg *Region, p Pos) bool {
	if !s.canReplace.Test(reg, p) {
		return false
	}
	below := reg.State(p.X, p.Y-1, p.Z)
	return !blockstate.States[below].Air && !s.cannot(below)
}

func (s *steppedColumn) Place(reg *Region, r Random, origin Pos) bool {
	if !s.canPlaceAt(reg, origin) {
		return false
	}
	h := s.height.Sample(r)
	reach := min(h, s.clusterReach.Sample(r))
	count := s.columnCount.Sample(r)
	placed := false
	w := 2*reach + 1
	for i := int32(0); i < count; i++ {
		x := origin.X - reach + r.NextIntN(w)
		y := origin.Y + r.NextIntN(1)
		z := origin.Z - reach + r.NextIntN(w)
		p := Pos{x, y, z}
		d := h - (abs32(p.X-origin.X) + abs32(p.Y-origin.Y) + abs32(p.Z-origin.Z))
		if d >= 0 {
			if s.placeColumn(reg, r, p, d, s.colReach.Sample(r)) {
				placed = true
			}
		}
	}
	return placed
}

func (s *steppedColumn) placeColumn(reg *Region, r Random, origin Pos, dist, reach int32) bool {
	placed := false
	for z := origin.Z - reach; z <= origin.Z+reach; z++ {
		for y := origin.Y; y <= origin.Y; y++ {
			for x := origin.X - reach; x <= origin.X+reach; x++ {
				p := Pos{x, y, z}
				dm := abs32(p.X-origin.X) + abs32(p.Y-origin.Y) + abs32(p.Z-origin.Z)
				var found *Pos
				if s.canReplace.Test(reg, p) {
					found = s.findSurface(reg, p, dm)
				} else {
					found = s.findAir(reg, p, dm)
				}
				if found == nil {
					continue
				}
				n := dist - dm/2
				cur := *found
				for ; n >= 0; n-- {
					if s.canReplace.Test(reg, cur) {
						st, _ := s.block.state(reg, r, cur)
						reg.SetBlock(cur.X, cur.Y, cur.Z, st)
						cur = cur.Above(1)
						placed = true
					} else if s.continueThrough.Test(reg, cur) {
						cur = cur.Above(1)
					} else {
						break
					}
				}
			}
		}
	}
	return placed
}

func (s *steppedColumn) findSurface(reg *Region, p Pos, reach int32) *Pos {
	for p.Y > MinY+1 && reach > 0 {
		reach--
		if s.canPlaceAt(reg, p) {
			return &p
		}
		p.Y--
	}
	return nil
}

func (s *steppedColumn) findAir(reg *Region, p Pos, reach int32) *Pos {
	for p.Y <= MaxY && reach > 0 {
		reach--
		st := reg.State(p.X, p.Y, p.Z)
		if s.cannot(st) {
			return nil
		}
		if blockstate.States[st].Air {
			return &p
		}
		p.Y++
	}
	return nil
}
