// oracle-place は、バニラ 26.3 に use_item_on を送って置かせた結果と、自作の placement の結果を突き合わせる。
//
//	go run ./cmd/oracle-place -mode record  -cache /tmp/place-cache.json   # バニラに接続して記録(バニラが25602で起動していること)
//	go run ./cmd/oracle-place -mode compare -cache /tmp/place-cache.json   # 記録と placement を比べる
//	go run ./cmd/oracle-place -mode both   ...                              # 足りない分を記録してから比べる
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/placement"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// Block は原点からの相対位置にある状態。
type Block struct {
	X, Y, Z    int
	State      string
	Fill       bool // true なら X2.. までを埋める
	X2, Y2, Z2 int
}

func (b Block) each(f func(x, y, z int)) {
	if !b.Fill {
		f(b.X, b.Y, b.Z)
		return
	}
	for x := b.X; x <= b.X2; x++ {
		for y := b.Y; y <= b.Y2; y++ {
			for z := b.Z; z <= b.Z2; z++ {
				f(x, y, z)
			}
		}
	}
}

// Case は1回の「置く」入力。
type Case struct {
	Item   string
	Setup  []Block
	Click  [3]int
	Face   int
	Cursor [3]float64
	Yaw    float32
	Pitch  float32
	Sneak  bool
}

func (c Case) Key() string {
	b, _ := json.Marshal(c)
	return string(b)
}

// Result はバニラが起こした変化(原点からの相対位置、最後の状態)。
type Result struct {
	Changes map[string]string // "x,y,z" -> 状態の文字列
}

func main() {
	mode := flag.String("mode", "both", "record / compare / both")
	cache := flag.String("cache", "/tmp/place-cache.json", "記録の保存先")
	addr := flag.String("addr", "127.0.0.1:25602", "バニラ")
	rconAddr := flag.String("rcon", "127.0.0.1:25702", "バニラの rcon")
	only := flag.String("only", "", "このブロック名(部分一致)のケースだけ")
	suite := flag.String("suite", "", "ケースの種類(空なら全部)")
	show := flag.Int("show", 40, "不一致を何件まで表示するか")
	reverse := flag.Bool("reverse", false, "後ろのケースから記録する")
	limit := flag.Int("limit", 0, "記録する件数の上限(0なら無制限)")
	flag.Parse()

	cases := GenCases(*suite)
	if *only != "" {
		var f []Case
		for _, c := range cases {
			if strings.Contains(c.Item, *only) {
				f = append(f, c)
			}
		}
		cases = f
	}
	rec := map[string]Result{}
	for _, f := range strings.Split(*cache, ",") {
		if b, err := os.ReadFile(f); err == nil {
			part := map[string]Result{}
			json.Unmarshal(b, &part)
			for k, v := range part {
				rec[k] = v
			}
		}
	}
	if *mode == "record" || *mode == "both" {
		record(cases, rec, strings.Split(*cache, ",")[0], *addr, *rconAddr, *limit, *reverse)
	}
	if *mode == "learn" {
		learn(cases, rec)
	}
	if *mode == "compare" || *mode == "both" {
		compare(cases, rec, *show)
	}
}

func rel(x, y, z int) string { return fmt.Sprintf("%d,%d,%d", x, y, z) }

