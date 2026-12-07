package command

import (
	"sort"
	"sync"
)

// TimerQueue(net.minecraft.world.level.timers.TimerQueue)。(triggerTime, 連番)順に並び、
// 同じ (名前, 時刻) の予約は無視される。コールバックは function / function_tag の 2 種だけで、
// このサーバーには関数が無くタグは常に空なので、発火しても実行するものは無い。
type timerEvent struct {
	trigger int64
	seq     int64
	id      string
	tag     bool // callback が function_tag
	name    string
}

type TimerQueue struct {
	mu     sync.Mutex
	events []timerEvent
	next   int64
}

// Timers は唯一のキュー(サーバー全体で 1 つ)。
var Timers = &TimerQueue{}

// Schedule は TimerQueue.schedule。同じ (id, 時刻) が既にあれば何もしない。
func (q *TimerQueue) Schedule(id string, trigger int64, tag bool, name string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, e := range q.events {
		if e.id == id && e.trigger == trigger {
			return
		}
	}
	q.events = append(q.events, timerEvent{trigger, q.next, id, tag, name})
	q.next++
	q.sort()
}

func (q *TimerQueue) sort() {
	sort.SliceStable(q.events, func(i, j int) bool {
		a, b := q.events[i], q.events[j]
		if a.trigger != b.trigger {
			return a.trigger < b.trigger
		}
		return a.seq < b.seq
	})
}

// Remove は TimerQueue.remove(消した数を返す)。
func (q *TimerQueue) Remove(id string) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := 0
	out := q.events[:0]
	for _, e := range q.events {
		if e.id == id {
			n++
			continue
		}
		out = append(out, e)
	}
	q.events = out
	return n
}

// Tick は triggerTime <= gameTime のイベントを取り出す(TimerQueue.tick)。
func (q *TimerQueue) Tick(gameTime int64) {
	q.mu.Lock()
	defer q.mu.Unlock()
	i := 0
	for i < len(q.events) && q.events[i].trigger <= gameTime {
		i++
	}
	q.events = q.events[i:]
}

// Pack は scheduled_events.dat の events(Event.Packed: id / trigger_time / callback)。
func (q *TimerQueue) Pack() []any {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]any, 0, len(q.events))
	for _, e := range q.events {
		typ := "function"
		if e.tag {
			typ = "function_tag"
		}
		out = append(out, map[string]any{"id": e.id, "trigger_time": e.trigger,
			"callback": map[string]any{"type": typ, "id": e.name}})
	}
	return out
}

// Unpack は読み込み。
func (q *TimerQueue) Unpack(list []any) {
	q.mu.Lock()
	q.events, q.next = nil, 0
	q.mu.Unlock()
	for _, v := range list {
		m, _ := v.(map[string]any)
		cb, _ := m["callback"].(map[string]any)
		id, _ := m["id"].(string)
		t, ok := m["trigger_time"].(int64)
		typ, _ := cb["type"].(string)
		name, _ := cb["id"].(string)
		if !ok || id == "" {
			continue
		}
		q.Schedule(id, t, typ == "function_tag" || typ == "minecraft:function_tag", name)
	}
}
