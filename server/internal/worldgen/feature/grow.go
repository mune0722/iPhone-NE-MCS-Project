package feature

import "fmt"

// Change は PlaceConfigured が書き換えた 1 ブロック。
type Change struct {
	X, Y, Z int32
	State   uint16
}

// PlaceConfigured は configured feature(名前)を origin に置く(Feature.place(level, generator, random, pos))。
// src は生きているワールドの読み出し口で、origin のあるチャンクの周り 3×3 を Region として取り込み、
// 置いたあと元の状態との差を返す(適用は呼び出し側)。置けなければ ok=false。
func PlaceConfigured(src Source, name string, rng Random, origin Pos) (changes []Change, ok bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			if u, isU := r.(ErrUnsupported); isU {
				err = u
				return
			}
			panic(r)
		}
	}()
	pfMu.Lock()
	var f Feature
	func() {
		defer pfMu.Unlock()
		f = loadConfigured(name)
	}()
	if f == nil {
		return nil, false, fmt.Errorf("feature: %s を読めない", name)
	}
	w := NewWorld(src)
	cx, cz := origin.X>>4, origin.Z>>4
	reg := w.Region(cx, cz)
	var before [3][3][]uint16
	for dx := 0; dx < 3; dx++ {
		for dz := 0; dz < 3; dz++ {
			before[dx][dz] = append([]uint16(nil), reg.local[dx][dz].States...)
		}
	}
	ok = f.Place(reg, rng, origin)
	for dx := 0; dx < 3; dx++ {
		for dz := 0; dz < 3; dz++ {
			c := reg.local[dx][dz]
			for i, s := range c.States {
				if s != before[dx][dz][i] {
					y := int32(i>>8) + MinY
					changes = append(changes, Change{c.CX*16 + int32(i&15), y, c.CZ*16 + int32(i>>4&15), s})
				}
			}
		}
	}
	return changes, ok, nil
}
