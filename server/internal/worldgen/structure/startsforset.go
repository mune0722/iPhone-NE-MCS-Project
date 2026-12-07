package structure

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"

// StartsForSet は CreateStarts と同じ抽選を、1 つの StructureSet だけについて行う(/locate structure が候補のチャンクごとに使う)。
// チャンク (cx, cz) がその組の配置のチャンクでなければ nil。
func (s *State) StartsForSet(w World, set *Set, cx, cz int32) map[string]*Start {
	if !s.IsStructureChunk(set, cx, cz) {
		return nil
	}
	out := map[string]*Start{}
	if len(set.Structs) == 1 {
		s.tryGenerate(w, set.Structs[0].Structure, cx, cz, out)
		return out
	}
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
	return out
}
