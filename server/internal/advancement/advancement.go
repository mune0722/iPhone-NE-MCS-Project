// Package advancement は進捗(advancement)の定義・木・進行状況(PlayerAdvancements)。
// 定義はジャーの data/minecraft/advancement から tools/gen_advancements.py で作った advancements.json.gz。
package advancement

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"io"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed advancements.json.gz
var dataGz []byte

type Icon struct {
	ID    string `json:"id"`
	Count int32  `json:"count"`
}

// Display は DisplayInfo。
type Display struct {
	Title          map[string]any `json:"title"`
	Description    map[string]any `json:"description"`
	Icon           Icon           `json:"icon"`
	Frame          string         `json:"frame"`
	Background     string         `json:"background"`
	ShowToast      *bool          `json:"show_toast"`
	AnnounceToChat *bool          `json:"announce_to_chat"`
	Hidden         bool           `json:"hidden"`
}

// Type は AdvancementType の番号(task 0 / challenge 1 / goal 2)。
func (d *Display) Type() int {
	switch d.Frame {
	case "challenge":
		return 1
	case "goal":
		return 2
	}
	return 0
}
func (d *Display) Toast() bool    { return d.ShowToast == nil || *d.ShowToast }
func (d *Display) Announce() bool { return d.AnnounceToChat == nil || *d.AnnounceToChat }

// TypeName は task / challenge / goal(chat.type.advancement.* の末尾)。
func (d *Display) TypeName() string { return [...]string{"task", "challenge", "goal"}[d.Type()] }

type Criterion struct {
	Trigger    string         `json:"trigger"`
	Conditions map[string]any `json:"conditions"`
}

type Rewards struct {
	Experience int      `json:"experience"`
	Loot       []string `json:"loot"`
	Recipes    []string `json:"recipes"`
	Function   string   `json:"function"`
}

// Advancement は 1 つの進捗の定義。
type Advancement struct {
	ID           string               `json:"id"`
	Parent       string               `json:"parent"`
	Display      *Display             `json:"display"`
	Criteria     map[string]Criterion `json:"criteria"`
	Order        []string             `json:"order"`
	Requirements [][]string           `json:"requirements"`
	Rewards      Rewards              `json:"rewards"`
	Telemetry    bool                 `json:"telemetry"`
}

// Node は AdvancementNode(木の節)。X, Y は TreeNodePosition が決める表示位置。
type Node struct {
	Adv      *Advancement
	Parent   *Node
	Children []*Node
	X, Y     float32
}

func (n *Node) Root() *Node {
	for n.Parent != nil {
		n = n.Parent
	}
	return n
}

// Tree は AdvancementTree。
type Tree struct {
	Nodes map[string]*Node
	Roots []*Node
	All   []*Node // 追加順
}

var (
	once    sync.Once
	defTree *Tree
)

// Default はジャーの進捗の木(読み込み後は共有。読み取り専用)。
func Default() *Tree {
	once.Do(func() {
		zr, err := gzip.NewReader(bytes.NewReader(dataGz))
		if err != nil {
			panic(err)
		}
		raw, _ := io.ReadAll(zr)
		var list []*Advancement
		if err := json.Unmarshal(raw, &list); err != nil {
			panic(err)
		}
		defTree = NewTree(list)
	})
	return defTree
}

