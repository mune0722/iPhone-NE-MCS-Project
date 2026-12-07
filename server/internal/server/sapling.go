package server

import (
	"math/rand/v2"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/placement"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
)

// 苗木の成長(TreeGrower.growTree)。木そのものは worldgen/feature の地物(Region 上)で作り、差分を世界に反映する。

type weighted struct {
	key string
	w   int
}

// treeGrower は TreeGrower(trees・megaTrees・flowerTrees)。
type treeGrower struct{ trees, mega, flowers []weighted }

var treeGrowers = map[string]treeGrower{
	"oak":      {[]weighted{{"oak", 9}, {"fancy_oak", 1}}, nil, []weighted{{"oak_bees_005", 9}, {"fancy_oak_bees_005", 1}}},
	"spruce":   {[]weighted{{"spruce", 1}}, []weighted{{"mega_spruce", 1}, {"mega_pine", 1}}, nil},
	"mangrove": {[]weighted{{"mangrove", 15}, {"tall_mangrove", 85}}, nil, nil},
	"birch":    {[]weighted{{"birch", 1}}, nil, []weighted{{"birch_bees_005", 1}}},
	"jungle":   {[]weighted{{"jungle_tree_no_vine", 1}}, []weighted{{"mega_jungle_tree", 1}}, nil},
	"acacia":   {[]weighted{{"acacia", 1}}, nil, nil},
	"cherry":   {[]weighted{{"cherry", 1}}, nil, []weighted{{"cherry_bees_005", 1}}},
	"dark_oak": {nil, []weighted{{"dark_oak", 1}}, nil},
	"pale_oak": {nil, []weighted{{"pale_oak_bonemeal", 1}}, nil},
	"poplar":   {[]weighted{{"red_poplar", 1}, {"orange_poplar", 1}, {"yellow_poplar", 1}}, nil, nil},
}

// growerOf は苗木のブロックの TreeGrower(Blocks の登録どおり)。
func growerOf(block string) (treeGrower, bool) {
	switch block {
	case "oak_sapling":
		return treeGrowers["oak"], true
	case "mangrove_propagule":
		return treeGrowers["mangrove"], true
	}
	if len(block) > 8 && block[len(block)-8:] == "_sapling" {
		g, ok := treeGrowers[block[:len(block)-8]]
		return g, ok
	}
	return treeGrower{}, false
}

// pick は WeightedList.getRandom(空なら ""。重みの合計で nextInt)。
func pick(l []weighted) string {
	if len(l) == 0 {
		return ""
	}
	t := 0
	for _, e := range l {
		t += e.w
	}
	n := rand.IntN(t)
	for _, e := range l {
		n -= e.w
		if n < 0 {
			return e.key
		}
	}
	return l[len(l)-1].key
}

// liveSource は生きているワールドを feature.Source として見せる(地物の Region の入口)。
type liveSource struct{ s *Server }

func (l liveSource) Seed() int64 { return l.s.level.Seed }

func (l liveSource) Terrain(cx, cz int32) []uint16 {
	out := make([]uint16, feature.Height*256)
	for y := 0; y < feature.Height; y++ {
		for z := 0; z < 16; z++ {
			for x := 0; x < 16; x++ {
				out[y*256+z*16+x] = l.s.level.Get(int(cx)*16+x, y+feature.MinY, int(cz)*16+z)
			}
		}
	}
	return out
}

func (l liveSource) Biomes(cx, cz int32) [feature.Sections][64]string {
	var out [feature.Sections][64]string
	for sy := 0; sy < feature.Sections; sy++ {
		for qy := 0; qy < 4; qy++ {
			for qz := 0; qz < 4; qz++ {
				for qx := 0; qx < 4; qx++ {
					out[sy][qy<<4|qz<<2|qx] = l.s.level.BiomeNameAt(int(cx)*16+qx*4, feature.MinY+sy*16+qy*4, int(cz)*16+qz*4)
				}
			}
		}
	}
	return out
}

func (l liveSource) NoiseBiome(qx, qy, qz int32) string {
	return l.s.level.BiomeNameAt(int(qx)*4, int(qy)*4, int(qz)*4)
}

// growTree は TreeGrower.growTree(level, generator, pos, state, random)。
func (s *Server) growTree(x, y, z int, state uint16) {
	block := placement.BlockName(state)
	g, ok := growerOf(block)
	if !ok {
		return
	}
	rng := feature.NewWGRandom(rand.Int64())
	// 2×2 の大木(mega があり、同じ苗木が 2×2 に並んでいるとき)
	if key := pick(g.mega); key != "" {
		for i := 0; i >= -1; i-- {
			for j := 0; j >= -1; j-- {
				cells := [4][3]int{{x + i, y, z + j}, {x + i + 1, y, z + j}, {x + i, y, z + j + 1}, {x + i + 1, y, z + j + 1}}
				all := true
				for _, c := range cells {
					if placement.BlockName(s.level.Get(c[0], c[1], c[2])) != block {
						all = false
					}
				}
				if !all {
					continue
				}
				saved := [4]uint16{}
				for k, c := range cells {
					saved[k] = s.level.Get(c[0], c[1], c[2])
				}
				s.setSaplingsAway(cells[:])
				if s.placeTree(key, rng, x+i, y, z+j) {
					return
				}
				for k, c := range cells { // resetSaplings(flags 260)
					s.applyTreeChanges([]feature.Change{{X: int32(c[0]), Y: int32(c[1]), Z: int32(c[2]), State: saved[k]}})
				}
				return
			}
		}
	}
	hasFlowers := false
	for dx := -2; dx <= 2 && !hasFlowers; dx++ {
		for dy := -1; dy <= 1 && !hasFlowers; dy++ {
			for dz := -2; dz <= 2; dz++ {
				if placement.BlockInTag("flowers", s.level.Get(x+dx, y+dy, z+dz)) {
					hasFlowers = true
					break
				}
			}
		}
	}
	var key string
	if hasFlowers && len(g.flowers) > 0 {
		key = pick(g.flowers)
	} else {
		key = pick(g.trees)
	}
	if key == "" {
		return
	}
	s.setSaplingsAway([][3]int{{x, y, z}})
	if !s.placeTree(key, rng, x, y, z) {
		s.applyTreeChanges([]feature.Change{{X: int32(x), Y: int32(y), Z: int32(z), State: state}})
	}
}

// setSaplingsAway は removeSapling(その位置の流体の古い形のブロックにする。苗木は流体を持たないので空気)。
func (s *Server) setSaplingsAway(cells [][3]int) {
	var ch []feature.Change
	for _, c := range cells {
		ch = append(ch, feature.Change{X: int32(c[0]), Y: int32(c[1]), Z: int32(c[2]), State: placement.LegacyBlock(s.level.Get(c[0], c[1], c[2]))})
	}
	s.applyTreeChanges(ch)
}

func (s *Server) placeTree(key string, rng feature.Random, x, y, z int) bool {
	ch, ok, err := feature.PlaceConfigured(liveSource{s}, key, rng, feature.Pos{X: int32(x), Y: int32(y), Z: int32(z)})
	if err != nil || !ok {
		return false
	}
	s.applyTreeChanges(ch)
	return true
}

// applyTreeChanges は地物の差分を世界に反映する(近隣更新なし。クライアントへは OnSet で届く)。
func (s *Server) applyTreeChanges(ch []feature.Change) {
	r := placement.Result{}
	for _, c := range ch {
		r.Changes = append(r.Changes, placement.Change{X: int(c.X), Y: int(c.Y), Z: int(c.Z), State: c.State})
	}
	s.fl.ApplyResult(r)
}
