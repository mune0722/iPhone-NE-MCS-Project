package command

import "sort"

// Scoreboard はバニラの ServerScoreboard の内容(目標・スコア・チーム・表示スロット)。
type Scoreboard struct {
	Objectives map[string]*Objective
	order      []string
	Scores     map[string]map[string]*Score // 保持者 → 目標名 → スコア
	Teams      map[string]*Team
	teamOrder  []string
	TeamOf     map[string]string // 保持者(名前または UUID 文字列)→ チーム名
	Slots      map[string]string // 表示スロット名 → 目標名
	Dirty      bool
}

type Objective struct {
	Name        string
	Criteria    string
	DisplayName Msg
	RenderType  string // "integer" | "hearts"
	AutoUpdate  bool   // displayAutoUpdate
	NumberFmt   Msg    // nil なら既定
}

type Score struct {
	Value     int32
	Locked    bool
	Display   Msg
	NumberFmt Msg
}

type Team struct {
	Name           string
	DisplayName    Msg
	Color          string // "reset" か色名
	Prefix, Suffix Msg
	FriendlyFire   bool
	SeeInvisibles  bool
	NametagVis     string
	DeathMsgVis    string
	Collision      string
	Members        []string
}

func NewScoreboard() *Scoreboard {
	return &Scoreboard{Objectives: map[string]*Objective{}, Scores: map[string]map[string]*Score{},
		Teams: map[string]*Team{}, TeamOf: map[string]string{}, Slots: map[string]string{}}
}

func (b *Scoreboard) ObjectiveList() []*Objective {
	var out []*Objective
	for _, n := range b.order {
		if o := b.Objectives[n]; o != nil {
			out = append(out, o)
		}
	}
	return out
}

func (b *Scoreboard) AddObjective(o *Objective) {
	b.Objectives[o.Name] = o
	b.order = append(b.order, o.Name)
	b.Dirty = true
}

func (b *Scoreboard) RemoveObjective(name string) {
	delete(b.Objectives, name)
	for i, n := range b.order {
		if n == name {
			b.order = append(b.order[:i], b.order[i+1:]...)
			break
		}
	}
	for h, m := range b.Scores {
		delete(m, name)
		if len(m) == 0 {
			delete(b.Scores, h)
		}
	}
	for s, n := range b.Slots {
		if n == name {
			delete(b.Slots, s)
		}
	}
	b.Dirty = true
}

// Get はスコア(なければ ok=false)。
func (b *Scoreboard) Get(holder, obj string) (int32, bool) {
	if m := b.Scores[holder]; m != nil {
		if s := m[obj]; s != nil {
			return s.Value, true
		}
	}
	return 0, false
}

func (b *Scoreboard) Set(holder, obj string, v int32) {
	m := b.Scores[holder]
	if m == nil {
		m = map[string]*Score{}
		b.Scores[holder] = m
	}
	s := m[obj]
	if s == nil {
		s = &Score{}
		m[obj] = s
	}
	s.Value = v
	b.Dirty = true
}

func (b *Scoreboard) ResetScore(holder, obj string) {
	if m := b.Scores[holder]; m != nil {
		delete(m, obj)
		if len(m) == 0 {
			delete(b.Scores, holder)
		}
	}
	b.Dirty = true
}

func (b *Scoreboard) ResetHolder(holder string) {
	delete(b.Scores, holder)
	b.Dirty = true
}

// Holders はスコアを持つ保持者の名前(並びは安定させる)。
func (b *Scoreboard) Holders() []string {
	var out []string
	for h := range b.Scores {
		out = append(out, h)
	}
	sort.Strings(out)
	return out
}

func (b *Scoreboard) AddTeam(t *Team) {
	b.Teams[t.Name] = t
	b.teamOrder = append(b.teamOrder, t.Name)
	b.Dirty = true
}

func (b *Scoreboard) TeamList() []*Team {
	var out []*Team
	for _, n := range b.teamOrder {
		if t := b.Teams[n]; t != nil {
			out = append(out, t)
		}
	}
	return out
}

func (b *Scoreboard) RemoveTeam(name string) {
	t := b.Teams[name]
	if t == nil {
		return
	}
	for _, m := range t.Members {
		delete(b.TeamOf, m)
	}
	delete(b.Teams, name)
	for i, n := range b.teamOrder {
		if n == name {
			b.teamOrder = append(b.teamOrder[:i], b.teamOrder[i+1:]...)
			break
		}
	}
	b.Dirty = true
}

// JoinTeam は保持者をチームに入れる(前のチームからは外れる)。
func (b *Scoreboard) JoinTeam(holder, team string) {
	b.LeaveTeam(holder)
	t := b.Teams[team]
	t.Members = append(t.Members, holder)
	b.TeamOf[holder] = team
	b.Dirty = true
}

func (b *Scoreboard) LeaveTeam(holder string) bool {
	old, ok := b.TeamOf[holder]
	if !ok {
		return false
	}
	if t := b.Teams[old]; t != nil {
		for i, m := range t.Members {
			if m == holder {
				t.Members = append(t.Members[:i], t.Members[i+1:]...)
				break
			}
		}
	}
	delete(b.TeamOf, holder)
	b.Dirty = true
	return true
}
