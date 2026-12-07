package structure

// Supported は構造物の生成(findGenerationPoint)を実装済みか。
func (s *Structure) Supported() bool {
	return (s.Jigsaw != nil && s.Jigsaw.StartJigsaw == "") || s.Type == "mineshaft" || singlePieces[s.Type] != nil
}

// CreateStarts は ChunkGenerator.createStructures(STRUCTURE_STARTS の段階)。新しいチャンク (cx, cz) に作られる
// StructureStart を、構造物名 → Start で返す。StructureSet はレジストリ順(名前の昇順)に見る。
// 未実装の構造物を引いた場合は、その構造物は作られなかったものとして扱う(Supported を参照)。
func (s *State) CreateStarts(w World, cx, cz int32) map[string]*Start {
	out := map[string]*Start{}
	for _, set := range Sets() {
		if !setSupported(set) {
			continue
		}
		for name, st := range s.StartsForSet(w, set, cx, cz) {
			out[name] = st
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
