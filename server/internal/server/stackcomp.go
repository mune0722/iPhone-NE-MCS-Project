package server

import (
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/lang"
)

// stack の部品を名前で読み書きする補助(damage・enchantments・charged_projectiles 以外は comp の NBT にある)。

func (st stack) getComp(name string) (any, bool) {
	if st.comp == "" {
		return nil, false
	}
	v, ok := decodeComp(st.comp)[name]
	return v, ok
}

func (st *stack) setComp(name string, v any) {
	// 既定の値と同じなら部品の差分にしない(ItemStack.set の PatchedDataComponentMap)
	if n, ok := v.(int32); ok && n == 0 && name == "minecraft:repair_cost" {
		st.delComp(name)
		return
	}
	if m, ok := v.(map[string]any); ok && len(m) == 0 && name == "minecraft:stored_enchantments" && st.isBook() {
		st.delComp(name)
		return
	}
	c := decodeComp(st.comp)
	c[name] = v
	st.comp = encodeComp(c)
}

func (st *stack) delComp(name string) {
	if st.comp == "" {
		return
	}
	c := decodeComp(st.comp)
	delete(c, name)
	st.comp = encodeComp(c)
}

func (st stack) hasComp(name string) bool { _, ok := st.getComp(name); return ok }

func (st stack) compInt(name string, def int32) int32 {
	if v, ok := st.getComp(name); ok {
		if n, ok := numI32(v); ok {
			return n
		}
	}
	return def
}

func (st stack) itemName() string { return item.Name(st.id) }

func (st stack) isBook() bool { return st.itemName() == "minecraft:enchanted_book" }

// maxDamage は ItemStack.getMaxDamage(minecraft:max_damage の上書きがあればそれ)。
func (st stack) maxDamage() int32 {
	if st.hasComp("minecraft:max_damage") {
		return st.compInt("minecraft:max_damage", 0)
	}
	return item.MaxDamage(st.id)
}

// isDamageable は ItemStack.isDamageableItem(max_damage があって unbreakable でない)。
func (st stack) isDamageable() bool {
	return st.maxDamage() > 0 && !st.hasComp("minecraft:unbreakable")
}

// setDamage は ItemStack.setDamageValue(0..max に収める)。
func (st *stack) setDamage(v int32) { st.dmg = min(max(v, 0), st.maxDamage()) }

// craftEnchants は EnchantmentHelper.getEnchantmentsForCrafting(本は stored_enchantments)。名前の昇順。
func (st stack) craftEnchants() []enchEntry {
	if !st.isBook() {
		return parseEnch(st.ench)
	}
	v, _ := st.getComp("minecraft:stored_enchantments")
	m, _ := v.(map[string]any)
	var l []enchEntry
	for k, x := range m {
		if lv, ok := numI32(x); ok {
			l = append(l, enchEntry{k, lv})
		}
	}
	parts := formatEnch(l)
	return parseEnch(parts)
}

// setCraftEnchants は EnchantmentHelper.setEnchantments。
func (st *stack) setCraftEnchants(l []enchEntry) {
	if !st.isBook() {
		st.ench = formatEnch(l)
		return
	}
	m := map[string]any{}
	for _, e := range l {
		if e.level > 0 {
			m[e.id] = e.level
		}
	}
	st.setComp("minecraft:stored_enchantments", m)
}

// isValidRepairItem は ItemStack.isValidRepairItem。
func (st stack) isValidRepairItem(m stack) bool {
	return item.IsValidRepairItem(st.itemName(), m.itemName())
}

// componentPlain は Component.getString(文字列・{text,extra}・translate の簡易版)。
func componentPlain(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []any:
		var sb strings.Builder
		for _, e := range x {
			sb.WriteString(componentPlain(e))
		}
		return sb.String()
	case map[string]any:
		var sb strings.Builder
		if t, ok := x["text"]; ok {
			sb.WriteString(componentPlain(t))
		} else if k, ok := x["translate"].(string); ok {
			fb, _ := x["fallback"].(string)
			var args []string
			if a, ok := x["with"].([]any); ok {
				for _, e := range a {
					args = append(args, componentPlain(e))
				}
			}
			sb.WriteString(lang.Format(k, fb, args))
		}
		if e, ok := x["extra"]; ok {
			sb.WriteString(componentPlain(e))
		}
		return sb.String()
	}
	return ""
}

// hoverName は ItemStack.getHoverName(custom_name があればそれ、なければ item_name)。
func (st stack) hoverName() string {
	if v, ok := st.getComp("minecraft:custom_name"); ok {
		return componentPlain(v)
	}
	if v, ok := st.getComp("minecraft:item_name"); ok {
		return componentPlain(v)
	}
	n := strings.TrimPrefix(st.itemName(), "minecraft:")
	for _, k := range []string{"item.minecraft." + n, "block.minecraft." + n} {
		if lang.Has(k) {
			return lang.Format(k, "", nil)
		}
	}
	return n
}