func record(cases []Case, rec map[string]Result, cache, addr, rconAddr string, limit int, reverse bool) {
	var todo []Case
	seen := map[string]bool{}
	for _, c := range cases {
		k := c.Key()
		if _, ok := rec[k]; !ok && !seen[k] {
			todo = append(todo, c)
			seen[k] = true
		}
	}
	if reverse {
		for i, j := 0, len(todo)-1; i < j; i, j = i+1, j-1 {
			todo[i], todo[j] = todo[j], todo[i]
		}
	}
	if limit > 0 && len(todo) > limit {
		todo = todo[:limit]
	}
	fmt.Printf("記録: %d件(済み %d件)\n", len(todo), len(cases)-len(todo))
	if len(todo) == 0 {
		return
	}
	rc, err := DialRcon(rconAddr, "test")
	if err != nil {
		fmt.Println("rcon:", err)
		os.Exit(1)
	}
	bot, err := Connect(addr, "Oracle")
	if err != nil {
		fmt.Println("接続:", err)
		os.Exit(1)
	}
	rc.Cmd("tick rate 100")
	rc.Cmd("gamemode creative Oracle")
	rc.Cmd("tp Oracle 0.5 -1 4.5 0 0")
	time.Sleep(500 * time.Millisecond)
	items := vanilla.Registries["minecraft:item"]
	t0 := time.Now()
	for i, c := range todo {
		id, ok := items[c.Item]
		if !ok {
			fmt.Println("アイテムがない:", c.Item)
			continue
		}
		rc.Cmd("fill -4 -4 -4 4 4 3 air")
		initial := map[string]string{}
		for _, b := range c.Setup {
			if b.Fill {
				rc.Cmd(fmt.Sprintf("fill %d %d %d %d %d %d %s", b.X, b.Y, b.Z, b.X2, b.Y2, b.Z2, b.State))
			} else {
				rc.Cmd(fmt.Sprintf("setblock %d %d %d %s", b.X, b.Y, b.Z, b.State))
			}
			sid, _ := blockstate.Parse(b.State)
			b.each(func(x, y, z int) { initial[rel(x, y, z)] = blockstate.Format(sid) })
		}
		bot.Sneak(c.Sneak)
		bot.Rot(c.Yaw, c.Pitch)
		bot.Hold(id)
		time.Sleep(40 * time.Millisecond)
		bot.Reset()
		ups := bot.Use(c.Click[0], c.Click[1], c.Click[2], c.Face, float32(c.Cursor[0]), float32(c.Cursor[1]), float32(c.Cursor[2]), 40*time.Millisecond)
		final := map[string]string{}
		for _, u := range ups {
			if u.X < -4 || u.X > 4 || u.Y < -4 || u.Y > 4 || u.Z < -4 || u.Z > 4 {
				continue
			}
			if int(u.State) >= len(blockstate.States) {
				continue
			}
			final[rel(u.X, u.Y, u.Z)] = blockstate.Format(int32(u.State))
		}
		res := Result{Changes: map[string]string{}}
		air := "minecraft:air"
		for k, v := range final {
			old, ok := initial[k]
			if !ok {
				old = air
			}
			if old != v {
				res.Changes[k] = v
			}
		}
		rec[c.Key()] = res
		if os.Getenv("DBG") != "" {
			fmt.Printf("%d %v %v (%.2fs)\n", i, c.Face, res.Changes, time.Since(t0).Seconds())
		}
		if (i+1)%200 == 0 {
			fmt.Printf("  %d/%d (%.0fs)\n", i+1, len(todo), time.Since(t0).Seconds())
			save(cache, rec)
		}
	}
	save(cache, rec)
}

func save(path string, rec map[string]Result) {
	b, _ := json.Marshal(rec)
	os.WriteFile(path, b, 0o644)
}

type simWorld map[[3]int]uint16

func (w simWorld) Get(x, y, z int) uint16 { return w[[3]int{x, y, z}] }

