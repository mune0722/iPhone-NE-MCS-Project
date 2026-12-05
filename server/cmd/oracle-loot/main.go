// oracle-loot は、バニラ 26.3 に /loot insert ... mine で実際に引かせたドロップと、自作の loot パッケージの結果を突き合わせる。
// ワールドシードが同じで、同じ順番で引けば、乱数列(random_sequence)も同じ状態なので完全に一致するはず。
//
//	go run ./cmd/oracle-loot -seed 424242 -rcon 127.0.0.1:25705
package main

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/loot"
)

func stateString(s *blockstate.State) string {
	if len(s.Props) == 0 {
		return s.Block
	}
	var kv []string
	for k, v := range s.Props {
		kv = append(kv, k+"="+v)
	}
	sort.Strings(kv)
	return s.Block + "[" + strings.Join(kv, ",") + "]"
}

type toolDef struct {
	name string
	cmd  string // /loot の道具(アイテム+コンポーネント)
	tool loot.Tool
}

var tools = []toolDef{
	{"素手(棒)", "minecraft:stick", loot.Tool{Item: "minecraft:stick"}},
	{"鉄ツルハシ 幸運3", `minecraft:iron_pickaxe[enchantments={"minecraft:fortune":3}]`, loot.Tool{Item: "minecraft:iron_pickaxe", Enchants: map[string]int{"minecraft:fortune": 3}}},
	{"ダイヤツルハシ シルクタッチ", `minecraft:diamond_pickaxe[enchantments={"minecraft:silk_touch":1}]`, loot.Tool{Item: "minecraft:diamond_pickaxe", Enchants: map[string]int{"minecraft:silk_touch": 1}}},
	{"ハサミ", "minecraft:shears", loot.Tool{Item: "minecraft:shears"}},
	{"ダイヤの斧 幸運1", `minecraft:diamond_axe[enchantments={"minecraft:fortune":1}]`, loot.Tool{Item: "minecraft:diamond_axe", Enchants: map[string]int{"minecraft:fortune": 1}}},
}

type result struct {
	state   uint16
	tool    int
	drops   map[string]int
	skipped string
}

var itemRe = regexp.MustCompile(`id: "([^"]+)"`)
var countRe = regexp.MustCompile(`count: (\d+)`)

// parseItems は data get の出力から (アイテム → 個数) を作る。
func parseItems(out string) map[string]int {
	m := map[string]int{}
	i := strings.Index(out, "[")
	if i < 0 {
		return m
	}
	depth, start := 0, -1
	body := out[i:]
	for j, ch := range body {
		switch ch {
		case '{':
			if depth == 0 {
				start = j
			}
			depth++
		case '}':
			depth--
			if depth == 0 {
				it := body[start : j+1]
				// コンポーネントの中の id と区別するため、最初の id / count を取る
				idm, cm := itemRe.FindStringSubmatch(it), countRe.FindStringSubmatch(it)
				if idm != nil && cm != nil {
					var n int
					fmt.Sscanf(cm[1], "%d", &n)
					m[idm[1]] += n
				}
			}
		}
	}
	return m
}

