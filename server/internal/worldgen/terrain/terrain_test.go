package terrain

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type oracleChunk struct {
	cx, cz int32
	cols   [256]string // z*16+x、y=-64 から 319 へ。A/S/W/L(流体の更新予約は小文字)
}

// loadOracle は tools/worldgen-oracle の AquiferOracle の出力(列ごとの区間符号化 + gzip)を読む。
func loadOracle(t testing.TB, path string) []oracleChunk {
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var out []oracleChunk
	sc := bufio.NewScanner(gz)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	col := 0
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "# ") {
			var c oracleChunk
			fmt.Sscanf(line, "# %d %d", &c.cx, &c.cz)
			out = append(out, c)
			col = 0
			continue
		}
		var sb strings.Builder
		for i := 0; i < len(line); {
			ch := line[i]
			j := i + 1
			for j < len(line) && line[j] >= '0' && line[j] <= '9' {
				j++
			}
			n, _ := strconv.Atoi(line[i+1 : j])
			sb.WriteString(strings.Repeat(string(ch), n))
			i = j
		}
		out[len(out)-1].cols[col] = sb.String()
		col++
	}
	return out
}

func blockLetter(b Block) byte { return "ASWL"[b] }

// TestOracleParity はバニラ(Beardifier なし・Blender.empty() の NoiseChunk で doFill 相当)の全ブロックと一致するか。
func TestOracleParity(t *testing.T) {
	files, _ := filepath.Glob("testdata/aquifer_*.txt.gz")
	if len(files) == 0 {
		t.Fatal("fixture がない")
	}
	for _, f := range files {
		seed, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "aquifer_"), ".txt.gz"), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(fmt.Sprint("seed", seed), func(t *testing.T) { checkOracle(t, seed, loadOracle(t, f)) })
	}
}

func checkOracle(t *testing.T, seed int64, chunks []oracleChunk) {
	if len(chunks) == 0 {
		t.Fatal("fixture が空")
	}
	g := New(seed)
	for _, oc := range chunks {
		ch := g.Fill(oc.cx, oc.cz)
		sched := map[int32]bool{}
		for _, i := range ch.Scheduled {
			sched[i] = true
		}
		var bad, total int
		counts := map[byte]int{}
		for z := 0; z < 16; z++ {
			for x := 0; x < 16; x++ {
				want := oc.cols[z*16+x]
				if len(want) != Height {
					t.Fatalf("fixture の列の長さが %d", len(want))
				}
				for y := 0; y < Height; y++ {
					i := y*256 + z*16 + x
					got := blockLetter(ch.Blocks[i])
					if sched[int32(i)] {
						got += 'a' - 'A'
					}
					total++
					counts[want[y]]++
					if got != want[y] {
						bad++
						if bad <= 8 {
							t.Errorf("chunk (%d,%d) (%d,%d,%d): got %c want %c", oc.cx, oc.cz, x, y+MinY, z, got, want[y])
						}
					}
				}
			}
		}
		t.Logf("chunk (%d,%d): %d ブロック中 %d 不一致 (内訳 %v)", oc.cx, oc.cz, total, bad, counts)
	}
}

func BenchmarkFill(b *testing.B) {
	g := New(12345)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g.Fill(int32(i%7)*3, int32(i%5)*5)
	}
}

// TestFillTime は 1 チャンクの生成時間の目安をログに出す。
func TestFillTime(t *testing.T) {
	g := New(12345)
	g.Fill(0, 0)
	start := time.Now()
	const n = 8
	for i := int32(0); i < n; i++ {
		g.Fill(100+i, 200)
	}
	t.Logf("1 チャンク平均 %v", time.Since(start)/n)
}
