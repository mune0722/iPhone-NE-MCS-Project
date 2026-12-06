package placement

// レール:BaseRailBlock・RailBlock・PoweredRailBlock と RailState の移植。

func isRailState(s uint16) bool { return isA(bname(s), "BaseRailBlock") }

func (cx *ctx) isRailAt(p [3]int) bool { return isRailState(cx.w.at(p)) }

func isStraightRail(s uint16) bool { return isA(bname(s), "PoweredRailBlock") }

// shapeOf は、レールの形(RailShape)の名前。
func railShape(s uint16) string { return prop(s, "shape") }

func isSlopeShape(sh string) bool { return len(sh) > 9 && sh[:9] == "ascending" }

type railState struct {
	cx          *ctx
	pos         [3]int
	state       uint16
	isStraight  bool
	connections [][3]int
}

func (cx *ctx) newRailState(pos [3]int, s uint16) *railState {
	r := &railState{cx: cx, pos: pos, state: s, isStraight: isStraightRail(s)}
	r.updateConnections(railShape(s))
	return r
}

func (r *railState) updateConnections(shape string) {
	p := r.pos
	n, so, w, e := rel(p, North), rel(p, South), rel(p, West), rel(p, East)
	up := func(q [3]int) [3]int { return rel(q, Up) }
	switch shape {
	case "north_south":
		r.connections = [][3]int{n, so}
	case "east_west":
		r.connections = [][3]int{w, e}
	case "ascending_east":
		r.connections = [][3]int{w, up(e)}
	case "ascending_west":
		r.connections = [][3]int{up(w), e}
	case "ascending_north":
		r.connections = [][3]int{up(n), so}
	case "ascending_south":
		r.connections = [][3]int{n, up(so)}
	case "south_east":
		r.connections = [][3]int{e, so}
	case "south_west":
		r.connections = [][3]int{w, so}
	case "north_west":
		r.connections = [][3]int{w, n}
	case "north_east":
		r.connections = [][3]int{e, n}
	}
}

func (r *railState) removeSoftConnections() {
	for i := 0; i < len(r.connections); i++ {
		o := r.getRail(r.connections[i])
		if o != nil && o.connectsTo(r) {
			r.connections[i] = o.pos
		} else {
			r.connections = append(r.connections[:i], r.connections[i+1:]...)
			i--
		}
	}
}

func (r *railState) hasRail(p [3]int) bool {
	return r.cx.isRailAt(p) || r.cx.isRailAt(rel(p, Up)) || r.cx.isRailAt(rel(p, Down))
}

func (r *railState) getRail(p [3]int) *railState {
	for _, q := range [][3]int{p, rel(p, Up), rel(p, Down)} {
		if s := r.cx.w.at(q); isRailState(s) {
			return r.cx.newRailState(q, s)
		}
	}
	return nil
}

func (r *railState) connectsTo(o *railState) bool { return r.hasConnection(o.pos) }

func (r *railState) hasConnection(p [3]int) bool {
	for _, c := range r.connections {
		if c[0] == p[0] && c[2] == p[2] {
			return true
		}
	}
	return false
}

func (r *railState) countPotentialConnections() int {
	n := 0
	for _, d := range [4]int{North, South, West, East} {
		if r.hasRail(rel(r.pos, d)) {
			n++
		}
	}
	return n
}

func (r *railState) canConnectTo(o *railState) bool {
	return r.connectsTo(o) || len(r.connections) != 2
}

func (r *railState) ascend(shape string) string {
	north, south, west, east := rel(r.pos, North), rel(r.pos, South), rel(r.pos, West), rel(r.pos, East)
	if shape == "north_south" {
		if r.cx.isRailAt(rel(north, Up)) {
			shape = "ascending_north"
		}
		if r.cx.isRailAt(rel(south, Up)) {
			shape = "ascending_south"
		}
	}
	if shape == "east_west" {
		if r.cx.isRailAt(rel(east, Up)) {
			shape = "ascending_east"
		}
		if r.cx.isRailAt(rel(west, Up)) {
			shape = "ascending_west"
		}
	}
	return shape
}