// NewTree は AdvancementTree.addAll(親が先に入るまで繰り返す)と表示位置の計算。
func NewTree(list []*Advancement) *Tree {
	t := &Tree{Nodes: map[string]*Node{}}
	sort.SliceStable(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	pending := list
	for len(pending) > 0 {
		var next []*Advancement
		for _, a := range pending {
			if a.Parent == "" {
				n := &Node{Adv: a}
				t.Nodes[a.ID] = n
				t.Roots = append(t.Roots, n)
				t.All = append(t.All, n)
			} else if p := t.Nodes[a.Parent]; p != nil {
				n := &Node{Adv: a, Parent: p}
				p.Children = append(p.Children, n)
				t.Nodes[a.ID] = n
				t.All = append(t.All, n)
			} else {
				next = append(next, a)
			}
		}
		if len(next) == len(pending) {
			break
		}
		pending = next
	}
	for _, r := range t.Roots {
		if r.Adv.Display != nil {
			run(r)
		}
	}
	return t
}

// --- 進行状況 ---

// Progress は AdvancementProgress(基準 → 達成した時刻。nil は未達成)。
type Progress struct {
	Criteria map[string]*time.Time
	Reqs     [][]string
}

func newProgress(a *Advancement) *Progress {
	p := &Progress{Criteria: map[string]*time.Time{}, Reqs: a.Requirements}
	for _, r := range a.Requirements {
		for _, c := range r {
			if _, ok := p.Criteria[c]; !ok {
				p.Criteria[c] = nil
			}
		}
	}
	return p
}

func (p *Progress) done(c string) bool { t, ok := p.Criteria[c]; return ok && t != nil }

// IsDone は AdvancementRequirements.test(各組のどれかが達成。組がなければ false)。
func (p *Progress) IsDone(_ ...int) bool {
	if len(p.Reqs) == 0 {
		return false
	}
	for _, g := range p.Reqs {
		ok := false
		for _, c := range g {
			if p.done(c) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

func (p *Progress) HasProgress() bool {
	for _, t := range p.Criteria {
		if t != nil {
			return true
		}
	}
	return false
}

// Done は基準が達成済みか。
func (p *Progress) Done(c string) bool { return p.done(c) }

// Counts は達成した組の数と全体(進捗の % 表示用。AdvancementProgress.getPercent の分子・分母)。
func (p *Progress) Counts() (done, total int) {
	for _, g := range p.Reqs {
		total++
		for _, c := range g {
			if p.done(c) {
				done++
				break
			}
		}
	}
	return
}

// Update は更新後の定義に合わせる(なくなった基準を消し、増えた基準を空で足す)。
func (p *Progress) Update(a *Advancement) {
	names := map[string]bool{}
	for _, r := range a.Requirements {
		for _, c := range r {
			names[c] = true
		}
	}
	for c := range p.Criteria {
		if !names[c] {
			delete(p.Criteria, c)
		}
	}
	for c := range names {
		if _, ok := p.Criteria[c]; !ok {
			p.Criteria[c] = nil
		}
	}
	p.Reqs = a.Requirements
}

func (p *Progress) grant(c string, now time.Time) bool {
	if t, ok := p.Criteria[c]; ok && t == nil {
		p.Criteria[c] = &now
		return true
	}
	return false
}

func (p *Progress) revoke(c string) bool {
	if t, ok := p.Criteria[c]; ok && t != nil {
		p.Criteria[c] = nil
		return true
	}
	return false
}

// --- プレイヤーごと(PlayerAdvancements) ---

// Update は ClientboundUpdateAdvancementsPacket の中身。
type Update struct {
	Reset    bool
	Added    []*Node
	Removed  []string
	Progress map[string]*Progress
}

// Listener は PlayerAdvancements が外へ頼む処理。
type Listener struct {
	Rewards  func(a *Advancement)          // AdvancementRewards.grant
	Announce func(a *Advancement)          // 達成の告知(表示がある進捗)
	Trigger  func(a *Advancement, on bool) // 基準の監視の登録・解除(トリガー側が使う)
	Now      func() time.Time
}

// Player は 1 人分の PlayerAdvancements。
type Player struct {
	Tree            *Tree
	progress        map[string]*Progress
	visible         map[string]bool
	progressChanged map[string]bool
	rootsToUpdate   map[*Node]bool
	firstPacket     bool
	L               Listener
	LastTab         string
}

func NewPlayer(t *Tree, l Listener) *Player {
	p := &Player{Tree: t, L: l}
	p.Reload()
	return p
}

// Reload は PlayerAdvancements.reload の前半(状態を空に)。
func (p *Player) Reload() {
	p.progress = map[string]*Progress{}
	p.visible = map[string]bool{}
	p.progressChanged = map[string]bool{}
	p.rootsToUpdate = map[*Node]bool{}
	p.firstPacket = true
	p.LastTab = ""
}

func (p *Player) now() time.Time {
	if p.L.Now != nil {
		return p.L.Now()
	}
	return time.Now()
}

// GetOrStart は getOrStartProgress。
func (p *Player) GetOrStart(a *Advancement) *Progress {
	if pr := p.progress[a.ID]; pr != nil {
		return pr
	}
	pr := newProgress(a)
	p.progress[a.ID] = pr
	return pr
}

func (p *Player) markVisibility(a *Advancement) {
	if n := p.Tree.Nodes[a.ID]; n != nil {
		p.rootsToUpdate[n.Root()] = true
	}
}

// Award は PlayerAdvancements.award(基準を達成させる。変わったら true)。
func (p *Player) Award(a *Advancement, criterion string) bool {
	pr := p.GetOrStart(a)
	was := pr.IsDone()
	if !pr.grant(criterion, p.now()) {
		return false
	}
	if p.L.Trigger != nil {
		p.L.Trigger(a, false)
	}
	p.progressChanged[a.ID] = true
	if !was && pr.IsDone() {
		if p.L.Rewards != nil {
			p.L.Rewards(a)
		}
		if a.Display != nil && a.Display.Announce() && p.L.Announce != nil {
			p.L.Announce(a)
		}
	}
	if !was && pr.IsDone() {
		p.markVisibility(a)
	}
	return true
}

// Revoke は PlayerAdvancements.revoke。
func (p *Player) Revoke(a *Advancement, criterion string) bool {
	pr := p.GetOrStart(a)
	was := pr.IsDone()
	if !pr.revoke(criterion) {
		return false
	}
	if p.L.Trigger != nil {
		p.L.Trigger(a, true)
	}
	p.progressChanged[a.ID] = true
	if was && !pr.IsDone() {
		p.markVisibility(a)
	}
	return true
}

func (p *Player) updateTreeVisibility(root *Node, show, hide map[string]bool) {
	isDone := func(n *Node) bool { return p.GetOrStart(n.Adv).IsDone() }
	var evalRule func(a *Advancement, done bool) int // 0 NO_CHANGE 1 SHOW 2 HIDE
	evalRule = func(a *Advancement, done bool) int {
		if a.Display == nil {
			return 2
		}
		if done {
			return 1
		}
		if a.Display.Hidden {
			return 2
		}
		return 0
	}
	var stack []int
	for i := 0; i <= 2; i++ {
		stack = append(stack, 0)
	}
	unfinished := func() bool {
		for i := 0; i <= 2; i++ {
			r := stack[len(stack)-1-i]
			if r == 1 {
				return true
			}
			if r == 2 {
				return false
			}
		}
		return false
	}
	var eval func(n *Node) bool
	eval = func(n *Node) bool {
		done := isDone(n)
		rule := evalRule(n.Adv, done)
		vis := done
		stack = append(stack, rule)
		for _, c := range n.Children {
			if eval(c) {
				vis = true
			}
		}
		v := vis || unfinished()
		stack = stack[:len(stack)-1]
		// Output.accept(node, v)
		if v {
			if !p.visible[n.Adv.ID] {
				p.visible[n.Adv.ID] = true
				show[n.Adv.ID] = true
				if p.progress[n.Adv.ID] != nil {
					p.progressChanged[n.Adv.ID] = true
				}
			}
		} else if p.visible[n.Adv.ID] {
			delete(p.visible, n.Adv.ID)
			hide[n.Adv.ID] = true
		}
		return vis
	}
	eval(root)
}

// Flush は flushDirty: 送るべき変更があれば Update を返す(なければ nil)。
func (p *Player) Flush() *Update {
	if !p.firstPacket && len(p.rootsToUpdate) == 0 && len(p.progressChanged) == 0 {
		return nil
	}
	show, hide := map[string]bool{}, map[string]bool{}
	var roots []*Node
	for r := range p.rootsToUpdate {
		roots = append(roots, r)
	}
	sort.Slice(roots, func(i, j int) bool { return roots[i].Adv.ID < roots[j].Adv.ID })
	for _, r := range roots {
		p.updateTreeVisibility(r, show, hide)
	}
	p.rootsToUpdate = map[*Node]bool{}
	prog := map[string]*Progress{}
	for id := range p.progressChanged {
		if p.visible[id] {
			prog[id] = p.progress[id]
		}
	}
	p.progressChanged = map[string]bool{}
	if len(prog) == 0 && len(show) == 0 && len(hide) == 0 && !p.firstPacket {
		return nil
	}
	u := &Update{Reset: p.firstPacket, Progress: prog}
	for _, n := range p.Tree.All {
		if show[n.Adv.ID] {
			u.Added = append(u.Added, n)
		}
	}
	for id := range hide {
		u.Removed = append(u.Removed, id)
	}
	sort.Strings(u.Removed)
	p.firstPacket = false
	return u
}

// InitVisibility は参加直後(reload のあと)に全ての木の見え方を決める(PlayerAdvancements.registerListeners 側の rootsToUpdate)。
func (p *Player) InitVisibility() {
	for _, r := range p.Tree.Roots {
		p.rootsToUpdate[r] = true
	}
}

// Progress は進行状況(なければ空)。
func (p *Player) Progress(id string) *Progress { return p.progress[id] }

// ForEach は進行のある進捗(保存や /advancement で使う)。
func (p *Player) ForEach(f func(id string, pr *Progress)) {
	for id, pr := range p.progress {
		f(id, pr)
	}
}

// --- 保存 ---

const timeFormat = "2006-01-02 15:04:05 -0700"

// MarshalJSON は advancements/<uuid>.json の中身(PlayerAdvancements.asData)。
func (p *Player) Marshal(dataVersion int) []byte {
	out := map[string]any{"DataVersion": dataVersion}
	for id, pr := range p.progress {
		if !pr.HasProgress() {
			continue
		}
		cr := map[string]string{}
		for c, t := range pr.Criteria {
			if t != nil {
				cr[c] = t.Format(timeFormat)
			}
		}
		out[id] = map[string]any{"criteria": cr, "done": pr.IsDone()}
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	return b
}

// Unmarshal は applyFrom(定義にない進捗は捨てる)。
func (p *Player) Unmarshal(b []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	for id, v := range raw {
		if id == "DataVersion" {
			continue
		}
		n := p.Tree.Nodes[normalizeID(id)]
		if n == nil {
			continue
		}
		var d struct {
			Criteria map[string]string `json:"criteria"`
		}
		if json.Unmarshal(v, &d) != nil {
			continue
		}
		pr := newProgress(n.Adv)
		for c, ts := range d.Criteria {
			if _, ok := pr.Criteria[c]; !ok {
				continue
			}
			if t, err := time.Parse(timeFormat, ts); err == nil {
				pr.Criteria[c] = &t
			}
		}
		p.progress[n.Adv.ID] = pr
		if pr.IsDone() {
			p.markVisibility(n.Adv)
		}
	}
	return nil
}

func normalizeID(id string) string {
	if !strings.Contains(id, ":") {
		return "minecraft:" + id
	}
	return id
}

// --- 表示位置(TreeNodePosition) ---

type pos struct {
	node     *Node
	parent   *pos
	prev     *pos
	childIdx int
	children []*pos
	ancestor *pos
	thread   *pos
	x        int
	y        float32
	mod      float32
	change   float32
	shift    float32
}

func newPos(n *Node, parent, prev *pos, idx, depth int) *pos {
	t := &pos{node: n, parent: parent, prev: prev, childIdx: idx, x: depth, y: -1}
	t.ancestor = t
	var last *pos
	for _, c := range n.Children {
		last = t.addChild(c, last)
	}
	return t
}

func (t *pos) addChild(n *Node, prev *pos) *pos {
	if n.Adv.Display != nil {
		prev = newPos(n, t, prev, len(t.children)+1, t.x+1)
		t.children = append(t.children, prev)
		return prev
	}
	for _, c := range n.Children {
		prev = t.addChild(c, prev)
	}
	return prev
}

func (t *pos) firstWalk() {
	if len(t.children) == 0 {
		if t.prev != nil {
			t.y = t.prev.y + 1
		} else {
			t.y = 0
		}
		return
	}
	var def *pos
	for _, c := range t.children {
		c.firstWalk()
		if def == nil {
			def = c
		}
		def = c.apportion(def)
	}
	t.executeShifts()
	mid := (t.children[0].y + t.children[len(t.children)-1].y) / 2
	if t.prev != nil {
		t.y = t.prev.y + 1
		t.mod = t.y - mid
	} else {
		t.y = mid
	}
}

func (t *pos) secondWalk(offset float32, depth int, min float32) float32 {
	t.y += offset
	t.x = depth
	if t.y < min {
		min = t.y
	}
	for _, c := range t.children {
		min = c.secondWalk(offset+t.mod, depth+1, min)
	}
	return min
}

func (t *pos) thirdWalk(shift float32) {
	t.y += shift
	for _, c := range t.children {
		c.thirdWalk(shift)
	}
}

func (t *pos) executeShifts() {
	var shift, change float32
	for i := len(t.children) - 1; i >= 0; i-- {
		c := t.children[i]
		c.y += shift
		c.mod += shift
		change += c.change
		shift += c.shift + change
	}
}

func (t *pos) previousOrThread() *pos {
	if t.thread != nil {
		return t.thread
	}
	if len(t.children) > 0 {
		return t.children[0]
	}
	return nil
}

func (t *pos) nextOrThread() *pos {
	if t.thread != nil {
		return t.thread
	}
	if len(t.children) > 0 {
		return t.children[len(t.children)-1]
	}
	return nil
}

func (t *pos) apportion(def *pos) *pos {
	if t.prev == nil {
		return def
	}
	vir, vor := t, t
	vil := t.prev
	vol := t.parent.children[0]
	sir, sor, sil, sol := t.mod, t.mod, vil.mod, vol.mod
	for vil.nextOrThread() != nil && vir.previousOrThread() != nil {
		vil = vil.nextOrThread()
		vir = vir.previousOrThread()
		vol = vol.previousOrThread()
		vor = vor.nextOrThread()
		vor.ancestor = t
		shift := vil.y + sil - (vir.y + sir) + 1
		if shift > 0 {
			vil.getAncestor(t, def).moveSubtree(t, shift)
			sir += shift
			sor += shift
		}
		sil += vil.mod
		sir += vir.mod
		sol += vol.mod
		sor += vor.mod
	}
	if vil.nextOrThread() != nil && vor.nextOrThread() == nil {
		vor.thread = vil.nextOrThread()
		vor.mod += sil - sor
	} else {
		if vir.previousOrThread() != nil && vol.previousOrThread() == nil {
			vol.thread = vir.previousOrThread()
			vol.mod += sir - sol
		}
		def = t
	}
	return def
}

func (t *pos) moveSubtree(right *pos, shift float32) {
	sub := float32(right.childIdx - t.childIdx)
	if sub != 0 {
		right.change -= shift / sub
		t.change += shift / sub
	}
	right.shift += shift
	right.y += shift
	right.mod += shift
}

func (t *pos) getAncestor(other, def *pos) *pos {
	if t.ancestor != nil {
		for _, c := range other.parent.children {
			if c == t.ancestor {
				return t.ancestor
			}
		}
	}
	return def
}

func (t *pos) finalize() {
	t.node.X, t.node.Y = float32(t.x), t.y
	for _, c := range t.children {
		c.finalize()
	}
}

func run(root *Node) {
	r := newPos(root, nil, nil, 1, 0)
	r.firstWalk()
	min := r.secondWalk(0, 0, r.y)
	if min < 0 {
		r.thirdWalk(-min)
	}
	r.finalize()
}
