// oracle-fluid は、バニラ 26.3 のサーバー(お手本)と、自作の液体(internal/fluid)に同じ操作をして、
// 結果のブロックを時刻ごとに比べる。
//
//	oracle-fluid -rcon 127.0.0.1:25701 -pass test -world /home/claude/oracle-fluid/world
//	oracle-fluid ... -only water_source,lava_hole        # 一部だけ
//	oracle-fluid ... -fuzz 20 -seed 1                      # ランダムな地形 20 個
//
// お手本のサーバーは eula.txt と server.properties(enable-rcon=true など)を用意して先に起動しておく。
// 比べるのは「/save-all flush のあとに Anvil から読んだブロック」と、こちらの計算結果。
package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/anvil"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/fluid"
)

var (
	addr    = flag.String("rcon", "127.0.0.1:25701", "RCON のアドレス")
	pass    = flag.String("pass", "test", "RCON のパスワード")
	world   = flag.String("world", "/home/claude/oracle-fluid/world", "お手本のワールドのディレクトリ")
	only    = flag.String("only", "", "実行するシナリオ名(カンマ区切り)。空なら全部")
	fuzzN   = flag.Int("fuzz", 0, "ランダムな地形のシナリオの数")
	seed    = flag.Int64("seed", 1, "ランダムの種(最初の番号)")
	verbose = flag.Bool("v", false, "不一致のブロックを詳しく表示")
	maxShow = flag.Int("show", 8, "不一致を表示する数(シナリオごと・時刻ごと)")
	list    = flag.Bool("list", false, "シナリオ名を表示して終わる")
	state   = flag.String("state", "/tmp/oracle-fluid-slot.txt", "使った場所の番号を覚えておくファイル(前の実行の液体ティックが残らないよう、毎回新しい場所を使う)")
)

const slotSpacing = 80 // シナリオごとの場所(x 方向)の間隔

// flatWorld はスーパーフラット(下から 岩盤・土2・草)に、変更を重ねたもの。
type flatWorld struct{ m map[[3]int]uint16 }

var (
	idBedrock, idDirt, idGrass uint16
)

func init() {
	b := func(n string) uint16 { id, _ := blockstate.ID(n, nil); return uint16(id) }
	idBedrock, idDirt, idGrass = b("minecraft:bedrock"), b("minecraft:dirt"), b("minecraft:grass_block")
}

func (w *flatWorld) Get(x, y, z int) uint16 {
	if v, ok := w.m[[3]int{x, y, z}]; ok {
		return v
	}
	switch {
	case y == -64:
		return idBedrock
	case y == -63 || y == -62:
		return idDirt
	case y == -61:
		return idGrass
	}
	return 0
}
func (w *flatWorld) Set(x, y, z int, v uint16) { w.m[[3]int{x, y, z}] = v }