func (r *railState) connectTo(o *railState) {
	r.connections = append(r.connections, o.pos)
	n, s := r.hasConnection(rel(r.pos, North)), r.hasConnection(rel(r.pos, South))
	w, e := r.hasConnection(rel(r.pos, West)), r.hasConnection(rel(r.pos, East))
	shape := ""
	if n || s {
		shape = "north_south"
	}
	if w || e {
		shape = "east_west"
	}
	if !r.isStraight {
		if s && e && !n && !w {
			shape = "south_east"
		}
		if s && w && !n && !e {
			shape = "south_west"
		}
		if n && w && !s && !e {
			shape = "north_west"
		}
		if n && e && !s && !w {
			shape = "north_east"
		}
	}
	shape = r.ascend(shape)
	if shape == "" {
		shape = "north_south"
	}
	r.state = with(r.state, "shape", shape)
	r.cx.setBlockAndUpdate(r.pos, r.state)
}

func (r *railState) hasNeighborRail(p [3]int) bool {
	o := r.getRail(p)
	if o == nil {
		return false
	}
	o.removeSoftConnections()
	return o.canConnectTo(r)
}

func (r *railState) place(powered, first bool, shape string) *railState {
	n := r.hasNeighborRail(rel(r.pos, North))
	s := r.hasNeighborRail(rel(r.pos, South))
	w := r.hasNeighborRail(rel(r.pos, West))
	e := r.hasNeighborRail(rel(r.pos, East))
	sh := ""
	if (n || s) && !w && !e {
		sh = "north_south"
	}
	if (w || e) && !n && !s {
		sh = "east_west"
	}
	if !r.isStraight {
		if s && e && !n && !w {
			sh = "south_east"
		}
		if s && w && !n && !e {
			sh = "south_west"
		}
		if n && w && !s && !e {
			sh = "north_west"
		}
		if n && e && !s && !w {
			sh = "north_east"
		}
	}
	if sh == "" {
		// 縦も横も隣にレールがあるときは、もとの形(引数 shape)を残す
		if (n || s) && (w || e) {
			sh = shape
		} else if n || s {
			sh = "north_south"
		} else if w || e {
			sh = "east_west"
		}
		if !r.isStraight {
			if powered {
				if s && e {
					sh = "south_east"
				}
				if w && s {
					sh = "south_west"
				}
				if e && n {
					sh = "north_east"
				}
				if n && w {
					sh = "north_west"
				}
			} else {
				if n && w {
					sh = "north_west"
				}
				if e && n {
					sh = "north_east"
				}
				if w && s {
					sh = "south_west"
				}
				if s && e {
					sh = "south_east"
				}
			}
		}
	}
	sh = r.ascend(sh)
	if sh == "" {
		sh = shape
	}
	r.updateConnections(sh)
	r.state = with(r.state, "shape", sh)
	if first || r.cx.w.at(r.pos) != r.state {
		r.cx.setBlockAndUpdate(r.pos, r.state)
		for i := 0; i < len(r.connections); i++ {
			o := r.getRail(r.connections[i])
			if o == nil {
				continue
			}
			o.removeSoftConnections()
			if o.canConnectTo(r) {
				o.connectTo(r)
			}
		}
	}
	return r
}

// railOnPlace は BaseRailBlock.onPlace。
func (cx *ctx) railOnPlace(pos [3]int, s, old uint16, moved bool) {
	if bname(old) == bname(s) {
		return
	}
	cx.railUpdateState(s, pos, true)
}

// railUpdateState は BaseRailBlock.updateState(state, level, pos, movedByPiston)。
func (cx *ctx) railUpdateState(s uint16, pos [3]int, moved bool) uint16 {
	s = cx.railUpdateDir(pos, s, true)
	if isStraightRail(s) {
		cx.neighborChangedAt(pos, pos, bname(s))
	}
	return s
}

// railUpdateDir は BaseRailBlock.updateDir。
func (cx *ctx) railUpdateDir(pos [3]int, s uint16, first bool) uint16 {
	rs := cx.newRailState(pos, s)
	return rs.place(cx.hasNeighborSignal(pos), first, railShape(s)).state
}

