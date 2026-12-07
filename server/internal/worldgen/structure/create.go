package structure

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"

// Supported は構造物の生成(findGenerationPoint)を実装済みか。
func (s *Structure) Supported() bool { return s.Jigsaw != nil && s.Jigsaw.StartJigsaw == "" }

// CreateStarts は ChunkGenerator.createStructures(STRUCTURE_STARTS の段階)。新しいチャンク (cx, cz) に作られる
// StructureStart を、構造物名 → Start で返す。StructureSet はレジストリ順(名前の昇順)に見る。
// 未実装の構造物を引いた場合は、その構造物は作られなかったものとして扱う(Supported を参照)。
func (s *State) CreateStarts(w World, cx, cz int32) map[string]*Start {
	out := map[string]*Start{}
	for _, set := range Sets() {
		if !setSupported(set) || !s.IsStructureChunk(set, cx, cz) {
			continue
		}
		// 同じ組に有効な開始が既にあれば何もしない(新しいチャンクなので、この呼び出しの中で作ったものだけが対象)
		have := false
		for _, e := range set.Structs {
			if out[e.Structure] != nil {
				have = true
			}
		}
		if have {
			continue
		}
		if len(set.Structs) == 1 {
			s.tryGenerate(w, set.Structs[0].Structure, cx, cz, out)
			continue
		}
		// 重み付き抽選(WorldgenRandom.setLargeFeatureSeed(seed, cx, cz) の乱数、失敗したら除いて引き直す)
		r := rng.NewLegacy(0)
		setLargeFeatureSeed(r, s.Seed, cx, cz)
		list := append([]Entry(nil), set.Structs...)
		total := 0
		for _, e := range list {
			total += e.Weight
		}
		for len(list) > 0 {
			v := int(r.NextIntN(int32(total)))
			i := 0
			for _, e := range list {
				v -= e.Weight
				if v < 0 {
					break
				}
				i++
			}
			if s.tryGenerate(w, list[i].Structure, cx, cz, out) {
				break
			}
			total -= list[i].Weight
			list = append(list[:i], list[i+1:]...)
		}
	}
	return out
}

func (s *State) tryGenerate(w World, name string, cx, cz int32, out map[string]*Start) (ok bool) {
	// 未対応の仕様(pool_aliases など)に当たって panic しても、サーバーを落とさず「生成しなかった」ことにする
	defer func() {
		if r := recover(); r != nil {
			ok = false
		}
	}()
	st, err := GetStructure(name)
	if err != nil || !st.Supported() {
		return false
	}
	start := st.Generate(w, s.Seed, cx, cz)
	if start == nil {
		return false
	}
	out[name] = start
	return true
}

// setSupported は組の中に実装済みの構造物が 1 つでもあるか(なければ何も作れないので判定を省く)。
func setSupported(set *Set) bool {
	for _, e := range set.Structs {
		if st, err := GetStructure(e.Structure); err == nil && st.Supported() {
			return true
		}
	}
	return false
}
