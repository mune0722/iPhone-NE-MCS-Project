package rng

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"math"
	"os"
	"testing"
)

// testdata/strict_sincos.txt.gz は java.lang.StrictMath.sin/cos の出力(引数・sin・cos のビット列)。
func TestStrictSinCos(t *testing.T) {
	f, err := os.Open("testdata/strict_sincos.txt.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, _ := gzip.NewReader(f)
	sc := bufio.NewScanner(gz)
	n, bad := 0, 0
	for sc.Scan() {
		var x, s, c int64
		if _, err := fmtSscan(sc.Text(), &x, &s, &c); err != nil {
			t.Fatal(err)
		}
		v := math.Float64frombits(uint64(x))
		if got := math.Float64bits(StrictSin(v)); got != uint64(s) {
			bad++
			if bad < 5 {
				t.Errorf("sin(%v): %x want %x", v, got, uint64(s))
			}
		}
		if got := math.Float64bits(StrictCos(v)); got != uint64(c) {
			bad++
			if bad < 5 {
				t.Errorf("cos(%v): %x want %x", v, got, uint64(c))
			}
		}
		n++
	}
	if n != 20000 || bad != 0 {
		t.Fatalf("n=%d bad=%d", n, bad)
	}
}

func fmtSscan(s string, a ...any) (int, error) { return fmt.Sscan(s, a...) }
