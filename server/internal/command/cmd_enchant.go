package command

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"io"
	"slices"
	"strconv"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/lang"
)

//go:embed enchantments.json.gz
var enchantmentsGz []byte

type enchDef struct {
	Max       int      `json:"max"`
	Items     []string `json:"items"`
	Exclusive []string `json:"exclusive"`
}

var (
	enchOnce sync.Once
	enchDefs map[string]enchDef
)

// enchantmentDefs はエンチャントの定義(最大レベル・付けられるアイテム・排他の組)。tools/gen_enchantments.py で作る。
func enchantmentDefs() map[string]enchDef {
	enchOnce.Do(func() {
		r, err := gzip.NewReader(bytes.NewReader(enchantmentsGz))
		if err != nil {
			return
		}
		b, _ := io.ReadAll(r)
		json.Unmarshal(b, &enchDefs)
	})
	return enchDefs
}

// Enchantable は手のアイテムにエンチャントを付けられる実体(プレイヤー)。
type Enchantable interface {
	MainHand() (item string, enchants []string, ok bool)
	Enchant(id string, level int)
}

// 呪いの色(Enchantment.getFullname は呪いを赤、ほかを灰色にする)。
func enchantFullName(id string, level int, max int) Msg {
	color := "gray"
	if id == "minecraft:binding_curse" || id == "minecraft:vanishing_curse" {
		color = "red"
	}
	ns, name, _ := cutNS(id)
	m := Msg{"translate": "enchantment." + ns + "." + name, "color": color}
	if level != 1 || max != 1 {
		m["extra"] = []any{Msg{"text": " "}, Msg{"translate": "enchantment.level." + strconv.Itoa(level)}}
	}
	return m
}

func cutNS(id string) (string, string, bool) {
	for i := 0; i < len(id); i++ {
		if id[i] == ':' {
			return id[:i], id[i+1:], true
		}
	}
	return "minecraft", id, false
}

// /enchant(EnchantCommand を javap で確認)。
func init() {
	enchant := func(c *Ctx, level int) (int, error) {
		targets, err := c.Entities("targets")
		if err != nil {
			return 0, err
		}
		id := c.Arg("enchantment").(*ResourceArg).ID
		def := enchantmentDefs()[id]
		if level > def.Max {
			return 0, fail("commands.enchant.failed.level", level, def.Max)
		}
		var t tracker
		for _, e := range targets {
			p, ok := e.(Enchantable)
			if !ok {
				if len(targets) == 1 {
					return 0, fail("commands.enchant.failed.entity", e.Name())
				}
				continue
			}
			item, have, held := p.MainHand()
			switch {
			case !held:
				if len(targets) == 1 {
					return 0, fail("commands.enchant.failed.itemless", e.Name())
				}
			case slices.Contains(def.Items, item) && compatibleEnchant(have, id):
				p.Enchant(id, level)
				t.trackBool(e, true)
			default:
				if len(targets) == 1 {
					return 0, fail("commands.enchant.failed.incompatible", itemHoverName(item))
				}
			}
		}
		name := enchantFullName(id, level, def.Max)
		return t.feedback(c,
			func(el any, _ int) Msg {
				return translate("commands.enchant.success.single", name, el.(Entity).DisplayName())
			},
			func(n, _ int) Msg { return translate("commands.enchant.success.multiple", name, n) },
			fail("commands.enchant.failed"))
	}
	register("enchant <targets> <enchantment>", func(c *Ctx) (int, error) { return enchant(c, 1) })
	register("enchant <targets> <enchantment> <level>", func(c *Ctx) (int, error) { return enchant(c, c.Int("level")) })
}

// compatibleEnchant は EnchantmentHelper.isEnchantmentCompatible(Enchantment.areCompatible: 同じもの・排他のものがあれば不可)。
func compatibleEnchant(have []string, id string) bool {
	defs := enchantmentDefs()
	for _, h := range have {
		if h == id || slices.Contains(defs[h].Exclusive, id) || slices.Contains(defs[id].Exclusive, h) {
			return false
		}
	}
	return true
}

// itemHoverName は ItemStack.getHoverName().getString() の代わり(名前をつけた物は未対応なので英語名にする)。
func itemHoverName(item string) string {
	_, n, _ := cutNS(item)
	for _, k := range []string{"item.minecraft." + n, "block.minecraft." + n} {
		if lang.Has(k) {
			return lang.Format(k, k, nil)
		}
	}
	return item
}
