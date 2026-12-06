package ticks

import "testing"

func TestOrder(t *testing.T) {
	q := New[string](nil)
	q.Schedule(0, 0, 0, "a", 0, 2, Normal)
	q.Schedule(1, 0, 0, "b", 0, 1, Normal)
	q.Schedule(2, 0, 0, "c", 0, 2, High)
	q.Schedule(3, 0, 0, "d", 0, 2, Normal)
	q.Schedule(0, 0, 0, "a", 0, 1, Normal) // 重複は捨てる
	var got []string
	run := func(now int64) {
		q.Run(now, 100, nil, func(x, y, z int, s string) { got = append(got, s) })
	}
	run(1)
	run(2)
	if g := join(got); g != "bcad" {
		t.Fatal(g)
	}
}

func TestScheduledDuringRun(t *testing.T) {
	q := New[string](nil)
	q.Schedule(0, 0, 0, "a", 0, 1, Normal)
	n := 0
	q.Run(1, 100, nil, func(x, y, z int, s string) {
		n++
		if q.Has(0, 0, 0, "a") {
			t.Fatal("取り出したあとは予約なし")
		}
		q.Schedule(0, 0, 0, "a", 1, 0, Normal) // delay 0 でもこの tick では走らない
	})
	if n != 1 || !q.Has(0, 0, 0, "a") {
		t.Fatal(n)
	}
	q.Run(2, 100, nil, func(x, y, z int, s string) { n++ })
	if n != 2 {
		t.Fatal(n)
	}
}

func TestWillTickThisTick(t *testing.T) {
	q := New[string](nil)
	q.Schedule(0, 0, 0, "a", 0, 1, Normal)
	q.Schedule(1, 0, 0, "b", 0, 1, Normal)
	q.Run(1, 100, nil, func(x, y, z int, s string) {
		if s == "a" && !q.WillTickThisTick(1, 0, 0, "b") {
			t.Fatal("b は走る予定")
		}
		if s == "b" && q.WillTickThisTick(1, 0, 0, "b") {
			t.Fatal("走り出したら予定ではない")
		}
	})
}

func join(a []string) string {
	s := ""
	for _, v := range a {
		s += v
	}
	return s
}
