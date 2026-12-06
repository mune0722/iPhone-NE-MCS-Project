package command

import "math"

// fastutil の Object2ObjectOpenHashMap の並び順の再現。バニラは目標・スコアの持ち主・チームをこの表に入れていて、
// 一覧(/scoreboard objectives list など)がその並びで出る。キーは文字列だけ。

type fmap struct {
	key     []string
	used    []bool
	n, size int
	maxFill int
	f       float64
	minN    int
}

func newFmap(expected int, f float64) *fmap {
	n := arraySize(expected, f)
	return &fmap{key: make([]string, n), used: make([]bool, n), n: n, f: f, maxFill: maxFillOf(n, f), minN: n}
}

func arraySize(expected int, f float64) int {
	s := int(math.Ceil(float64(expected) / f))
	n := 2
	for n < s {
		n <<= 1
	}
	return n
}

func maxFillOf(n int, f float64) int {
	m := int(math.Ceil(float64(n) * f))
	if m > n-1 {
		m = n - 1
	}
	return m
}

func javaStringHash(s string) int32 {
	var h int32
	for _, c := range utf16Units(s) {
		h = 31*h + int32(c)
	}
	return h
}

func utf16Units(s string) []uint16 {
	var out []uint16
	for _, r := range s {
		if r >= 0x10000 {
			r -= 0x10000
			out = append(out, uint16(0xD800+(r>>10)), uint16(0xDC00+(r&0x3FF)))
		} else {
			out = append(out, uint16(r))
		}
	}
	return out
}

func mixHash(x int32) int32 {
	h := int32(uint32(x) * 0x9E3779B9)
	return h ^ int32(uint32(h)>>16)
}

func (m *fmap) pos(k string, n int) int { return int(mixHash(javaStringHash(k))) & (n - 1) }

func (m *fmap) has(k string) bool {
	p := m.pos(k, m.n)
	for m.used[p] {
		if m.key[p] == k {
			return true
		}
		p = (p + 1) & (m.n - 1)
	}
	return false
}

func (m *fmap) add(k string) {
	p := m.pos(k, m.n)
	for m.used[p] {
		if m.key[p] == k {
			return
		}
		p = (p + 1) & (m.n - 1)
	}
	m.key[p], m.used[p] = k, true
	old := m.size
	m.size++
	if old >= m.maxFill {
		m.rehash(arraySize(m.size+1, m.f))
	}
}

func (m *fmap) rehash(newN int) {
	nk := make([]string, newN)
	nu := make([]bool, newN)
	for i := m.n - 1; i >= 0; i-- {
		if !m.used[i] {
			continue
		}
		p := m.pos(m.key[i], newN)
		for nu[p] {
			p = (p + 1) & (newN - 1)
		}
		nk[p], nu[p] = m.key[i], true
	}
	m.key, m.used, m.n = nk, nu, newN
	m.maxFill = maxFillOf(newN, m.f)
}

func (m *fmap) remove(k string) {
	p := m.pos(k, m.n)
	for m.used[p] {
		if m.key[p] == k {
			m.shift(p)
			m.size--
			if m.n > m.minN && m.size < m.maxFill/4 && m.n > 16 {
				m.rehash(m.n / 2)
			}
			return
		}
		p = (p + 1) & (m.n - 1)
	}
}

func (m *fmap) shift(pos int) {
	mask := m.n - 1
	for {
		last := pos
		pos = (pos + 1) & mask
		for {
			if !m.used[pos] {
				m.used[last] = false
				m.key[last] = ""
				return
			}
			slot := m.pos(m.key[pos], m.n)
			var stay bool
			if last <= pos {
				stay = last >= slot || slot > pos
			} else {
				stay = last >= slot && slot > pos
			}
			if stay {
				break
			}
			pos = (pos + 1) & mask
		}
		m.key[last] = m.key[pos]
		m.used[last] = true
	}
}

// keys は走査の順(表の後ろから前へ)。
func (m *fmap) keys() []string {
	var out []string
	for i := m.n - 1; i >= 0; i-- {
		if m.used[i] {
			out = append(out, m.key[i])
		}
	}
	return out
}

// keysAsc は spliterator(stream)の走査の順(表の前から後ろへ)。
func (m *fmap) keysAsc() []string {
	var out []string
	for i := 0; i < m.n; i++ {
		if m.used[i] {
			out = append(out, m.key[i])
		}
	}
	return out
}

// javaSetOrder は java.util.HashSet<String> の走査の順(表の大きさ cap は 16 から、0.75 を超えるたびに倍)。
func javaSetOrder(members []string, cap int) []string {
	type e struct {
		s   string
		idx int
		seq int
	}
	es := make([]e, len(members))
	for i, s := range members {
		h := javaStringHash(s)
		h ^= int32(uint32(h) >> 16)
		es[i] = e{s, int(h) & (cap - 1), i}
	}
	for i := 1; i < len(es); i++ {
		for j := i; j > 0 && es[j-1].idx > es[j].idx; j-- {
			es[j-1], es[j] = es[j], es[j-1]
		}
	}
	out := make([]string, len(es))
	for i, x := range es {
		out[i] = x.s
	}
	return out
}

func javaSetCap(size, cap int) int {
	if cap < 16 {
		cap = 16
	}
	for size > cap*3/4 {
		cap *= 2
	}
	return cap
}
