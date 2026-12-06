package command

import (
	"encoding/binary"
	"strconv"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// チャットの種類(disguised_chat で送る値)。バニラ 26.3 が送っていた値をそのまま使う。
const (
	ChatEmote int32 = 2 // /me
	ChatSay   int32 = 5 // /say
)

func init() {
	register("say <message>", func(c *Ctx) (int, error) {
		m, err := c.Arg("message").(*MessageArg).Resolve(c.Src, c.Src.Perm >= 2)
		if err != nil {
			return 0, err
		}
		c.Src.Env.Disguised(m, ChatSay, c.Src.DisplayName())
		return 1, nil
	})
	register("me <action>", func(c *Ctx) (int, error) {
		m, err := c.Arg("action").(*MessageArg).Resolve(c.Src, c.Src.Perm >= 2)
		if err != nil {
			return 0, err
		}
		c.Src.Env.Disguised(m, ChatEmote, c.Src.DisplayName())
		return 1, nil
	})
	register("seed", func(c *Ctx) (int, error) {
		c.Src.SendSuccess(seedMsg(c.Src.Env.Seed()), false)
		return int(c.Src.Env.Seed()), nil
	})
	register("list", func(c *Ctx) (int, error) { return listPlayers(c, false), nil })
	register("list uuids", func(c *Ctx) (int, error) { return listPlayers(c, true), nil })
}

func seedMsg(seed int64) Msg {
	s := strconv.FormatInt(seed, 10)
	return translate("commands.seed.success", Msg{"translate": "chat.square_brackets", "with": []any{
		Msg{
			"text":        s,
			"color":       "green",
			"insertion":   s,
			"click_event": Msg{"action": "copy_to_clipboard", "value": s},
			"hover_event": Msg{"action": "show_text", "value": Msg{"translate": "chat.copy.click"}},
		},
	}})
}

func listPlayers(c *Ctx, uuids bool) int {
	ps := c.Src.Env.Players()
	var names []any
	for i, p := range ps {
		if i > 0 {
			names = append(names, colored(", ", "gray"))
		}
		if uuids {
			names = append(names, translate("commands.list.nameAndId", text(p.Name()), text(uuidString(p.UUID()))))
		} else {
			names = append(names, p.DisplayName())
		}
	}
	c.Src.SendSuccess(translate("commands.list.players", len(ps), c.Src.Env.MaxPlayers(),
		Msg{"text": "", "extra": names}), false)
	return len(ps)
}

// --- 実体の名前など共通 ---

// itemNames は番号から名前(minecraft: なし)。
var itemNames = func() map[int32]string {
	m := map[int32]string{}
	for n, v := range vanilla.Registries["minecraft:item"] {
		m[v] = strings.TrimPrefix(n, "minecraft:")
	}
	return m
}()

func itemName(id int32) string { return itemNames[id] }

// itemComp はアイテム名(ブロックなら block.、それ以外は item.)。[ ] で囲んでホバーで表示する。
func itemComp(id int32) Msg {
	name := itemName(id)
	key := "item.minecraft." + name
	if _, ok := vanilla.Registries["minecraft:block"]["minecraft:"+name]; ok {
		key = "block.minecraft." + name
	}
	return Msg{"translate": "chat.square_brackets", "color": "white",
		"hover_event": Msg{"action": "show_item", "id": "minecraft:" + name},
		"with":        []any{Msg{"text": "", "extra": []any{Msg{"translate": key}}}}}
}

// maxStack は最大スタック数(表にないものは 64)。
func maxStack(id int32) int32 {
	if v, ok := stackExceptions[itemName(id)]; ok {
		return v
	}
	return 64
}

// MaxStack はアイテム番号の最大スタック数(バニラの max_stack_size。表にないものは 64)。
func MaxStack(id int32) int32 { return maxStack(id) }

// ベンチ用: UUID の 4 つの int
func uuidInts(u [16]byte) []int32 {
	var ints []int32
	for i := 0; i < 16; i += 4 {
		ints = append(ints, int32(binary.BigEndian.Uint32(u[i:])))
	}
	return ints
}
