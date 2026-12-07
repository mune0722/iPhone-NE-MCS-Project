package structure

// fastutil の LongOpenHashSet の反復順(バニラの STRUCTURE_REFERENCES は LongOpenHashSet で、
// startsForStructure はその反復順に開始を返す。同じ種類の開始が複数あるとき、置く順(=乱数の使い方)が変わる)。

const longPhi = -7046029254386353131 // 0x9E3779B97F4A7C15

func hashMix(x int64) int32 {
	h := x * longPhi
	h ^= int64(uint64(h) >> 32)
	return int32(h ^ int64(uint64(h)>>16))
}

func arraySize(expected int, f float64) int {
	need := int(float64(expected)/f + 0.9999999)
	n := 1
	for n < need {
		n <<= 1
	}
	if n < 2 {
		n = 2
	}
	return n
}

func maxFill(n int, f float64) int {
	m := int(float64(n)*f + 0.9999999)
	if m > n-1 {
		m = n - 1
	}
	return m
}

// longOpenHashOrder は keys を new LongOpenHashSet() に順に add したあとの反復順を返す(重複は 1 つにまとめる)。
func longOpenHashOrder(keys []int64) []int64 {
	const f = 0.75
	n := arraySize(16, f)
	mask := n - 1
	fill := maxFill(n, f)
	key := make([]int64, n+1)
	size := 0
	containsNull := false
	for _, k := range keys {
		if k == 0 {
			if containsNull {
				continue
			}
			containsNull = true
		} else {
			pos := int(hashMix(k)) & mask
			dup := false
			for key[pos] != 0 {
				if key[pos] == k {
					dup = true
					break
				}
				pos = (pos + 1) & mask
			}
			if dup {
				continue
			}
			key[pos] = k
		}
		size++
		if size-1 >= fill {
			// rehash(arraySize(size + 1, f)): 古い表を上から順に入れ直す
			nn := arraySize(size+1, f)
			nmask := nn - 1
			nk := make([]int64, nn+1)
			for i := n - 1; i >= 0; i-- {
				if key[i] == 0 {
					continue
				}
				pos := int(hashMix(key[i])) & nmask
				for nk[pos] != 0 {
					pos = (pos + 1) & nmask
				}
				nk[pos] = key[i]
			}
			key, n, mask = nk, nn, nmask
			fill = maxFill(n, f)
		}
	}
	var out []int64
	if containsNull {
		out = append(out, 0)
	}
	for i := n - 1; i >= 0; i-- {
		if key[i] != 0 {
			out = append(out, key[i])
		}
	}
	return out
}
