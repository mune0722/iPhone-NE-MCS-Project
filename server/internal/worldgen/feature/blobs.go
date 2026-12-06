package feature

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"

func init() { featureTypes["netherrack_replace_blobs"] = parseReplaceBlobs }

// manhattanOrdered は BlockPos.withinBoxByManhattanDistance(origin, rx, ry, rz) の走査(マンハッタン距離の小さい順)。
// fn が false を返したら打ち切る。
func manhattanOrdered(o Pos, rx, ry, rz int32, fn func(Pos) bool) {
	maxDepth := rx + ry + rz
	var depth, maxX, maxY, x, y int32
	zMirror := false
	var cur Pos
	for {
		if zMirror {
			zMirror = false
			cur.Z = o.Z - (cur.Z - o.Z)
			if !fn(cur) {
				return
			}
			continue
		}
		found := false
		for !found {
			if y > maxY {
				x++
				if x > maxX {
					depth++
					if depth > maxDepth {
						return
					}
					maxX = min(rx, depth)
					x = -maxX
				}
				maxY = min(ry, depth-abs32(x))
				y = -maxY
			}
			cx, cy := x, y
			z := depth - abs32(cx) - abs32(cy)
			if z <= rz {
				zMirror = z != 0
				cur = Pos{o.X + cx, o.Y + cy, o.Z + z}
				found = true
			}
			y++
		}
		if !fn(cur) {
			return
		}
	}
}

// replaceBlobs は ReplaceBlobsFeature(玄武岩・黒石の塊でネザーラックを置き換える)。
type replaceBlobs struct {
	target  string
	replace uint16
	radius  IntProvider
}

func parseReplaceBlobs(m map[string]any) Feature {
	t := ParseState(m["target"])
	return &replaceBlobs{blockstate.States[t].Block, ParseState(m["state"]), ParseIntProvider(m["radius"])}
}

func (b *replaceBlobs) Place(reg *Region, r Random, origin Pos) bool {
	is := func(p Pos) bool { return blockstate.States[reg.State(p.X, p.Y, p.Z)].Block == b.target }
	p := origin
	p.Y = min(max(p.Y, MinY+1), MaxY)
	var target *Pos
	for p.Y > MinY+1 {
		if is(p) {
			q := p
			target = &q
			break
		}
		p.Y--
	}
	if target == nil {
		return false
	}
	rx := b.radius.Sample(r)
	ry := b.radius.Sample(r)
	rz := b.radius.Sample(r)
	maxR := max(rx, max(ry, rz))
	placed := false
	manhattanOrdered(*target, rx, ry, rz, func(q Pos) bool {
		if abs32(q.X-target.X)+abs32(q.Y-target.Y)+abs32(q.Z-target.Z) > maxR {
			return false
		}
		if is(q) {
			reg.SetBlock(q.X, q.Y, q.Z, b.replace)
			placed = true
		}
		return true
	})
	return placed
}
