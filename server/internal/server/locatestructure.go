package server

import (
	"math"
	"strings"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/biome"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/gen"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/structure"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/terrain"
)

// locWorld は structure.World(高さは生成器、バイオームは気候から直接)。
type locWorld struct{ g *gen.Generator }

func (w locWorld) BaseHeight(x, z int32, hm terrain.Heightmap) int32 { return w.g.BaseHeight(x, z, hm) }
func (w locWorld) NoiseBiome(qx, qy, qz int32) string                { return w.g.SampleBiome(qx, qy, qz) }

var (
	locStructMu    sync.Mutex
	locStructState *structure.State
	locStructSeed  int64
	// 候補のチャンクごとの開始(組の名前とチャンクで引く)。同じ場所を何度も作らない。
	locStarts = map[locStartKey]map[string]*structure.Start{}
	// ownersCache は構造物 → それを含む StructureSet(オーバーワールドで使えるもの、レジストリ順)。
	locOwners map[string][]*structure.Set
)

type locStartKey struct {
	set    string
	cx, cz int32
}

func (s *Server) locStructure() (*structure.State, locWorld) {
	g := s.locateGen()
	if locStructState == nil || locStructSeed != s.cfg.Seed {
		locStructState = structure.NewState(s.cfg.Seed, g.SampleBiome)
		locStructSeed = s.cfg.Seed
		locStarts = map[locStartKey]map[string]*structure.Start{}
		locOwners = nil
	}
	return locStructState, locWorld{g}
}

// ownerSets は ChunkGeneratorStructureState.getPlacementsForStructure(StructureSet が組に含まれ、
// 組のどれかの構造物のバイオームがオーバーワールドにあるもの = hasBiomesForStructureSet)。
func ownerSets(name string) []*structure.Set {
	if locOwners == nil {
		possible := map[string]bool{}
		for _, b := range biome.OverworldPossible() {
			possible[strings.TrimPrefix(b, "minecraft:")] = true
		}
		locOwners = map[string][]*structure.Set{}
		for _, set := range structure.Sets() {
			ok := false
			for _, e := range set.Structs {
				if st, err := structure.GetStructure(e.Structure); err == nil && st != nil {
					for _, b := range structure.BiomeTag(st.Biomes) {
						if possible[b] {
							ok = true
						}
					}
				}
			}
			if !ok {
				continue
			}
			for _, e := range set.Structs {
				locOwners[e.Structure] = append(locOwners[e.Structure], set)
			}
		}
	}
	return locOwners[strings.TrimPrefix(name, "minecraft:")]
}

func distSqr3(ax, ay, az, bx, by, bz int) float64 {
	dx, dy, dz := float64(ax-bx), float64(ay-by), float64(az-bz)
	return dx*dx + dy*dy + dz*dz
}

// LocateStructure は ChunkGenerator.findNearestMapStructure(level, holders, pos, 100, false)。
// holders は構造物の id(minecraft: 付き、HolderSet の並び)。見つかれば探し当てた位置(getLocatePos)と構造物の id を返す。
// 見つかるのは「いまこの世界で作られる開始」(未対応の種類の構造物は作られないので見つからない)。
func (c cmdWorld) LocateStructure(holders []string, px, py, pz int) (int, int, string, bool) {
	locStructMu.Lock()
	defer locStructMu.Unlock()
	st, w := c.s.locStructure()

	type group struct {
		set  *structure.Set
		hold []string
	}
	var groups []*group
	idx := map[*structure.Set]*group{}
	for _, h := range holders {
		for _, set := range ownerSets(h) {
			g := idx[set]
			if g == nil {
				g = &group{set: set}
				idx[set] = g
				groups = append(groups, g)
			}
			g.hold = append(g.hold, h)
		}
	}
	if len(groups) == 0 {
		return 0, 0, "", false
	}
	// 組の中で、その組の構造物のうち最初に開始があるもの(getStructureGeneratingAt)
	at := func(g *group, cx, cz int32) (string, bool) {
		key := locStartKey{g.set.Name, cx, cz}
		starts, ok := locStarts[key]
		if !ok {
			starts = safeStarts(st, w, g.set, cx, cz)
			if len(locStarts) > 1<<16 {
				locStarts = map[locStartKey]map[string]*structure.Start{}
			}
			locStarts[key] = starts
		}
		for _, h := range g.hold {
			if s := starts[strings.TrimPrefix(h, "minecraft:")]; s != nil && len(s.Pieces) > 0 {
				return h, true
			}
		}
		return "", false
	}
	locate := func(g *group, cx, cz int32) (int, int) {
		o := g.set.Placement.LocateOffset
		return int(cx)*16 + int(o[0]), int(cz)*16 + int(o[2])
	}

	var bestX, bestZ int
	var bestID string
	found := false
	bestD := math.MaxFloat64
	var spreads []*group
	for _, g := range groups {
		if g.set.Placement.Concentric {
			// getNearestGeneratedStructure(同心円): 輪の位置を順に、いまの最短より近いものだけ調べる
			var cand *group
			var cx0, cz0 int32
			var cid string
			cd := math.MaxFloat64
			have := false
			for _, p := range st.Rings(g.set) {
				d := distSqr3(int(p[0])*16+8, 32, int(p[1])*16+8, px, py, pz)
				if !have || d < cd {
					if id, ok := at(g, p[0], p[1]); ok {
						cand, cx0, cz0, cid, cd, have = g, p[0], p[1], id, d, true
					}
				}
			}
			if have {
				x, z := locate(cand, cx0, cz0)
				if d := distSqr3(px, py, pz, x, int(g.set.Placement.LocateOffset[1]), z); d < bestD {
					bestD, bestX, bestZ, bestID, found = d, x, z, cid, true
				}
			}
		} else {
			spreads = append(spreads, g)
		}
	}
	if len(spreads) > 0 {
		ccx, ccz := int32(px>>4), int32(pz>>4)
		for r := int32(0); r <= 100; r++ {
			hit := false
			for _, g := range spreads {
				p := &g.set.Placement
				sp := p.Spacing
				// 半径 r の枠(x,z とも -r..r のうち、どちらかが端のもの)を x → z の順に見て、最初に当たったものを返す
				for dx := -r; dx <= r; dx++ {
					xe := dx == -r || dx == r
					for dz := -r; dz <= r; dz++ {
						if !xe && dz != -r && dz != r {
							continue
						}
						ccx2, ccz2 := p.PotentialChunk(st.Seed, ccx+sp*dx, ccz+sp*dz)
						id, ok := at(g, ccx2, ccz2)
						if !ok {
							continue
						}
						hit = true
						x, z := locate(g, ccx2, ccz2)
						if d := distSqr3(px, py, pz, x, int(p.LocateOffset[1]), z); d < bestD {
							bestD, bestX, bestZ, bestID, found = d, x, z, id, true
						}
						goto next
					}
				}
			next:
			}
			if hit {
				return bestX, bestZ, bestID, found
			}
		}
	}
	return bestX, bestZ, bestID, found
}

// safeStarts は StartsForSet(構造物側がまだ対応していない生成は panic するので、その候補は「作られない」ものとして扱う)。
func safeStarts(st *structure.State, w locWorld, set *structure.Set, cx, cz int32) (starts map[string]*structure.Start) {
	defer func() {
		if recover() != nil {
			starts = nil
		}
	}()
	return st.StartsForSet(w, set, cx, cz)
}
