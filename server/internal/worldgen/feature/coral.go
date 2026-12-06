package feature

func init() {
	featureTypes["coral_tree"] = func(m map[string]any) Feature { return coralTree{loadPlacedRef(m["feature"])} }
	featureTypes["coral_claw"] = func(m map[string]any) Feature { return coralClaw{loadPlacedRef(m["feature"])} }
}

// shuffleDirs は Util.shuffle(list, random)(後ろから入れ替える)。
func shuffleDirs(l []int, r Random) {
	for i := len(l); i > 1; i-- {
		j := int(r.NextIntN(int32(i)))
		l[i-1], l[j] = l[j], l[i-1]
	}
}

// coralTree は CoralTreeFeature(枝サンゴの木)。
type coralTree struct{ pf *PlacedFeature }

func (c coralTree) Place(reg *Region, r Random, origin Pos) bool {
	pos := origin
	h := r.NextIntN(3) + 1
	for i := int32(0); i < h; i++ {
		if !placeNested(reg, c.pf, r, pos) {
			return true
		}
		pos = pos.Above(1)
	}
	top := pos
	n := int(r.NextIntN(3) + 2)
	dirs := append([]int(nil), horizontalDirs[:]...)
	shuffleDirs(dirs, r)
	for _, d := range dirs[:n] {
		pos = top.Rel(d)
		length := r.NextIntN(5) + 2
		k := 0
		for j := int32(0); j < length; j++ {
			if !placeNested(reg, c.pf, r, pos) {
				break
			}
			k++
			pos = pos.Above(1)
			if j == 0 || (k >= 2 && r.NextFloat() < 0.25) {
				pos = pos.Rel(d)
				k = 0
			}
		}
	}
	return true
}

// coralClaw は CoralClawFeature(かぎ爪の形のサンゴ)。
type coralClaw struct{ pf *PlacedFeature }

func (c coralClaw) Place(reg *Region, r Random, origin Pos) bool {
	if !placeNested(reg, c.pf, r, origin) {
		return false
	}
	d0 := horizontalDirs[r.NextIntN(4)]
	n := int(r.NextIntN(2) + 2)
	dirs := []int{d0, clockWise(d0), counterClockWise(d0)}
	shuffleDirs(dirs, r)
	for _, d := range dirs[:n] {
		pos := origin
		l1 := r.NextIntN(2) + 1
		pos = pos.Rel(d)
		var d2 int
		var l2 int32
		if d == d0 {
			d2 = d0
			l2 = r.NextIntN(3) + 2
		} else {
			pos = pos.Above(1)
			pair := [2]int{d, dirUp}
			d2 = pair[r.NextIntN(2)]
			l2 = r.NextIntN(3) + 3
		}
		for i := int32(0); i < l1; i++ {
			if !placeNested(reg, c.pf, r, pos) {
				break
			}
			pos = pos.Rel(d2)
		}
		pos = pos.Rel(opposite(d2)).Above(1)
		for i := int32(0); i < l2; i++ {
			pos = pos.Rel(d0)
			if !placeNested(reg, c.pf, r, pos) {
				break
			}
			if r.NextFloat() < 0.25 {
				pos = pos.Above(1)
			}
		}
	}
	return true
}
