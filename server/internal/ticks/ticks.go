// Package ticks は、バニラの LevelTicks(スケジュールされたブロック・液体のティック)と同じ順序で動く予約の列。
//
// 並び順は ScheduledTick.DRAIN_ORDER:実行時刻(triggerTick)→ 優先度(TickPriority)→ 予約の通し番号(subTickOrder)。
// 通し番号はレベル全体で 1 つ(ServerLevel.subTickCount)なので、ブロックと液体の列で Counter を共有する。
package ticks

import "container/heap"

// Priority は TickPriority の序数(EXTREMELY_HIGH=-3 ... NORMAL=0 ... EXTREMELY_LOW=3)。
type Priority int

const (
	ExtremelyHigh Priority = -3
	VeryHigh      Priority = -2
	High          Priority = -1
	Normal        Priority = 0
	Low           Priority = 1
	VeryLow       Priority = 2
	ExtremelyLow  Priority = 3
)

// Counter は subTickOrder の通し番号。ブロックの列と液体の列で同じものを使う。
type Counter struct{ n int64 }

func (c *Counter) next() int64 { v := c.n; c.n++; return v }

type key[T comparable] struct {
	x, y, z int32
	t       T
}

// Tick は予約された 1 件。
type Tick[T comparable] struct {
	X, Y, Z int
	Type    T
	At      int64 // triggerTick
	Prio    Priority
	Sub     int64 // subTickOrder
}

type pq[T comparable] []Tick[T]

func less[T comparable](a, b Tick[T]) bool {
	if a.At != b.At {
		return a.At < b.At
	}
	if a.Prio != b.Prio {
		return a.Prio < b.Prio
	}
	return a.Sub < b.Sub
}

func (h pq[T]) Len() int           { return len(h) }
func (h pq[T]) Less(i, j int) bool { return less(h[i], h[j]) }
func (h pq[T]) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *pq[T]) Push(x any)        { *h = append(*h, x.(Tick[T])) }
func (h *pq[T]) Pop() any {
	o := *h
	n := len(o)
	v := o[n-1]
	*h = o[:n-1]
	return v
}

// Queue は LevelTicks<T>。
type Queue[T comparable] struct {
	Counter *Counter
	q       pq[T]
	has     map[key[T]]struct{} // LevelChunkTicks.ticksPerPosition:まだ取り出していない予約(位置と種類が同じなら 1 件だけ)
	running map[key[T]]struct{} // toRunThisTickSet:いまの tick で走らせる予定のもの
}

// New は列を作る。c を nil にすると専用の通し番号を持つ。
func New[T comparable](c *Counter) *Queue[T] {
	if c == nil {
		c = &Counter{}
	}
	return &Queue[T]{Counter: c, has: map[key[T]]struct{}{}, running: map[key[T]]struct{}{}}
}

// Schedule は LevelTicks.schedule(createTick(pos, type, delay, priority))。
// 同じ位置・同じ種類がまだ取り出されていなければ何もしない(通し番号も進めない)。
// 通し番号は ScheduledTick を作るときに進むので、重複で捨てられる場合も 1 つ進む。
func (q *Queue[T]) Schedule(x, y, z int, t T, now int64, delay int, prio Priority) bool {
	sub := q.Counter.next()
	k := key[T]{int32(x), int32(y), int32(z), t}
	if _, ok := q.has[k]; ok {
		return false
	}
	q.has[k] = struct{}{}
	heap.Push(&q.q, Tick[T]{X: x, Y: y, Z: z, Type: t, At: now + int64(delay), Prio: prio, Sub: sub})
	return true
}

// Has は LevelTicks.hasScheduledTick(pos, type)。
func (q *Queue[T]) Has(x, y, z int, t T) bool {
	_, ok := q.has[key[T]{int32(x), int32(y), int32(z), t}]
	return ok
}

// WillTickThisTick は LevelTicks.willTickThisTick(pos, type):いまの tick で走る予定(まだ走っていない)か。
func (q *Queue[T]) WillTickThisTick(x, y, z int, t T) bool {
	_, ok := q.running[key[T]{int32(x), int32(y), int32(z), t}]
	return ok
}

// Count は予約の数(LevelTicks.count)。
func (q *Queue[T]) Count() int { return len(q.q) }

// Run は LevelTicks.tick(now, max, consumer):時刻の来た予約を DRAIN_ORDER で最大 max 件集めてから順に走らせる。
// 走らせている間に予約したものは、delay が 0 でもこの tick では走らない(集めたあとだから)。
// ok が false を返す位置(読み込まれていないチャンク)の予約は取り出さずに残す。ok が nil なら全部走らせる。
func (q *Queue[T]) Run(now int64, max int, ok func(x, z int) bool, fn func(x, y, z int, t T)) int {
	var batch []Tick[T]
	var keep []Tick[T]
	for len(q.q) > 0 && q.q[0].At <= now && len(batch) < max {
		t := heap.Pop(&q.q).(Tick[T])
		if ok != nil && !ok(t.X, t.Z) {
			keep = append(keep, t)
			continue
		}
		k := key[T]{int32(t.X), int32(t.Y), int32(t.Z), t.Type}
		delete(q.has, k)
		q.running[k] = struct{}{}
		batch = append(batch, t)
	}
	for _, t := range keep {
		heap.Push(&q.q, t)
	}
	for _, t := range batch {
		delete(q.running, key[T]{int32(t.X), int32(t.Y), int32(t.Z), t.Type})
		fn(t.X, t.Y, t.Z, t.Type)
	}
	for k := range q.running {
		delete(q.running, k)
	}
	return len(batch)
}
