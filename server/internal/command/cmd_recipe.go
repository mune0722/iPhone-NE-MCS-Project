package command

// /recipe give|take <targets> (*|<recipe>)(RecipeCommand)。

// RecipeBook はレシピブックを持つプレイヤー。
type RecipeBook interface {
	RecipeIDs() []string
	RecipeExists(id string) bool
	GiveRecipes(ids []string) int
	TakeRecipes(ids []string) int
}

func init() {
	for _, act := range []string{"give", "take"} {
		act := act
		give := act == "give"
		prefix := "commands.recipe." + act
		run := func(c *Ctx, all bool) (int, error) {
			ps, err := c.Players("targets")
			if err != nil {
				return 0, err
			}
			var ids []string
			if !all {
				ra, _ := c.Arg("recipe").(*ResourceArg)
				id := ""
				if ra != nil {
					id = ra.ID
				}
				for _, p := range ps {
					if rb, ok := p.(RecipeBook); ok {
						if !rb.RecipeExists(id) {
							return 0, fail("recipe.notFound", text(id))
						}
						break
					}
				}
				ids = []string{id}
			}
			total := 0
			for _, p := range ps {
				rb, ok := p.(RecipeBook)
				if !ok {
					continue
				}
				l := ids
				if all {
					l = rb.RecipeIDs()
					ids = l
				}
				if give {
					total += rb.GiveRecipes(l)
				} else {
					total += rb.TakeRecipes(l)
				}
			}
			if total == 0 {
				return 0, fail(prefix + ".failed")
			}
			if len(ps) == 1 {
				c.Src.SendSuccess(translate(prefix+".success.single", len(ids), ps[0].DisplayName()), true)
			} else {
				c.Src.SendSuccess(translate(prefix+".success.multiple", len(ids), len(ps)), true)
			}
			return total, nil
		}
		register("recipe "+act+" <targets> *", func(c *Ctx) (int, error) { return run(c, true) })
		register("recipe "+act+" <targets> <recipe>", func(c *Ctx) (int, error) { return run(c, false) })
	}
}