func main() {
	flag.Parse()
	all := scenarios()
	for i := 0; i < *fuzzN; i++ {
		all = append(all, fuzzScenario(*seed+int64(i)))
	}
	if *list {
		for _, s := range all {
			fmt.Println(s.name)
		}
		return
	}
	want := map[string]bool{}
	for _, n := range strings.Split(*only, ",") {
		if n != "" {
			want[n] = true
		}
	}
	rc, err := dialRcon(*addr, *pass)
	if err != nil {
		fmt.Fprintln(os.Stderr, "RCON につながらない:", err)
		os.Exit(2)
	}
	defer rc.Close()
	for _, c := range []string{"gamerule random_tick_speed 0", "tick freeze"} {
		if _, err := rc.Cmd(c); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	bad, total := 0, 0
	for i, sc := range all {
		if len(want) > 0 && !want[sc.name] {
			continue
		}
		total++
		_ = i
		res := runScenario(rc, sc, nextSlot())
		if res.mismatch > 0 {
			bad++
		}
	}
	fmt.Printf("\n== シナリオ %d 個中、不一致があったもの %d 個\n", total, bad)
	if bad > 0 {
		os.Exit(1)
	}
}

type result struct{ mismatch int }

// nextSlot は、まだ使っていない場所の番号を返す。
func nextSlot() int {
	n := 0
	if b, err := os.ReadFile(*state); err == nil {
		n, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	n++
	os.WriteFile(*state, []byte(strconv.Itoa(n)), 0o644)
	return n
}

// phase は #wait で区切ったコマンドのまとまり。
type phase struct {
	at   int
	cmds []string
}

func runScenario(rc *rcon, sc scenario, slot int) result {
	ox, oy, oz := slot*slotSpacing, -60, 0
	g := &gen{ox: ox, oy: oy, oz: oz}
	g.prepare()
	sc.build(g)
	// #wait で区切る
	phases := []phase{{0, nil}}
	for _, c := range g.cmds {
		if n, ok := isWait(c); ok {
			phases = append(phases, phase{phases[len(phases)-1].at + n, nil})
			continue
		}
		p := &phases[len(phases)-1]
		p.cmds = append(p.cmds, c)
	}
	// こちらの世界
	w := &flatWorld{m: map[[3]int]uint16{}}
	eng := fluid.New(w)

	// お手本の準備:強制読み込み
	x1, x2 := ox-halfX-8, ox+halfX+8
	z1, z2 := oz-halfZ-8, oz+halfZ+8
	must(rc.Cmd(fmt.Sprintf("forceload add %d %d %d %d", x1, z1, x2, z2)))
	time.Sleep(300 * time.Millisecond)
	// チャンクがティックされる状態になるまで少し回す(読み込み直後は予約ティックが止まっていることがある)
	stepOracle(rc, 60)

	now := 0
	checks := append([]int(nil), sc.steps...)
	sort.Ints(checks)
	pi := 0 // 次に実行する phase
	runPhase := func() {
		for _, c := range phases[pi].cmds {
			out := must(rc.Cmd(c))
			if strings.Contains(out, "Too many") || strings.Contains(out, "Unknown") || strings.Contains(out, "Incorrect") || strings.Contains(out, "Expected") || strings.Contains(out, "not loaded") {
				fmt.Fprintf(os.Stderr, "コマンドが失敗: %s -> %s\n", c, out)
				os.Exit(2)
			}
			simCmd(eng, w, c)
		}
		pi++
	}
	runPhase() // 最初の phase(時刻 0)
	// 準備のコマンドで予約された液体ティックは時刻 0 に入る。時刻は合わせて数える。
	res := result{}
	fmt.Printf("\n[%s] コマンド %d 個\n", sc.name, len(g.cmds))
	ci := 0
	for ci < len(checks) || pi < len(phases) {
		next := 1 << 30
		if ci < len(checks) {
			next = checks[ci]
		}
		if pi < len(phases) && phases[pi].at < next {
			next = phases[pi].at
		}
		if next > now {
			stepOracle(rc, next-now)
			for i := now; i < next; i++ {
				eng.Tick()
			}
			now = next
		}
		if ci < len(checks) && checks[ci] == now {
			n := compare(rc, sc.name, w, ox, oy, oz, now, eng)
			if n > 0 {
				res.mismatch++
			}
			ci++
		}
		if pi < len(phases) && phases[pi].at == now {
			runPhase()
		}
	}
	must(rc.Cmd(fmt.Sprintf("forceload remove %d %d %d %d", x1, z1, x2, z2)))
	return res
}

func must(s string, err error) string {
	if err != nil {
		fmt.Fprintln(os.Stderr, "RCON エラー:", err)
		os.Exit(2)
	}
	return s
}

// stepOracle はお手本を n tick 進めて、終わるまで待つ。
func stepOracle(rc *rcon, n int) {
	t0 := gameTime(rc)
	if n >= 10 { // 20 TPS を待たずに全速で進める(終わると凍結に戻る)
		must(rc.Cmd(fmt.Sprintf("tick sprint %d", n)))
	} else {
		must(rc.Cmd(fmt.Sprintf("tick step %d", n)))
	}
	for i := 0; i < 20000; i++ {
		if gameTime(rc) >= t0+int64(n) {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	fmt.Fprintln(os.Stderr, "お手本の tick step が終わらない")
	os.Exit(2)
}

func gameTime(rc *rcon) int64 {
	s := must(rc.Cmd("time query gametime"))
	f := strings.Fields(s)
	for i, v := range f {
		if v == "is" && i+1 < len(f) {
			n, _ := strconv.ParseInt(f[i+1], 10, 64)
			return n
		}
	}
	return -1
}

// parseBlock は "oak_slab[type=top]" のような書き方を状態番号にする。
func parseBlock(s string) uint16 {
	name, props := s, map[string]string{}
	if i := strings.IndexByte(s, '['); i >= 0 {
		name = s[:i]
		for _, kv := range strings.Split(strings.TrimSuffix(s[i+1:], "]"), ",") {
			p := strings.SplitN(kv, "=", 2)
			if len(p) == 2 {
				props[p[0]] = p[1]
			}
		}
	}
	if !strings.Contains(name, ":") {
		name = "minecraft:" + name
	}
	// 書かれていない真偽のプロパティは false にする(バニラの既定の状態はほぼこの形。それ以外は scenarios.go で全部書く)
	if b := blockstate.Blocks[name]; b != nil {
		for k, v := range blockstate.States[b.Default].Props {
			if _, ok := props[k]; !ok && (v == "true" || v == "false") {
				props[k] = "false"
			}
		}
	}
	id, ok := blockstate.ID(name, props)
	if !ok {
		panic("ブロックが分からない: " + s)
	}
	return uint16(id)
}

// simCmd はコマンドをこちらの計算に流す(バニラのコマンドと同じ順番で)。
func simCmd(eng *fluid.Engine, w *flatWorld, c string) {
	f := strings.Fields(c)
	atoi := func(s string) int { n, _ := strconv.Atoi(s); return n }
	switch f[0] {
	case "setblock":
		eng.SetBlockCommand(atoi(f[1]), atoi(f[2]), atoi(f[3]), parseBlock(f[4]))
	case "fill":
		x1, y1, z1, x2, y2, z2 := atoi(f[1]), atoi(f[2]), atoi(f[3]), atoi(f[4]), atoi(f[5]), atoi(f[6])
		id := parseBlock(f[7])
		if x1 > x2 {
			x1, x2 = x2, x1
		}
		if y1 > y2 {
			y1, y2 = y2, y1
		}
		if z1 > z2 {
			z1, z2 = z2, z1
		}
		eng.FillCommand(x1, y1, z1, x2, y2, z2, id)
	default:
		panic("対応していないコマンド: " + c)
	}
}

// compare は、お手本を保存して読み、こちらと比べる。不一致の数を返す。
func compare(rc *rcon, name string, w *flatWorld, ox, oy, oz, now int, eng *fluid.Engine) int {
	must(rc.Cmd("save-all flush"))
	bad := 0
	cells := 0
	type diff struct {
		x, y, z    int
		vanilla, g uint16
	}
	var diffs []diff
	cols := map[[2]int][]uint16{}
	_ = cols
	x1, x2 := ox-halfX, ox+halfX
	z1, z2 := oz-halfZ, oz+halfZ
	for cz := z1 >> 4; cz <= z2>>4; cz++ {
		for cx := x1 >> 4; cx <= x2>>4; cx++ {
			root, err := anvil.ReadChunkNBT(*world, cx, cz)
			if err != nil || root == nil {
				fmt.Printf("  チャンク (%d,%d) を読めない: %v\n", cx, cz, err)
				bad++
				continue
			}
			col, err := anvil.ToColumn(cx, cz, root)
			if err != nil {
				fmt.Printf("  チャンク (%d,%d) の変換に失敗: %v\n", cx, cz, err)
				bad++
				continue
			}
			for z := max(z1, cz*16); z <= min(z2, cz*16+15); z++ {
				for x := max(x1, cx*16); x <= min(x2, cx*16+15); x++ {
					for y := oy + minRel; y <= oy+maxRel; y++ {
						cells++
						v := col.Get(x&15, y, z&15)
						m := w.Get(x, y, z)
						if v != m {
							diffs = append(diffs, diff{x, y, z, v, m})
						}
					}
				}
			}
		}
	}
	status := "一致"
	if len(diffs) > 0 {
		status = fmt.Sprintf("不一致 %d セル", len(diffs))
	}
	fmt.Printf("  t=%-5d %s (比べたセル %d, 液体ティック残り こちら=%d)\n", now, status, cells, eng.Pending())
	if len(diffs) > 0 {
		sort.Slice(diffs, func(i, j int) bool {
			a, b := diffs[i], diffs[j]
			if a.y != b.y {
				return a.y < b.y
			}
			if a.z != b.z {
				return a.z < b.z
			}
			return a.x < b.x
		})
		show := *maxShow
		if *verbose {
			show = len(diffs)
		}
		for i, d := range diffs {
			if i >= show {
				fmt.Printf("    ... ほか %d セル\n", len(diffs)-show)
				break
			}
			fmt.Printf("    (%d,%d,%d) 相対(%d,%d,%d): バニラ=%s  こちら=%s\n", d.x, d.y, d.z, d.x-ox, d.y-oy, d.z-oz, desc(d.vanilla), desc(d.g))
		}
	}
	return len(diffs) + bad
}

func desc(v uint16) string {
	s := &blockstate.States[v]
	n := strings.TrimPrefix(s.Block, "minecraft:")
	if len(s.Props) == 0 {
		return n
	}
	var ps []string
	for k, v := range s.Props {
		ps = append(ps, k+"="+v)
	}
	sort.Strings(ps)
	return n + "[" + strings.Join(ps, ",") + "]"
}
