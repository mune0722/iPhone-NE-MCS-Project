package command

import "strings"

// /datapack list|enable|disable(DataPackCommand)。ワールドのデータパックは組み込みのみ。
// 有効は vanilla だけで、機能フラグ付きの 3 つ(利用可能だが有効にできない)は
// ワールドのフラグが無いので利用可能一覧に出ず、有効化は no_flags で失敗する。

type dataPack struct {
	id      string
	feature string // 必要な機能フラグ(なしは "")
}

var dataPacks = []dataPack{
	{"vanilla", ""},
	{"minecart_improvements", "minecraft:minecart_improvements"},
	{"redstone_experiments", "minecraft:redstone_experiments"},
	{"trade_rebalance", "minecraft:trade_rebalance"},
}

func findPack(id string) *dataPack {
	for i := range dataPacks {
		if dataPacks[i].id == id {
			return &dataPacks[i]
		}
	}
	return nil
}

// packChatLink は Pack.getChatLink(enabled)。
func packChatLink(p *dataPack, enabled bool) Msg {
	src := "pack.source.builtin"
	if p.feature != "" {
		src = "pack.source.feature"
	}
	color := "red"
	if enabled {
		color = "green"
	}
	insertion := p.id
	if strings.ContainsAny(p.id, " \"'") {
		insertion = "\"" + p.id + "\""
	}
	return Msg{
		"text":  "[",
		"color": color,
		"extra": []any{translate("pack.nameAndSource", p.id, translate(src)), text("]")},
		"hover_event": Msg{"action": "show_text", "value": Msg{"text": "", "extra": []any{
			translate("dataPack." + p.id + ".name"), text("\n"), translate("dataPack." + p.id + ".description")}}},
		"insertion": insertion,
	}
}

func init() {
	listEnabled := func(c *Ctx) int {
		c.Src.SendSuccess(translate("commands.datapack.list.enabled.success", 1, packChatLink(&dataPacks[0], true)), false)
		return 1
	}
	listAvailable := func(c *Ctx) int {
		c.Src.SendSuccess(translate("commands.datapack.list.available.none"), false)
		return 0
	}
	register("datapack list", func(c *Ctx) (int, error) { return listEnabled(c) + listAvailable(c), nil })
	register("datapack list enabled", func(c *Ctx) (int, error) { return listEnabled(c), nil })
	register("datapack list available", func(c *Ctx) (int, error) { return listAvailable(c), nil })

	pack := func(c *Ctx, enabling bool) (*dataPack, error) {
		name, _ := c.Arg("name").(string)
		p := findPack(name)
		if p == nil {
			return nil, fail("commands.datapack.unknown", text(name))
		}
		selected := p.id == "vanilla"
		if selected && enabling {
			return nil, fail("commands.datapack.enable.failed", text(name))
		}
		if !selected && !enabling {
			return nil, fail("commands.datapack.disable.failed", text(name))
		}
		if !enabling && p.feature != "" {
			return nil, fail("commands.datapack.disable.failed.feature", text(name))
		}
		if p.feature != "" {
			return nil, fail("commands.datapack.enable.failed.no_flags", text(name), text(p.feature))
		}
		return p, nil
	}
	enable := func(c *Ctx) (int, error) {
		p, err := pack(c, true)
		if err != nil {
			return 0, err
		}
		c.Src.SendSuccess(translate("commands.datapack.modify.enable", packChatLink(p, true)), true)
		return 1, nil
	}
	for _, suf := range []string{"", " first", " last", " before <existing>", " after <existing>"} {
		register("datapack enable <name>"+suf, enable)
	}
	register("datapack disable <name>", func(c *Ctx) (int, error) {
		p, err := pack(c, false)
		if err != nil {
			return 0, err
		}
		c.Src.SendSuccess(translate("commands.datapack.modify.disable", packChatLink(p, false)), true)
		return 0, nil
	})
}
