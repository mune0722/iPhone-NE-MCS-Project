package mob

import "testing"

// 平地・壁・段差のある世界で、経路を作って実際に歩いて着く。
func TestNavigationWalk(t *testing.T) {
	w := newFlat()
	stone := w.stone
	// x=5 に高さ 2 の壁(z=-1..1)。回り込む必要がある。
	for z := -1; z <= 1; z++ {
		for y := 64; y <= 65; y++ {
			w.extra[[3]int{5, y, z}] = stone
		}
	}
	// x=8 に高さ 1 の段(登れる)
	for z := -10; z <= 10; z++ {
		w.extra[[3]int{8, 64, z}] = stone
	}
	m := newPig(w)
	m.Goals = newGoalSelector() // 経路だけを試す(散歩などの Goal を外す)
	m.SetPos(0.5, 64, 0.5)
	m.OnGround = true
	m.Nav.SetCanFloat(true)
	p := m.Nav.CreatePathTo(10, 64, 0, 1)
	if p == nil || p.NodeCount() == 0 {
		t.Fatal("経路が作れない")
	}
	if !p.Reached {
		t.Fatalf("目標に届かない経路 dist=%v", p.DistToTarget)
	}
	if !m.Nav.MoveToPath(p, 1.0) {
		t.Fatal("moveTo が失敗")
	}
	for i := 0; i < 400 && !m.Nav.IsDone(); i++ {
		w.time++
		m.Tick()
	}
	if d := m.DistanceToSqr(10.5, 64, 0.5); d > 2.5*2.5 {
		t.Fatalf("着かない: pos=(%.2f,%.2f,%.2f)", m.X, m.Y, m.Z)
	}
}
