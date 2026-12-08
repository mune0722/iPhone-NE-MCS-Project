package advancement

import "testing"

func TestDefaultTree(t *testing.T) {
	tr := Default()
	if len(tr.Nodes) < 1800 {
		t.Fatal(len(tr.Nodes))
	}
	root := tr.Nodes["minecraft:story/root"]
	if root == nil || root.Adv.Display == nil || len(root.Children) == 0 {
		t.Fatal("story/root")
	}
	ms := tr.Nodes["minecraft:story/mine_stone"]
	if ms.X != 1 || ms.Parent != root {
		t.Fatal(ms.X, ms.Y)
	}
	// 同じ段の兄弟は y が重ならない
	seen := map[[2]float32]string{}
	for _, n := range tr.All {
		if n.Adv.Display == nil || n.Root().Adv.Display == nil {
			continue
		}
		k := [2]float32{n.X, n.Y}
		_ = k
		key := [2]float32{n.X, n.Y}
		if o, ok := seen[key]; ok && n.Root() == tr.Nodes[o].Root() {
			t.Fatalf("%s と %s が同じ位置", n.Adv.ID, o)
		}
		seen[key] = n.Adv.ID
	}
}

func TestAwardRevoke(t *testing.T) {
	tr := Default()
	var rew, ann int
	p := NewPlayer(tr, Listener{Rewards: func(*Advancement) { rew++ }, Announce: func(*Advancement) { ann++ }})
	p.InitVisibility()
	u := p.Flush()
	if u == nil || !u.Reset {
		t.Fatal("初回の送信")
	}
	a := tr.Nodes["minecraft:story/root"].Adv
	if !p.Award(a, "crafting_table") || rew != 1 {
		t.Fatal("award")
	}
	if p.Award(a, "crafting_table") {
		t.Fatal("二重")
	}
	if u := p.Flush(); u == nil || len(u.Progress) == 0 {
		t.Fatal("差分")
	}
	if !p.Revoke(a, "crafting_table") || p.GetOrStart(a).IsDone() {
		t.Fatal("revoke")
	}
	b := p.Marshal(5023)
	q := NewPlayer(tr, Listener{})
	p.Award(a, "crafting_table")
	if err := q.Unmarshal(p.Marshal(5023)); err != nil || !q.GetOrStart(a).IsDone() {
		t.Fatal("保存", string(b))
	}
}
