// oracle-light は、バニラ 26.3 が実際に計算した光(保存された SkyLight/BlockLight)と、
// 自作の区画バッチ方式(形による遮り込み)の光を突き合わせる。
//
//	go run ./cmd/oracle-light -world /home/claude/oracle-light/world -rcon 127.0.0.1:25703 -seed 1
//
// バニラのワールドに rcon で形のあるブロックをばらまき、save-all flush して保存を読み、
// ブロックだけ取り込んで自作で光を計算し直し、全セルを比べる。
package main

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/anvil"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/level"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/lightnet"
)

var dumpXZ, probeS string
var cLo, cHi int

func stateString(id uint16) string {
	s := &blockstate.States[id]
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

func main() {
	world := flag.String("world", "/home/claude/oracle-light/world", "バニラのワールド")
	rconAddr := flag.String("rcon", "127.0.0.1:25703", "バニラの rcon")
	seed := flag.Int64("seed", 1, "ばらまきの乱数")
	rounds := flag.Int("rounds", 1, "何回ばらまいて比べるか(2回目以降は壊す・置き換えも)")
	onlyCompare := flag.Bool("compare-only", false, "ばらまかず、保存されているものを比べるだけ")
	pieces := flag.Int("n", 120, "ばらまく場面の数")
	show := flag.Int("show", 12, "不一致を何件まで表示するか")
	scene := flag.String("scene", "", "ファイル(各行: x y z 状態 / 'clear x0 y0 z0 x1 y1 z1')のブロックを置いて比べる")
	probe := flag.String("probe", "", "x,y,z;x,y,z... の光(自作/バニラ)を表示する")
	flag.IntVar(&cLo, "clo", -1, "取り込むチャンクの最小(x,z 共通)")
	flag.IntVar(&cHi, "chi", 5, "取り込むチャンクの最大(x,z 共通)")
	dump := flag.String("dump", "", "x,z を指定すると、その柱の状態と光(自作/バニラ)を上から表示する")
	flag.Parse()
	dumpXZ = *dump
	probeS = *probe

	r := rand.New(rand.NewSource(*seed))
	var shaped []uint16
	for i := range blockstate.States {
		if !blockstate.ShapeFree(uint16(i)) {
			shaped = append(shaped, uint16(i))
		}
	}
	id := func(n string) uint16 { v, _ := blockstate.ID(n, nil); return uint16(v) }
	torch, glow, stone := id("minecraft:torch"), id("minecraft:glowstone"), id("minecraft:stone")
	pick := func() uint16 { return shaped[r.Intn(len(shaped))] }

	rc, err := DialRcon(*rconAddr, "test")
	if err != nil {
		fmt.Println("rcon:", err)
		os.Exit(1)
	}
	cmds := 0
	set := func(x, y, z int, v uint16) {
		rc.Cmd(fmt.Sprintf("setblock %d %d %d %s", x, y, z, stateString(v)))
		cmds++
	}
	if *scene != "" {
		data, err := os.ReadFile(*scene)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		rc.Cmd(fmt.Sprintf("forceload add %d %d %d %d", (cLo)*16, (cLo)*16, (cHi+1)*16-1, (cHi+1)*16-1))
		time.Sleep(3 * time.Second)
		for _, ln := range strings.Split(string(data), "\n") {
			ln = strings.TrimSpace(ln)
			if ln == "" || strings.HasPrefix(ln, "#") {
				continue
			}
			if strings.HasPrefix(ln, "clear ") {
				f := strings.Fields(ln)
				rc.Cmd(fmt.Sprintf("fill %s %s %s %s %s %s minecraft:air", f[1], f[2], f[3], f[4], f[5], f[6]))
				continue
			}
			rc.Cmd("setblock " + ln)
		}
		time.Sleep(4 * time.Second)
		rc.Cmd("save-all flush")
		time.Sleep(2 * time.Second)
		ok := compare(*world, *show, "場面")
		if !ok {
			os.Exit(1)
		}
		return
	}
	if !*onlyCompare {
		for _, c := range []string{"gamerule random_tick_speed 0", "gamerule spawn_mobs false", "forceload add -16 -16 80 80"} {
			rc.Cmd(c)
		}
		time.Sleep(3 * time.Second)
		// 地面の高さ(スーパーフラットは y=-61 が草ブロック)
		const ground = -61
		const x0, z0, w = 8, 8, 48 // この範囲の中にばらまく
		for round := 0; round < *rounds; round++ {
			if round == 0 {
				for i := 0; i < *pieces; i++ {
					x, z := x0+6+r.Intn(w-12), z0+6+r.Intn(w-12)
					h := ground
					switch i % 6 {
					case 0:
						for k := 0; k < 12; k++ {
							set(x+r.Intn(3)-1, h+1+r.Intn(4), z+r.Intn(3)-1, pick())
						}
					case 1:
						set(x, h+1+r.Intn(3), z, torch)
					case 2:
						set(x, h+1+r.Intn(5), z, glow)
					case 3:
						y := h + 2 + r.Intn(3)
						for dx := -3; dx <= 3; dx++ {
							for dz := -3; dz <= 3; dz++ {
								if r.Intn(8) != 0 {
									set(x+dx, y, z+dz, pick())
								}
							}
						}
					case 4:
						for dx := -2; dx <= 2; dx++ {
							for dy := 0; dy <= 4; dy++ {
								for dz := -2; dz <= 2; dz++ {
									if dx == -2 || dx == 2 || dz == -2 || dz == 2 || dy == 0 || dy == 4 {
										set(x+dx, h+1+dy, z+dz, stone)
									} else if r.Intn(3) == 0 {
										set(x+dx, h+1+dy, z+dz, pick())
									}
								}
							}
						}
						set(x, h+3, z, torch)
					case 5:
						set(x, h+1+r.Intn(3), z, pick())
					}
				}
			} else {
				for i := 0; i < 150; i++ {
					x, z := x0+2+r.Intn(w-4), z0+2+r.Intn(w-4)
					y := ground + 1 + r.Intn(7)
					if r.Intn(2) == 0 {
						rc.Cmd(fmt.Sprintf("setblock %d %d %d minecraft:air", x, y, z))
					} else {
						set(x, y, z, pick())
					}
				}
			}
			time.Sleep(4 * time.Second)
			rc.Cmd("save-all flush")
			time.Sleep(2 * time.Second)
			fmt.Printf("ラウンド %d: setblock %d 回\n", round, cmds)
			if !compare(*world, *show, fmt.Sprintf("ラウンド %d", round)) {
				os.Exit(1)
			}
		}
		return
	}
	rc.Cmd("save-all flush")
	time.Sleep(2 * time.Second)
	if !compare(*world, *show, "保存") {
		os.Exit(1)
	}
}

// compare はバニラの保存を読み、ブロックだけ取り込んで自作で光を計算し直し、全セルを比べる。
func compare(world string, show int, label string) bool {
	l := level.New("", 0)
	vanilla := map[[2]int]*chunk.Column{}
	lo, hi := cLo, cHi // 取り込むチャンクの範囲(外側は自作では壁扱い)
	for cz := lo; cz <= hi; cz++ {
		for cx := lo; cx <= hi; cx++ {
			root, err := anvil.ReadChunkNBT(world, cx, cz)
			if err != nil || root == nil {
				fmt.Println("チャンクが読めない", cx, cz, err)
				return false
			}
			col, err := anvil.ToColumn(cx, cz, root)
			if err != nil {
				fmt.Println(cx, cz, err)
				return false
			}
			vanilla[[2]int{cx, cz}] = col
			mine := chunk.New(cx, cz)
			for y := chunk.MinY; y < chunk.MinY+chunk.Height; y++ {
				for z := 0; z < 16; z++ {
					for x := 0; x < 16; x++ {
						if v := col.Get(x, y, z); v != 0 {
							mine.Set(x, y, z, v)
						}
					}
				}
			}
			l.Adopt(mine)
		}
	}
	batches := 0
	for i := 0; i < 20000 && l.PendingLight() > 0; i++ {
		_, st, err := l.LightStep(lightnet.CPU{}, 32, 1)
		if err != nil {
			fmt.Println(err)
			return false
		}
		batches += st.Batches
	}
	if l.PendingLight() > 0 {
		fmt.Println("収束しない")
		return false
	}
	// 比べるのは、外側の 1 チャンクを除いた内側(外側は壁扱いの影響がある)
	bad, total, shaped := 0, 0, 0
	badSky, badBlk := 0, 0
	for cz := lo + 1; cz < hi; cz++ {
		for cx := lo + 1; cx < hi; cx++ {
			v, m := vanilla[[2]int{cx, cz}], l.Peek(cx, cz)
			for si, vs := range v.Sections {
				if vs == nil {
					continue
				}
				ms := m.Sections[si]
				for ly := 0; ly < 16; ly++ {
					for lz := 0; lz < 16; lz++ {
						for lx := 0; lx < 16; lx++ {
							vsky, vblk := vs.Light(lx, ly, lz)
							msky, mblk := byte(15), byte(0)
							if ms != nil {
								msky, mblk = ms.Light(lx, ly, lz)
							}
							total++
							if !blockstate.ShapeFree(vs.Get(lx, ly, lz)) {
								shaped++
							}
							if vsky != msky || vblk != mblk {
								if vsky != msky {
									badSky++
								}
								if vblk != mblk {
									badBlk++
								}
								if bad < show {
									x, y, z := cx*16+lx, si*16+ly+chunk.MinY, cz*16+lz
									fmt.Printf("  不一致 (%d,%d,%d) 空 自作%d/バニラ%d ブロック 自作%d/バニラ%d  状態=%s 上=%s 下=%s\n", x, y, z, msky, vsky, mblk, vblk,
										stateString(vs.Get(lx, ly, lz)), nb(v, cx, cz, lx, si*16+ly+chunk.MinY+1, lz), nb(v, cx, cz, lx, si*16+ly+chunk.MinY-1, lz))
								}
								bad++
							}
						}
					}
				}
			}
		}
	}
	if dumpXZ != "" {
		var dx, dz int
		fmt.Sscanf(dumpXZ, "%d,%d", &dx, &dz)
		cx, cz, lx, lz := dx>>4, dz>>4, dx&15, dz&15
		v, m := vanilla[[2]int{cx, cz}], l.Peek(cx, cz)
		for y := -50; y >= -62; y-- {
			vs, ms := v.Sections[(y-chunk.MinY)>>4], m.Sections[(y-chunk.MinY)>>4]
			vsky, vblk := vs.Light(lx, y&15, lz)
			msky, mblk := ms.Light(lx, y&15, lz)
			fmt.Printf("  y=%d 空 自作%d/バニラ%d 光 自作%d/バニラ%d %s\n", y, msky, vsky, mblk, vblk, stateString(v.Get(lx, y, lz)))
		}
	}
	if dumpXZ != "" && strings.Contains(dumpXZ, "@") {
	}
	if probeS != "" {
		for _, p := range strings.Split(probeS, ";") {
			var x, y, z int
			fmt.Sscanf(p, "%d,%d,%d", &x, &y, &z)
			cx, cz := x>>4, z>>4
			vs, ms := vanilla[[2]int{cx, cz}].Sections[(y-chunk.MinY)>>4], l.Peek(cx, cz).Sections[(y-chunk.MinY)>>4]
			vsky, vblk := vs.Light(x&15, y&15, z&15)
			msky, mblk := ms.Light(x&15, y&15, z&15)
			fmt.Printf("  (%d,%d,%d) 空 自作%d/バニラ%d 光 自作%d/バニラ%d %s\n", x, y, z, msky, vsky, mblk, vblk, stateString(vanilla[[2]int{cx, cz}].Get(x&15, y, z&15)))
			for _, o := range [][3]int{{0, 1, 0}, {0, -1, 0}, {1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 0, -1}} {
				nx, ny, nz := x+o[0], y+o[1], z+o[2]
				ncx, ncz := nx>>4, nz>>4
				v1 := vanilla[[2]int{ncx, ncz}].Sections[(ny-chunk.MinY)>>4]
				m1 := l.Peek(ncx, ncz).Sections[(ny-chunk.MinY)>>4]
				a, b := v1.Light(nx&15, ny&15, nz&15)
				c, d := m1.Light(nx&15, ny&15, nz&15)
				fmt.Printf("      隣 %v 空 自作%d/バニラ%d 光 自作%d/バニラ%d %s\n", o, c, a, d, b, stateString(vanilla[[2]int{ncx, ncz}].Get(nx&15, ny, nz&15)))
			}
		}
	}
	fmt.Printf("%s: 比べたセル %d(うち形のあるブロック %d)、不一致 %d(空 %d、ブロック %d)、バッチ %d 回\n", label, total, shaped, bad, badSky, badBlk, batches)
	return bad == 0
}

func nb(c *chunk.Column, cx, cz, lx, y, lz int) string {
	if y < chunk.MinY || y >= chunk.MinY+chunk.Height {
		return "-"
	}
	return stateString(c.Get(lx, y, lz))
}
