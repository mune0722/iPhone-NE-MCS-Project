package command

// /fillbiome(FillBiomeCommand の quantize / fill / makeResolver を javap で確認)。
// QuartPos.fromBlock → toBlock で 4 ブロックごとに丸め、箱の体積は max_block_modifications と比べる。

// BiomeFiller は fillbiome を実行できる世界。
type BiomeFiller interface {
	// FillBiome は箱(丸め済みの角)の中で filter に合うバイオームを biome に書き換え、変えた区画の数を返す。
	// 読み込まれていないチャンクがあれば unloaded=true。
	FillBiome(x0, y0, z0, x1, y1, z1 int, biome string, filter func(string) bool) (count int, unloaded bool)
}

func init() {
	run := func(c *Ctx, filter func(string) bool) (int, error) {
		q := func(v int) int { return (v >> 2) << 2 }
		f, t := c.BlockPos("from"), c.BlockPos("to")
		// BlockPosArgument.getLoadedBlockPos(from、to の順): 読み込みと高さの範囲を先に見る。
		for _, p := range [][3]int{f, t} {
			if !c.Src.Env.World().Loaded(p[0], p[2]) {
				return 0, fail("argument.pos.unloaded")
			}
			if !c.Src.Env.World().InWorld(p[0], p[1], p[2]) {
				return 0, fail("argument.pos.outofworld")
			}
		}
		var lo, hi [3]int
		for i := 0; i < 3; i++ {
			a, b := q(f[i]), q(t[i])
			lo[i], hi[i] = min(a, b), max(a, b)
		}
		vol := int64(hi[0]-lo[0]+1) * int64(hi[1]-lo[1]+1) * int64(hi[2]-lo[2]+1)
		limit := c.Src.Env.Rules().Int("minecraft:max_block_modifications")
		if vol > int64(limit) {
			return 0, fail("commands.fillbiome.toobig", int32(limit), vol)
		}
		fb, ok := c.Src.Env.World().(BiomeFiller)
		if !ok {
			c.Src.Env.Unimplemented("fillbiome")
			return 0, fail("command.failed")
		}
		arg := c.Arg("biome").(*ResourceArg)
		n, unloaded := fb.FillBiome(lo[0], lo[1], lo[2], hi[0], hi[1], hi[2], arg.ID, filter)
		if unloaded {
			return 0, fail("argument.pos.unloaded")
		}
		if n == 0 {
			return 0, fail("commands.fillbiome.no_changes")
		}
		c.Src.SendSuccess(translate("commands.fillbiome.success.count", int32(n),
			int32(lo[0]), int32(lo[1]), int32(lo[2]), int32(hi[0]), int32(hi[1]), int32(hi[2])), true)
		return n, nil
	}
	register("fillbiome <from> <to> <biome>", func(c *Ctx) (int, error) { return run(c, nil) })
	register("fillbiome <from> <to> <biome> replace <filter>", func(c *Ctx) (int, error) {
		arg := c.Arg("filter").(*ResourceArg)
		match := func(b string) bool { return b == arg.ID }
		if arg.Tag {
			set := map[string]bool{}
			for _, b := range biomeTagMembers(arg.ID) {
				set[b] = true
			}
			match = func(b string) bool { return set[b] }
		}
		return run(c, match)
	})
}
