package noise

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// testdata/vanilla.txt は tools/worldgen-oracle/NoiseOracle.java でバニラ 26.3 から書き出した値。

func points() [][3]float64 {
	p := rng.NewLegacy(42) // java.util.Random(42)
	pts := make([][3]float64, 64)
	for i := range pts {
		s := 1.0
		switch {
		case i >= 48:
			s = 3.0e7
		case i >= 32:
			s = 10000
		case i >= 16:
			s = 100
		}
		a := (p.NextDouble() - 0.5) * s
		b := (p.NextDouble() - 0.5) * s
		c := (p.NextDouble() - 0.5) * s
		pts[i] = [3]float64{a, b, c}
	}
	pts[0] = [3]float64{0, 0, 0}
	pts[1] = [3]float64{1.5, -2.25, 3.75}
	return pts
}

func rngLine(r rng.Source, kind string) string {
	switch {
	case kind == "long":
		return strconv.FormatInt(r.NextLong(), 10)
	case strings.HasPrefix(kind, "int") && kind != "int":
		b, _ := strconv.Atoi(kind[3:])
		return strconv.Itoa(int(r.NextIntN(int32(b))))
	case kind == "int":
		return strconv.Itoa(int(r.NextInt()))
	case kind == "double":
		return strconv.FormatInt(int64(math.Float64bits(r.NextDouble())), 10)
	case kind == "float":
		return strconv.Itoa(int(int32(math.Float32bits(r.NextFloat()))))
	case kind == "bool":
		return strconv.FormatBool(r.NextBoolean())
	case kind == "gauss":
		return strconv.FormatInt(int64(math.Float64bits(r.NextGaussian())), 10)
	}
	panic(kind)
}

func TestVanillaParity(t *testing.T) {
	f, err := os.Open("testdata/vanilla.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	pts := points()
	sources := map[string]rng.Source{}
	perlins := map[int64]*Perlin{}
	normals := map[string]*Normal{}
	fails, n := 0, 0
	check := func(line, got, want string) {
		n++
		if got != want {
			fails++
			if fails <= 20 {
				t.Errorf("%s: got %s", line, got)
			}
		}
	}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		fs := strings.Fields(line)
		switch fs[0] {
		case "xoro", "legacy", "xoro_at", "xoro_hash", "legacy_at", "legacy_hash", "xoro_fork":
			key := fs[0] + " " + fs[1]
			r, ok := sources[key]
			if !ok {
				s, _ := strconv.ParseInt(fs[1], 10, 64)
				switch fs[0] {
				case "xoro":
					r = rng.NewXoroshiro(s)
				case "legacy":
					r = rng.NewLegacy(s)
				case "xoro_at":
					r = rng.NewXoroshiro(s).ForkPositional().At(17, -64, -300)
				case "xoro_hash":
					r = rng.NewXoroshiro(s).ForkPositional().FromHashOf("minecraft:continentalness")
				case "legacy_at":
					r = rng.NewLegacy(s).ForkPositional().At(17, -64, -300)
				case "legacy_hash":
					r = rng.NewLegacy(s).ForkPositional().FromHashOf("minecraft:continentalness")
				case "xoro_fork":
					r = rng.NewXoroshiro(s).Fork()
				}
				sources[key] = r
			}
			got := rngLine(r, fs[2])
			if fs[2] == "gauss" && got != fs[3] {
				// バニラは Math.log(JIT 組込み、CPU 依存)を使うので末尾 1ulp の差は許す
				g, _ := strconv.ParseInt(got, 10, 64)
				w, _ := strconv.ParseInt(fs[3], 10, 64)
				if g-w == 1 || w-g == 1 {
					got = fs[3]
				}
			}
			check(line, got, fs[3])
		case "perlin":
			s, _ := strconv.ParseInt(fs[1], 10, 64)
			p, ok := perlins[s]
			if !ok {
				p = NewPerlin(rng.NewXoroshiro(s))
				perlins[s] = p
			}
			i, _ := strconv.Atoi(fs[2])
			check(line, fmt.Sprint(int32(math.Float32bits(p.Get(pts[i][0], pts[i][1], pts[i][2])))), fs[3])
		case "range", "normal":
			key := fs[1] + " " + fs[2]
			nn, ok := normals[key]
			if !ok {
				b, ok := data.Get("noise/" + fs[1])
				if !ok {
					t.Fatal("no noise", fs[1])
				}
				var p Params
				if err := json.Unmarshal(b, &p); err != nil {
					t.Fatal(err)
				}
				s, _ := strconv.ParseInt(fs[2], 10, 64)
				nn = NewNormal(rng.NewXoroshiro(s), p)
				normals[key] = nn
			}
			if fs[0] == "range" {
				check(line, fmt.Sprint(int32(math.Float32bits(nn.Max))), fs[3])
			} else {
				i, _ := strconv.Atoi(fs[3])
				check(line, fmt.Sprint(int32(math.Float32bits(nn.Get(pts[i][0], pts[i][1], pts[i][2])))), fs[4])
			}
		}
	}
	t.Logf("%d checks, %d mismatches", n, fails)
}
