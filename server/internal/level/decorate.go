package level

import (
	"sort"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/density"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/gen"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/structure"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/terrain"
)

// structWorld は構造物の開始位置の判定に使う世界(高さとバイオームを生成器から引く)。
type structWorld struct{ g *gen.Generator }

func (w structWorld) BaseHeight(x, z int32, hm terrain.Heightmap) int32 {
	return w.g.BaseHeight(x, z, hm)
}
func (w structWorld) NoiseBiome(qx, qy, qz int32) string { return w.g.SampleBiome(qx, qy, qz) }

// decorator は地物の段階(ChunkStatus.FEATURES)。
// チャンク C の地物は C を中心とする 3×3 に書き込むので、C が完成するのは C の周り 3×3 すべての装飾が終わったとき。
// 装飾には周り 3×3 の彫りまで終えたチャンクが要る(つまり完成には 5×5 の彫りが要る)。
// 彫りは各ワーカーが並行に作り、装飾そのものは 1 つの World の上で順に行う。
type decorator struct {
	mu        sync.Mutex
	w         *feature.World
	decorated map[[2]int32]bool
	finished  map[[2]int32]bool
	// structs は構造物(STRUCTURE_STARTS・REFERENCES)。地物の各段階の先頭で構造物を置く。
	structs *structure.Manager
}

func newDecorator(seed int64) *decorator {
	sg := gen.New(seed)
	fg := gen.New(seed)
	d := &decorator{w: feature.NewWorld(fg.FeatureSource()), decorated: map[[2]int32]bool{}, finished: map[[2]int32]bool{},
		structs: structure.NewManager(seed, structWorld{sg}, sg.SampleBiome)}
	fg.SetBeard(d.beard)
	return d
}

// beard はチャンクの地形に加える構造物の補正(Beardifier)。構造物が無ければ nil。
func (d *decorator) beard(cx, cz int32) density.Sampler {
	if b := d.structs.Beardifier(cx, cz); b != nil {
		return b
	}
	return nil
}

// finish は地物まで終えたチャンクのブロック状態を返す(呼んだワーカーの生成器で足りない彫りを作る)。
func (d *decorator) finish(g *gen.Generator, cx, cz int32) ([]uint16, map[[3]int32]map[string]any) {
	// 1. 必要な彫りのうち、まだないものをロックの外で作る
	d.mu.Lock()
	var need [][2]int32
	for dx := int32(-2); dx <= 2; dx++ {
		for dz := int32(-2); dz <= 2; dz++ {
			// 装飾済みの隣だけで囲まれたチャンクは要らないが、簡単のため装飾がまだの中心の周りだけ数える
			k := [2]int32{cx + dx, cz + dz}
			if !d.w.Has(k[0], k[1]) && d.needed(cx, cz, k) {
				need = append(need, k)
			}
		}
	}
	d.mu.Unlock()
	made := make([][]uint16, len(need))
	posts := make([][]int32, len(need))
	for i, k := range need {
		c := g.Carve(k[0], k[1])
		made[i] = append([]uint16(nil), c.States...)
		posts[i] = append([]int32(nil), c.PostProcess...)
	}
	// 2. 入れて、周り 3×3 を装飾する
	d.mu.Lock()
	defer d.mu.Unlock()
	for i, k := range need {
		d.w.Provide(k[0], k[1], made[i])
		d.w.Chunk(k[0], k[1]).Post = append(posts[i], d.w.Chunk(k[0], k[1]).Post...)
	}
	for dx := int32(-1); dx <= 1; dx++ {
		for dz := int32(-1); dz <= 1; dz++ {
			k := [2]int32{cx + dx, cz + dz}
			if !d.decorated[k] {
				d.w.Decorate(k[0], k[1], feature.Options{StepHook: d.structs.StepHook()})
				d.decorated[k] = true
			}
		}
	}
	d.w.ApplyShapePost(cx, cz)
	out := append([]uint16(nil), d.w.Chunk(cx, cz).States...)
	bes := d.w.BlockEntities(cx, cz)
	postProcessBubbles(out, d.w.Chunk(cx, cz).Post)
	d.finished[[2]int32{cx, cz}] = true
	d.evict(cx, cz)
	return out, bes
}

// needed は k の彫りが、(cx, cz) を完成させるためにまだ要るか(k を読む装飾がまだ残っているか)。
func (d *decorator) needed(cx, cz int32, k [2]int32) bool {
	for dx := int32(-1); dx <= 1; dx++ {
		for dz := int32(-1); dz <= 1; dz++ {
			n := [2]int32{cx + dx, cz + dz} // これから装飾するかもしれない中心
			if d.decorated[n] {
				continue
			}
			if abs32(n[0]-k[0]) <= 1 && abs32(n[1]-k[1]) <= 1 {
				return true
			}
		}
	}
	return false
}

// evict は、完成していて、もうどの装飾にも読まれないチャンクを捨てる。
func (d *decorator) evict(cx, cz int32) {
	for dx := int32(-2); dx <= 2; dx++ {
		for dz := int32(-2); dz <= 2; dz++ {
			k := [2]int32{cx + dx, cz + dz}
			if !d.finished[k] || !d.w.Has(k[0], k[1]) {
				continue
			}
			done := true
			for ex := int32(-1); ex <= 1 && done; ex++ {
				for ez := int32(-1); ez <= 1; ez++ {
					if !d.decorated[[2]int32{k[0] + ex, k[1] + ez}] {
						done = false
						break
					}
				}
			}
			if done {
				d.w.Drop(k[0], k[1])
			}
		}
	}
}

func abs32(a int32) int32 {
	if a < 0 {
		return -a
	}
	return a
}

var (
	stBubbleDown = mustParse("minecraft:bubble_column[drag=true]")
	stBubbleUp   = mustParse("minecraft:bubble_column[drag=false]")
	stMagma      = mustID("minecraft:magma_block")
	stSoulSand   = mustID("minecraft:soul_sand")
)

// postProcessBubbles は ChunkAccess.postProcessGeneration のうち、予約された水の源に対する LiquidBlock.tick
// (BubbleColumnBlock.updateColumn: 下がマグマ・ソウルサンドなら、その上の水の源を泡の柱にする)。
// 水の流れの更新(FluidState.tick)はまだ。
func postProcessBubbles(states []uint16, post []int32) {
	post = append([]int32(nil), post...)
	sort.SliceStable(post, func(a, b int) bool { return post[a]>>12 < post[b]>>12 }) // 区画の順(同じ区画では印を付けた順)
	for _, i := range post {
		if int(i) >= len(states) || i < 256 || states[i] != stWater {
			continue
		}
		below := states[i-256]
		var col uint16
		switch below {
		case stSoulSand:
			col = stBubbleUp
		case stMagma:
			col = stBubbleDown
		default:
			continue
		}
		for j := int(i); j < len(states); j += 256 {
			if j != int(i) && states[j] != stWater && states[j] != stBubbleDown && states[j] != stBubbleUp {
				break
			}
			states[j] = col
		}
	}
}

func mustParse(s string) uint16 {
	id, ok := blockstate.Parse(s)
	if !ok {
		panic(s)
	}
	return uint16(id)
}
