// Package feature はバニラ 26.3 の地物の配置(ChunkGenerator.applyBiomeDecoration)を再現する。
package feature

import (
	"encoding/json"
	"sort"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
)

type fdata struct {
	index, step int
	feature     string
}

func less(a, b fdata) bool {
	if a.step != b.step {
		return a.step < b.step
	}
	return a.index < b.index
}

// BiomeFeatures はバイオームの features(ステップごとの placed_feature 名)。
func BiomeFeatures(biome string) [][]string {
	raw, ok := data.Get("biome/" + trimNS(biome))
	if !ok {
		return nil
	}
	var b struct {
		Features [][]string `json:"features"`
	}
	if err := json.Unmarshal(raw, &b); err != nil {
		panic(err)
	}
	return b.Features
}

func trimNS(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == ':' {
			return s[i+1:]
		}
	}
	return s
}

// SortSteps は FeatureSorter.buildFeaturesPerStep(全バイオームの並びを矛盾なくまとめた、ステップごとの地物の順)。
func SortSteps(biomes []string) [][]string {
	idx := map[string]int{}
	next := 0
	key := func(d fdata) [2]int { return [2]int{d.step, d.index} }
	nodes := map[[2]int]fdata{}
	edges := map[[2]int]map[[2]int]bool{}
	maxSteps := 0
	for _, b := range biomes {
		steps := BiomeFeatures(b)
		maxSteps = max(maxSteps, len(steps))
		var list []fdata
		for j, step := range steps {
			for _, f := range step {
				i, ok := idx[f]
				if !ok {
					i = next
					idx[f] = i
					next++
				}
				list = append(list, fdata{i, j, f})
			}
		}
		for k, d := range list {
			kk := key(d)
			nodes[kk] = d
			if edges[kk] == nil {
				edges[kk] = map[[2]int]bool{}
			}
			if k < len(list)-1 {
				edges[kk][key(list[k+1])] = true
			}
		}
	}
	sorted := func(m map[[2]int]bool) []fdata {
		var out []fdata
		for k := range m {
			out = append(out, nodes[k])
		}
		sort.Slice(out, func(i, j int) bool { return less(out[i], out[j]) })
		return out
	}
	all := map[[2]int]bool{}
	for k := range nodes {
		all[k] = true
	}
	done := map[[2]int]bool{}
	inProgress := map[[2]int]bool{}
	var order []fdata
	var dfs func(d fdata) bool
	dfs = func(d fdata) bool {
		k := key(d)
		if done[k] {
			return false
		}
		if inProgress[k] {
			return true
		}
		inProgress[k] = true
		for _, n := range sorted(edges[k]) {
			if dfs(n) {
				return true
			}
		}
		delete(inProgress, k)
		done[k] = true
		order = append(order, d)
		return false
	}
	for _, d := range sorted(all) {
		if !done[key(d)] && dfs(d) {
			panic("feature: 地物の順に循環がある")
		}
	}
	for i, j := 0, len(order)-1; i < j; i, j = i+1, j-1 {
		order[i], order[j] = order[j], order[i]
	}
	out := make([][]string, maxSteps)
	for _, d := range order {
		out[d.step] = append(out[d.step], d.feature)
	}
	return out
}
