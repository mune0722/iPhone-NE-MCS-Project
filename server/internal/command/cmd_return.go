package command

// /return(ReturnCommand の ReturnValueCustomExecutor / ReturnFailCustomExecutor を javap で確認)。
// 関数がないので、フレームは 1 回の実行全体(Frame.returnSuccess は関数の外では何もせず、discard で残りの実行を捨てる)。
// return run <command> は dispatch.go の runChain(ReturnFromCommandCustomModifier + ChainModifiers.isReturn)。
func init() {
	register("return <value>", func(c *Ctx) (int, error) {
		v := c.Int("value")
		if c.Src.Callback != nil {
			c.Src.Callback(true, v)
		}
		c.handled = true
		frameDiscarded = true
		return v, nil
	})
	register("return fail", func(c *Ctx) (int, error) {
		if c.Src.Callback != nil {
			c.Src.Callback(false, 0)
		}
		c.handled = true
		frameDiscarded = true
		return 0, nil
	})
}