func compare(cases []Case, rec map[string]Result, show int) {
	type bad struct {
		c      Case
		want   map[string]string
		got    map[string]string
		suffix string
	}
	var bads []bad
	total, ok, missing, skipped := 0, 0, 0, 0
	byItem := map[string][2]int{}
	seen := map[string]bool{}
	for _, c := range cases {
		k := c.Key()
		if seen[k] {
			continue
		}
		seen[k] = true
		r, have := rec[k]
		if !have {
			missing++
			continue
		}
		if noisy(c) {
			skipped++
			continue
		}
		total++
		w := simWorld{}
		initial := map[string]string{}
		for _, b := range c.Setup {
			sid, _ := blockstate.Parse(b.State)
			b.each(func(x, y, z int) {
				w[[3]int{x, y, z}] = uint16(sid)
				initial[rel(x, y, z)] = blockstate.Format(sid)
			})
		}
		got := map[string]string{}
		func() {
			defer func() {
				if e := recover(); e != nil {
					got["panic"] = fmt.Sprint(e)
				}
			}()
			chs := placement.Place(w, placement.Click{
				Item: c.Item, X: c.Click[0], Y: c.Click[1], Z: c.Click[2], Face: c.Face,
				CX: c.Cursor[0], CY: c.Cursor[1], CZ: c.Cursor[2], Yaw: c.Yaw, Pitch: c.Pitch, Sneak: c.Sneak,
				PX: 0.5, PY: -1, PZ: 4.5,
			})
			for _, ch := range chs {
				k := rel(ch.X, ch.Y, ch.Z)
				v := blockstate.Format(int32(ch.State))
				old, ok := initial[k]
				if !ok {
					old = "minecraft:air"
				}
				if old != v {
					got[k] = v
				}
			}
		}()
		same := len(got) == len(r.Changes)
		if same {
			for k, v := range r.Changes {
				if got[k] != v {
					same = false
					break
				}
			}
		}
		n := byItem[c.Item]
		n[1]++
		if same {
			ok++
			n[0]++
		} else {
			bads = append(bads, bad{c: c, want: r.Changes, got: got})
		}
		byItem[c.Item] = n
	}
	fmt.Printf("比較: %d件 一致 %d件 (%.1f%%) 不一致 %d件 / 未記録 %d件 / 除外 %d件\n", total, ok, 100*float64(ok)/float64(max(total, 1)), len(bads), missing, skipped)
	var names []string
	for k, v := range byItem {
		if v[0] != v[1] {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	fmt.Println("不一致のあるアイテム:")
	for _, n := range names {
		v := byItem[n]
		fmt.Printf("  %-40s %d/%d\n", n, v[0], v[1])
	}
	sort.SliceStable(bads, func(i, j int) bool { return bads[i].c.Item < bads[j].c.Item })
	shown := map[string]int{}
	cnt := 0
	for _, b := range bads {
		if shown[b.c.Item] >= 3 || cnt >= show {
			continue
		}
		shown[b.c.Item]++
		cnt++
		fmt.Printf("--- %s click=%v face=%d cursor=%v yaw=%.0f pitch=%.0f sneak=%v\n", b.c.Item, b.c.Click, b.c.Face, b.c.Cursor, b.c.Yaw, b.c.Pitch, b.c.Sneak)
		for _, s := range b.c.Setup {
			fmt.Printf("    setup %d,%d,%d %s fill=%v\n", s.X, s.Y, s.Z, s.State, s.Fill)
		}
		fmt.Printf("    バニラ: %v\n    自作  : %v\n", b.want, b.got)
	}
}

// learn は、facing を持つブロックごとに、どの決め方が全ケースと合うか調べる。
func learn(cases []Case, rec map[string]Result) {
	type agg struct {
		ok map[string]bool
		n  int
	}
	res := map[string]*agg{}
	for _, c := range cases {
		r, have := rec[c.Key()]
		if !have {
			continue
		}
		tx, ty, tz := c.Click[0]+placement.Offsets[c.Face][0], c.Click[1]+placement.Offsets[c.Face][1], c.Click[2]+placement.Offsets[c.Face][2]
		v, ok := r.Changes[rel(tx, ty, tz)]
		if !ok {
			continue
		}
		id, _ := blockstate.Parse(v)
		s := &blockstate.States[id]
		f, ok := s.Props["facing"]
		if !ok || s.Item != c.Item {
			continue
		}
		cand := placement.Candidates(placement.Click{Face: c.Face, Yaw: c.Yaw, Pitch: c.Pitch})
		a := res[s.Block]
		if a == nil {
			a = &agg{ok: map[string]bool{}}
			for k := range cand {
				a.ok[k] = true
			}
			res[s.Block] = a
		}
		a.n++
		for k, d := range cand {
			if placement.DirName(d) != f {
				a.ok[k] = false
			}
		}
	}
	var names []string
	for k := range res {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, n := range names {
		a := res[n]
		var rs []string
		for k, v := range a.ok {
			if v {
				rs = append(rs, k)
			}
		}
		sort.Strings(rs)
		fmt.Printf("%-45s n=%-4d %v\n", n, a.n, rs)
	}
}

// noisy は、バニラ側の結果が時間や実体で変わって比べられないケース(落ちるブロック、感圧板)。
func noisy(c Case) bool {
	n := strings.TrimPrefix(c.Item, "minecraft:")
	if strings.HasSuffix(n, "pressure_plate") {
		return true
	}
	falling := n == "sand" || n == "red_sand" || n == "gravel" || n == "suspicious_sand" || n == "suspicious_gravel" ||
		strings.HasSuffix(n, "anvil") || strings.HasSuffix(n, "concrete_powder") || n == "dragon_egg" || n == "scaffolding"
	if falling {
		// 下が空気なら落ちて消える
		tx, ty, tz := c.Click[0]+placement.Offsets[c.Face][0], c.Click[1]+placement.Offsets[c.Face][1]-1, c.Click[2]+placement.Offsets[c.Face][2]
		for _, b := range c.Setup {
			in := false
			b.each(func(x, y, z int) {
				if x == tx && y == ty && z == tz {
					in = true
				}
			})
			if in {
				return false
			}
		}
		return true
	}
	return false
}
