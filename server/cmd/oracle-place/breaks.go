package main

import (
	"encoding/json"
	"os"
	"sort"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// breakCases は、置いた結果(from の記録)の配置を土台に「支えなどの隣を1つ壊す」ケースを作る。
// 置いた結果の状態は、そのまま「ちゃんと置けている配置」として使う。ブロックごとに数通りだけ選ぶ。
func breakCases(from string) []Case {
	b, err := os.ReadFile(from)
	if err != nil {
		return nil
	}
	rec := map[string]Result{}
	json.Unmarshal(b, &rec)
	type cand struct {
		c   Case
		sig string
		res Result
	}
	byBlock := map[string][]cand{}
	keys := make([]string, 0, len(rec))
	for k := range rec {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		r := rec[k]
		if len(r.Changes) == 0 || len(r.Changes) > 4 {
			continue
		}
		var c Case
		if json.Unmarshal([]byte(k), &c) != nil {
			continue
		}
		var names, parts []string
		skip := false
		for p, v := range r.Changes {
			if contaminated(p) || strings.Contains(v, "concrete_powder") || strings.Contains(v, "anvil") || strings.HasSuffix(strings.SplitN(v, "[", 2)[0], "sand") || strings.HasSuffix(strings.SplitN(v, "[", 2)[0], "gravel") {
				skip = true
			}
			names = append(names, strings.SplitN(v, "[", 2)[0])
			parts = append(parts, p+"="+v)
		}
		if skip {
			continue
		}
		sort.Strings(names)
		sort.Strings(parts)
		bk := strings.Join(names, "+")
		byBlock[bk] = append(byBlock[bk], cand{c, strings.Join(parts, ";"), r})
	}
	var blocks []string
	for k := range byBlock {
		blocks = append(blocks, k)
	}
	sort.Strings(blocks)
	var out []Case
	for _, bk := range blocks {
		cs := byBlock[bk]
		// 状態の違うものを、散らして最大 4 通り
		seen := map[string]bool{}
		var pick []cand
		step := len(cs)/4 + 1
		for i := 0; i < len(cs) && len(pick) < 4; i += step {
			if !seen[strings.SplitN(cs[i].sig, ";", 2)[0]+cs[i].sig] {
				seen[strings.SplitN(cs[i].sig, ";", 2)[0]+cs[i].sig] = true
				pick = append(pick, cs[i])
			}
		}
		for _, p := range pick {
			// 配置: 場面 + 置いた結果
			setup := append([]Block(nil), p.c.Setup...)
			placed := map[[3]int]bool{}
			for pos, v := range p.res.Changes {
				var x, y, z int
				if _, err := fmtSscan(pos, &x, &y, &z); err != nil {
					continue
				}
				if _, ok := blockstate.Parse(v); !ok {
					continue
				}
				setup = append(setup, Block{X: x, Y: y, Z: z, State: v})
				placed[[3]int{x, y, z}] = true
			}
			// 壊す候補:場面のブロックのうち、置いたものの隣
			cand := map[[3]int]bool{}
			for _, sb := range p.c.Setup {
				sb.each(func(x, y, z int) {
					for pp := range placed {
						dx, dy, dz := x-pp[0], y-pp[1], z-pp[2]
						if abs(dx)+abs(dy)+abs(dz) == 1 {
							cand[[3]int{x, y, z}] = true
						}
					}
				})
			}
			var cl [][3]int
			for k := range cand {
				cl = append(cl, k)
			}
			sort.Slice(cl, func(i, j int) bool {
				a, b := cl[i], cl[j]
				if a[1] != b[1] {
					return a[1] < b[1]
				}
				if a[0] != b[0] {
					return a[0] < b[0]
				}
				return a[2] < b[2]
			})
			for _, k := range cl {
				out = append(out, Case{Setup: setup, Break: []int{k[0], k[1], k[2]}})
			}
		}
	}
	return out
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}