func main() {
	rconAddr := flag.String("rcon", "127.0.0.1:25705", "バニラの rcon")
	seed := flag.Int64("seed", 424242, "バニラのワールドシード")
	workers := flag.Int("workers", 1, "rcon 接続の数(2 以上だとバニラの応答が混ざるので 1 のまま)")
	perBlock := flag.Int("states", 6, "ブロックごとに試す状態の数の上限")
	reps := flag.Int("reps", 3, "同じ組み合わせを何回引くか")
	only := flag.String("only", "", "このブロック名(部分一致)だけ")
	show := flag.Int("show", 20, "不一致を何件まで表示するか")
	flag.Parse()

	// ケース: ブロックごとにまとめる(同じテーブルは 1 つのワーカーが順番どおりに引く)
	type job struct {
		block  string
		states []uint16
	}
	var jobs []job
	names := make([]string, 0, len(blockstate.Blocks))
	for n := range blockstate.Blocks {
		if loot.HasTable(n) && strings.Contains(n, *only) {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	r := rand.New(rand.NewSource(1))
	for _, n := range names {
		b := blockstate.Blocks[n]
		var all []uint16
		for id := b.MinID; id <= b.MaxID; id++ {
			all = append(all, uint16(id))
		}
		if len(all) > *perBlock {
			pick := []uint16{uint16(b.Default)}
			r.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
			for _, s := range all {
				if len(pick) >= *perBlock {
					break
				}
				if s != uint16(b.Default) {
					pick = append(pick, s)
				}
			}
			all = pick
		}
		jobs = append(jobs, job{n, all})
	}

	results := make(map[string][]result)
	var mu sync.Mutex
	var wg sync.WaitGroup
	ch := make(chan job)
	warn := func(format string, a ...any) { fmt.Fprintf(os.Stderr, format+"\n", a...) }
	for w := 0; w < *workers; w++ {
		rc, err := DialRcon(*rconAddr, "test")
		if err != nil {
			fmt.Println("rcon:", err)
			os.Exit(1)
		}
		if w == 0 {
			// 前の実行で進んだ乱数列を、ワールド作成直後と同じ状態に戻す(こちらは毎回最初から引く)
			fmt.Println("random reset:", strings.TrimSpace(rc.Cmd("random reset *")))
			rc.Cmd(fmt.Sprintf("forceload add 100 100 %d 110", 100+4**workers))
			time.Sleep(3 * time.Second)
		}
		wg.Add(1)
		go func(w int, rc *Rcon) {
			defer wg.Done()
			px, pz := 100+4*w, 100
			P := fmt.Sprintf("%d -60 %d", px, pz)
			C := fmt.Sprintf("%d -60 %d", px+1, pz)
			rc.Cmd(fmt.Sprintf("setblock %d -61 %d minecraft:stone", px, pz)) // 足場
			rc.Cmd("setblock " + C + " minecraft:chest")
			for j := range ch {
				var rs []result
				for _, id := range j.states {
					st := &blockstate.States[id]
					ss := stateString(st)
					for ti, tl := range tools {
						for rep := 0; rep < *reps; rep++ {
							rc.Cmd("setblock " + P + " " + ss)
							if !strings.Contains(rc.Cmd("execute if block "+P+" "+ss), "passed") {
								rs = append(rs, result{state: id, tool: ti, skipped: "置いた状態が保たれない"})
								continue
							}
							rc.Cmd("data modify block " + C + " Items set value []")
							out := rc.Cmd("loot insert " + C + " mine " + P + " " + tl.cmd)
							if !strings.Contains(out, "Dropped") && !strings.Contains(out, "No ") {
								warn("%s %s: %s", ss, tl.name, out)
							}
							items := parseItems(rc.Cmd("data get block " + C + " Items"))
							rs = append(rs, result{state: id, tool: ti, drops: items})
						}
					}
				}
				mu.Lock()
				results[j.block] = rs
				mu.Unlock()
			}
		}(w, rc)
	}
	for _, j := range jobs {
		ch <- j
	}
	close(ch)
	wg.Wait()

	// 自作側: ブロックごとに、バニラと同じ順番で引く
	seq := loot.NewSequences(*seed)
	total, bad, skipped := 0, 0, 0
	for _, n := range names {
		for _, rs := range results[n] {
			if rs.skipped != "" {
				skipped++
				continue
			}
			st := &blockstate.States[rs.state]
			tl := tools[rs.tool].tool
			d, err := loot.Drops(&loot.Context{Rand: seq.Get(loot.SequenceName(n)), Block: n, Props: st.Props, Tool: &tl,
				BlockAt: func(dx, dy, dz int) (string, map[string]string) {
					if dx == 0 && dy == 0 && dz == 0 {
						return n, st.Props
					}
					return "minecraft:air", nil
				}})
			if err != nil {
				fmt.Println("エラー", n, err)
				bad++
				continue
			}
			mine := map[string]int{}
			for _, s := range d {
				mine[s.Item] += s.Count
			}
			total++
			if fmt.Sprint(mine) != fmt.Sprint(rs.drops) {
				if bad < *show {
					fmt.Printf("不一致 %s / %s: 自作 %v / バニラ %v\n", stateString(st), tools[rs.tool].name, mine, rs.drops)
				}
				bad++
			}
		}
	}
	fmt.Printf("比べた %d 件(置けず除外 %d)、不一致 %d\n", total, skipped, bad)
	if bad > 0 {
		os.Exit(1)
	}
}

