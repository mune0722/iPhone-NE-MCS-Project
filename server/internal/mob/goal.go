package mob

// Goal のフラグ(Goal.Flag)。
const (
	FlagMove uint8 = 1 << iota
	FlagLook
	FlagJump
	FlagTarget
)

// Goal は ai.goal.Goal。
type Goal interface {
	CanUse() bool
	CanContinueToUse() bool
	Start()
	Stop()
	Tick()
	RequiresUpdateEveryTick() bool
	IsInterruptable() bool
	Flags() uint8
}

// GoalBase は Goal の既定の実装(何もしない)。各 Goal が埋め込む。
type GoalBase struct{ flags uint8 }

func (g *GoalBase) Start()                        {}
func (g *GoalBase) Stop()                         {}
func (g *GoalBase) Tick()                         {}
func (g *GoalBase) RequiresUpdateEveryTick() bool { return false }
func (g *GoalBase) IsInterruptable() bool         { return true }
func (g *GoalBase) Flags() uint8                  { return g.flags }

type wrappedGoal struct {
	prio    int
	g       Goal
	running bool
}

// GoalSelector は ai.goal.GoalSelector。
type GoalSelector struct {
	goals    []*wrappedGoal // 追加した順(LinkedHashSet)
	locked   map[uint8]*wrappedGoal
	disabled uint8
}

func newGoalSelector() *GoalSelector { return &GoalSelector{locked: map[uint8]*wrappedGoal{}} }

// Add は addGoal(priority, goal)。
func (s *GoalSelector) Add(prio int, g Goal) {
	s.goals = append(s.goals, &wrappedGoal{prio: prio, g: g})
}

func (w *wrappedGoal) canBeReplacedBy(o *wrappedGoal) bool {
	return w.g.IsInterruptable() && o.prio < w.prio
}

func (w *wrappedGoal) start() {
	if !w.running {
		w.running = true
		w.g.Start()
	}
}

func (w *wrappedGoal) stop() {
	if w.running {
		w.running = false
		w.g.Stop()
	}
}

func flagList(f uint8) []uint8 {
	var out []uint8
	for b := uint8(1); b != 0 && b <= FlagTarget; b <<= 1 {
		if f&b != 0 {
			out = append(out, b)
		}
	}
	return out
}

// Tick は GoalSelector.tick。
func (s *GoalSelector) Tick() {
	for _, w := range s.goals {
		if w.running && (w.g.Flags()&s.disabled != 0 || !w.g.CanContinueToUse()) {
			w.stop()
		}
	}
	for f, w := range s.locked {
		if !w.running {
			delete(s.locked, f)
		}
	}
	for _, w := range s.goals {
		if w.running || w.g.Flags()&s.disabled != 0 {
			continue
		}
		ok := true
		for _, f := range flagList(w.g.Flags()) {
			if cur := s.locked[f]; cur != nil && !cur.canBeReplacedBy(w) {
				ok = false
				break
			}
		}
		if !ok || !w.g.CanUse() {
			continue
		}
		for _, f := range flagList(w.g.Flags()) {
			if cur := s.locked[f]; cur != nil {
				cur.stop()
			}
			s.locked[f] = w
		}
		w.start()
	}
	s.TickRunning(true)
}

// TickRunning は GoalSelector.tickRunningGoals(force)。
func (s *GoalSelector) TickRunning(force bool) {
	for _, w := range s.goals {
		if w.running && (force || w.g.RequiresUpdateEveryTick()) {
			w.g.Tick()
		}
	}
}

// IsRunning はその Goal が動いているか(テスト・デバッグ用)。
func (s *GoalSelector) IsRunning(g Goal) bool {
	for _, w := range s.goals {
		if w.g == g {
			return w.running
		}
	}
	return false
}

// Running は動いている Goal の数。
func (s *GoalSelector) Running() int {
	n := 0
	for _, w := range s.goals {
		if w.running {
			n++
		}
	}
	return n
}

// Remove は GoalSelector.removeGoal(動いていれば止める)。
func (s *GoalSelector) Remove(g Goal) {
	for i, w := range s.goals {
		if w.g == g {
			w.stop()
			s.goals = append(s.goals[:i], s.goals[i+1:]...)
			return
		}
	}
}
