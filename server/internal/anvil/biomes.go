package anvil

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
)

var biomeNames map[uint16]string

func biomeName(id uint16) string {
	if biomeNames == nil {
		biomeNames = map[uint16]string{}
		for n, v := range registry.Entries["minecraft:worldgen/biome"] {
			biomeNames[uint16(v)] = n
		}
	}
	if n, ok := biomeNames[id]; ok {
		return n
	}
	return "minecraft:plains"
}

func ceilLog2(n int) int {
	b := 0
	for (1 << b) < n {
		b++
	}
	return b
}

// biomesNBT は区画のバイオーム(4×4×4)を保存形式にする。b が nil なら def だけのパレット。
func biomesNBT(b *[64]uint16, def string) map[string]any {
	if b == nil {
		return map[string]any{"palette": []any{def}}
	}
	index := map[uint16]int{}
	var pal []any
	for _, v := range b {
		if _, ok := index[v]; !ok {
			index[v] = len(pal)
			pal = append(pal, biomeName(v))
		}
	}
	if len(pal) == 1 {
		return map[string]any{"palette": pal}
	}
	bits := ceilLog2(len(pal))
	per := 64 / bits
	data := make([]int64, (64+per-1)/per)
	for i, v := range b {
		data[i/per] |= int64(uint64(index[v]) << uint((i%per)*bits))
	}
	return map[string]any{"palette": pal, "data": data}
}

// readBiomes は保存形式のバイオームを読む。読めなければ nil。
func readBiomes(v any) *[64]uint16 {
	m, _ := v.(map[string]any)
	pl, _ := m["palette"].([]any)
	if len(pl) == 0 {
		return nil
	}
	pal := make([]uint16, len(pl))
	for i, p := range pl {
		name, _ := p.(string)
		if name == "" {
			if pm, ok := p.(map[string]any); ok {
				name, _ = pm[""].(string)
			}
		}
		pal[i] = uint16(registry.BiomeID(name))
	}
	out := &[64]uint16{}
	if len(pal) == 1 {
		for i := range out {
			out[i] = pal[0]
		}
		return out
	}
	data, _ := m["data"].([]int64)
	if len(data) == 0 {
		return nil
	}
	// 長さから 1 要素のビット数を決める(ceillog2 が基本だが、長さに合うものを探す)
	bits := ceilLog2(len(pal))
	for b := bits; b <= 16; b++ {
		per := 64 / b
		if (64+per-1)/per == len(data) {
			bits = b
			break
		}
	}
	per := 64 / bits
	for i := range out {
		idx := (uint64(data[i/per]) >> uint((i%per)*bits)) & (1<<bits - 1)
		if int(idx) < len(pal) {
			out[i] = pal[idx]
		}
	}
	return out
}
