package placement

// ランダムティック(BlockBehaviour.randomTick)の移植。どのブロックが対象か(isRandomlyTicking)は呼び出し側が決める。
// 乱数は LevelState.Rand(バニラの RandomSource とは列が違うので、乱数を使うブロックはバニラと同じ結果にはならない)。

// RandomTick は pos のブロックの randomTick。そのブロックがランダムティックを受けないなら何もしない。
func (o *Ops) RandomTick(pos [3]int) {
	s := o.cx.w.at(pos)
	if !st(s).RandomTick {
		return
	}
	o.cx.randomTick(pos, s)
}

func (cx *ctx) randomTick(pos [3]int, s uint16) {
	name := bname(s)
	switch {
	case isA(name, "LeavesBlock"):
		// LeavesBlock.randomTick:枯れる葉(persistent でなく distance == 7)はドロップして消える
		if prop(s, "persistent") == "false" && prop(s, "distance") == "7" {
			cx.broken = append(cx.broken, Broken{pos, s})
			cx.removeBlock(pos, false)
		}
	case isA(name, "SugarCaneBlock"):
		// SugarCaneBlock.randomTick:上が空気で、高さ 3 未満なら成長(age 15 で 1 つ伸びる)
		above := rel(pos, Up)
		if !isAir(cx.w.at(above)) {
			return
		}
		h := 1
		for p := pos; ; h++ {
			p = rel(p, Down)
			if bname(cx.w.at(p)) != name {
				break
			}
		}
		if h >= 3 {
			return
		}
		if age := atoi(prop(s, "age")); age == 15 {
			cx.setBlockAndUpdate(above, s0(name))
			cx.setBlock(pos, with(s, "age", "0"), 260, maxRecursion)
		} else {
			cx.setBlock(pos, with(s, "age", itoa(age+1)), 260, maxRecursion)
		}
	}
}

// s0 はブロックの既定の状態。
func s0(name string) uint16 { s, _ := defaultOf(name); return s }