// railNeighborChanged は BaseRailBlock.neighborChanged。
func (cx *ctx) railNeighborChanged(pos [3]int, s uint16) {
	if !isRailState(cx.w.at(pos)) || bname(cx.w.at(pos)) != bname(s) {
		return
	}
	if cx.railShouldBeRemoved(pos, railShape(s)) {
		cx.setBlock(pos, LegacyBlock(s), flagUpdateNeighbors|flagUpdateClients, maxRecursion)
		return
	}
	cx.railUpdate4(s, pos)
}

func (cx *ctx) canSupportRigid(p [3]int) bool { return sturdy(cx.w.at(p), Up) }

func (cx *ctx) railShouldBeRemoved(pos [3]int, shape string) bool {
	if !cx.canSupportRigid(rel(pos, Down)) {
		return true
	}
	switch shape {
	case "ascending_east":
		return !cx.canSupportRigid(rel(pos, East))
	case "ascending_west":
		return !cx.canSupportRigid(rel(pos, West))
	case "ascending_north":
		return !cx.canSupportRigid(rel(pos, North))
	case "ascending_south":
		return !cx.canSupportRigid(rel(pos, South))
	}
	return false
}

// railUpdate4 は updateState(state, level, pos, block):RailBlock と PoweredRailBlock で違う。
func (cx *ctx) railUpdate4(s uint16, pos [3]int) {
	name := bname(s)
	switch {
	case isA(name, "PoweredRailBlock"):
		powered := prop(s, "powered") == "true"
		should := cx.hasNeighborSignal(pos) || cx.findPoweredRailSignal(pos, s, true, 0) || cx.findPoweredRailSignal(pos, s, false, 0)
		if should != powered {
			cx.setBlockAndUpdate(pos, with(s, "powered", boolStr(should)))
			cx.updateNeighborsAt(rel(pos, Down), bname(s))
			if isSlopeShape(railShape(s)) {
				cx.updateNeighborsAt(rel(pos, Up), bname(s))
			}
		}
	case isA(name, "RailBlock"):
		// block.defaultBlockState().isSignalSource() は false なので何もしない
	}
}

func (cx *ctx) findPoweredRailSignal(pos [3]int, s uint16, forward bool, depth int) bool {
	if depth >= 8 {
		return false
	}
	x, y, z := pos[0], pos[1], pos[2]
	below := true
	shape := railShape(s)
	switch shape {
	case "north_south":
		if forward {
			z++
		} else {
			z--
		}
	case "east_west":
		if forward {
			x--
		} else {
			x++
		}
	case "ascending_east":
		if forward {
			x--
		} else {
			x++
			y++
			below = false
		}
		shape = "east_west"
	case "ascending_west":
		if forward {
			x--
			y++
			below = false
		} else {
			x++
		}
		shape = "east_west"
	case "ascending_north":
		if forward {
			z++
		} else {
			z--
			y++
			below = false
		}
		shape = "north_south"
	case "ascending_south":
		if forward {
			z++
			y++
			below = false
		} else {
			z--
		}
		shape = "north_south"
	}
	if cx.isSameRailWithPower(s, [3]int{x, y, z}, forward, depth, shape) {
		return true
	}
	return below && cx.isSameRailWithPower(s, [3]int{x, y - 1, z}, forward, depth, shape)
}

func (cx *ctx) isSameRailWithPower(self uint16, pos [3]int, forward bool, depth int, shape string) bool {
	s := cx.w.at(pos)
	if bname(s) != bname(self) {
		return false
	}
	sh := railShape(s)
	if shape == "east_west" && (sh == "north_south" || sh == "ascending_north" || sh == "ascending_south") {
		return false
	}
	if shape == "north_south" && (sh == "east_west" || sh == "ascending_east" || sh == "ascending_west") {
		return false
	}
	if prop(s, "powered") != "true" {
		return false
	}
	if cx.hasNeighborSignal(pos) {
		return true
	}
	return cx.findPoweredRailSignal(pos, s, forward, depth+1)
}

// railRemoved は BaseRailBlock.affectNeighborsAfterRemoval。
func (cx *ctx) railRemoved(pos [3]int, old uint16, moved bool) {
	if moved {
		return
	}
	if isSlopeShape(railShape(old)) {
		cx.updateNeighborsAt(rel(pos, Up), bname(old))
	}
	if isStraightRail(old) {
		cx.updateNeighborsAt(pos, bname(old))
		cx.updateNeighborsAt(rel(pos, Down), bname(old))
	}
}
