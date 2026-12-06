package server

import (
	"bufio"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

// testdata/sky_oracle.txt は tools/bed-oracle/SkyOracle.java(バニラの EnvironmentAttributeSystem)の出力。
func TestSkyDarkenOracle(t *testing.T) {
	f, err := os.Open("testdata/sky_oracle.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		p := strings.Fields(sc.Text())
		ticks, _ := strconv.ParseInt(p[0], 10, 64)
		r, _ := strconv.ParseFloat(p[1], 32)
		th, _ := strconv.ParseFloat(p[2], 32)
		bits, _ := strconv.ParseUint(p[3], 10, 32)
		dark, _ := strconv.Atoi(p[5])
		v := skyLightLevel(ticks, float32(r), float32(th))
		if math.Float32bits(v) != uint32(bits) {
			t.Fatalf("%s: 明るさ %v(bits %d)、バニラは bits %d", sc.Text(), v, math.Float32bits(v), bits)
		}
		if got := skyDarkenAt(ticks, float32(r), float32(th)); got != dark {
			t.Fatalf("%s: skyDarken %d", sc.Text(), got)
		}
		n++
	}
	if n < 2000 {
		t.Fatalf("行が少ない: %d", n)
	}
}
