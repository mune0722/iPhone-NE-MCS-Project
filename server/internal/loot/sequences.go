package loot

import rng "github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"

// Sequences はバニラの RandomSequences(ワールドごとの、名前付きの乱数列)。
// ルートテーブルは random_sequence の名前の乱数列を使い、使うたびに状態が進む。
type Sequences struct {
	Seed int64
	m    map[string]*rng.Xoroshiro
}

func NewSequences(worldSeed int64) *Sequences {
	return &Sequences{Seed: worldSeed, m: map[string]*rng.Xoroshiro{}}
}

// Get は名前の乱数列を返す(なければ作る)。作り方は RandomSequences.createSequence:
// 128bit シード = (ワールドシード → upgradeSeedTo128bitUnmixed) xor seedFromHashOf(名前) を mix。
func (s *Sequences) Get(name string) rng.Source {
	if r, ok := s.m[name]; ok {
		return r
	}
	base := rng.UpgradeSeedUnmixed(s.Seed)
	key := rng.SeedFromHashOf(name)
	r := rng.NewXoroshiro128(rng.MixStafford13(base.Lo^key.Lo), rng.MixStafford13(base.Hi^key.Hi))
	s.m[name] = r
	return r
}
