package command

import (
	"sort"
	"strings"
)

// Brigadier の CommandDispatcher の移植。木は commands パケット(バニラが送ったもの)をそのまま使い、
// 実行する関数は Path(節の名前を ' ' でつないだもの。引数は <名前>)で登録する。

// Handler はコマンドの実行(戻り値は結果の整数)。
type Handler func(c *Ctx) (int, error)

// Modifier は execute などの redirect で、元の実行元から次の実行元(0 個以上)を作る。
type Modifier func(c *Ctx) ([]*Source, error)

var (
	handlers  = map[string]Handler{}
	modifiers = map[string]Modifier{}
)

func register(path string, h Handler)     { handlers[path] = h }
func registerMod(path string, m Modifier) { modifiers[path] = m }

type parsedNode struct {
	node       *Node
	start, end int
}

// pctx は CommandContextBuilder。
type pctx struct {
	src    *Source
	nodes  []parsedNode
	args   map[string]any
	cmd    *Node // 実行できる最後の節(なければ nil)
	redir  *Node // この文脈を作った redirect の元の節
	child  *pctx
	rootAt *Node
}

func (c *pctx) copy() *pctx {
	n := *c
	n.nodes = append([]parsedNode(nil), c.nodes...)
	n.args = make(map[string]any, len(c.args)+1)
	for k, v := range c.args {
		n.args[k] = v
	}
	return &n
}

type parseResult struct {
	ctx    *pctx
	reader *Reader
	errs   map[*Node]*SyntaxError
}

func relevant(node *Node, r *Reader) []*Node {
	var lits, args []*Node
	for _, c := range node.Children {
		if c.Kind == 1 {
			lits = append(lits, c)
		} else {
			args = append(args, c)
		}
	}
	if len(lits) > 0 {
		i := r.Pos
		for i < len(r.In) && r.In[i] != ' ' {
			i++
		}
		text := r.In[r.Pos:i]
		for _, l := range lits {
			if l.Name == text {
				return []*Node{l}
			}
		}
	}
	return args
}

func (r *Reader) clone() *Reader { c := *r; return &c }

func parseNodes(node *Node, orig *Reader, ctx *pctx) *parseResult {
	var errs map[*Node]*SyntaxError
	var potentials []*parseResult
	for _, child := range relevant(node, orig) {
		if child.Level > ctx.src.Perm {
			continue
		}
		cctx := ctx.copy()
		rd := orig.clone()
		start := rd.Pos
		var serr *SyntaxError
		if child.Kind == 1 {
			serr = parseLiteral(child, rd)
		} else {
			var v any
			v, serr = parseArgument(child, rd, ctx.src)
			if serr == nil {
				cctx.args[child.Name] = v
			}
		}
		if serr == nil && rd.CanRead() && rd.Peek() != ' ' {
			serr = rd.Err("command.expected.separator")
		}
		if serr != nil {
			if errs == nil {
				errs = map[*Node]*SyntaxError{}
			}
			errs[child] = serr
			continue
		}
		cctx.nodes = append(cctx.nodes, parsedNode{child, start, rd.Pos})
		if child.Executable {
			cctx.cmd = child
		} else {
			cctx.cmd = nil
		}
		need := 2
		if child.Redirect != nil {
			need = 1
		}
		if rd.CanReadN(need) {
			rd.Skip()
			if child.Redirect != nil {
				cc := &pctx{src: ctx.src, args: map[string]any{}, redir: child, rootAt: child.Redirect}
				p := parseNodes(child.Redirect, rd, cc)
				cctx.child = p.ctx
				return &parseResult{cctx, p.reader, p.errs}
			}
			potentials = append(potentials, parseNodes(child, rd, cctx))
		} else {
			potentials = append(potentials, &parseResult{cctx, rd, nil})
		}
	}
	if len(potentials) > 0 {
		if len(potentials) > 1 {
			sort.SliceStable(potentials, func(i, j int) bool {
				a, b := potentials[i], potentials[j]
				ar, br := a.reader.CanRead(), b.reader.CanRead()
				if !ar && br {
					return true
				}
				if ar && !br {
					return false
				}
				if len(a.errs) == 0 && len(b.errs) != 0 {
					return true
				}
				return false
			})
		}
		return potentials[0]
	}
	return &parseResult{ctx, orig, errs}
}

func parseLiteral(n *Node, r *Reader) *SyntaxError {
	start := r.Pos
	if r.CanReadN(len(n.Name)) && r.In[start:start+len(n.Name)] == n.Name {
		r.Pos = start + len(n.Name)
		if !r.CanRead() || r.Peek() == ' ' {
			return nil
		}
		r.Pos = start
	}
	return r.Err("argument.literal.incorrect", n.Name)
}

// Parse は入力(先頭の / なし)を解析する。
func parse(src *Source, input string) (*pctx, *SyntaxError) {
	r := NewReader(input)
	root := &pctx{src: src, args: map[string]any{}, rootAt: fullTree.Root}
	res := parseNodes(fullTree.Root, r, root)
	if res.reader.CanRead() {
		if len(res.errs) == 1 {
			for _, e := range res.errs {
				return nil, e
			}
		}
		if len(res.ctx.nodes) == 0 {
			return nil, res.reader.Err("command.unknown.command")
		}
		return nil, res.reader.Err("command.unknown.argument")
	}
	// 実行できる形か(最後の文脈が command を持つこと)
	last := res.ctx
	for last.child != nil {
		last = last.child
	}
	if last.cmd == nil {
		return nil, res.reader.Err("command.unknown.command")
	}
	return res.ctx, nil
}

// Ctx はコマンドの実行中の状態(CommandContext)。
type Ctx struct {
	Src   *Source
	args  map[string]any
	input string
	node  *Node
	nodes []parsedNode
	// handled はハンドラが結果のコールバックを自分で呼んだ印(return)。
	handled bool
}

// frameDiscarded は Frame.discard の印(return が立てる。execute の頭で戻す)。
var frameDiscarded bool

// Literal は通った節のうち i 番目のリテラルの名前(gamerule のようにリテラルが規則名になるものに使う)。
func (c *Ctx) Literal(i int) string {
	for _, p := range c.nodes {
		if p.node.Kind == 1 {
			if i == 0 {
				return p.node.Name
			}
			i--
		}
	}
	return ""
}

// Has は引数があるか。
func (c *Ctx) Has(name string) bool { _, ok := c.args[name]; return ok }

const maxForks = 65536

// execute は解析結果を実行する(ContextChain.executeAll)。戻り値は最後の結果。
func execute(pc *pctx, input string) (int, error) {
	frameDiscarded = false
	// 文脈の並び
	var chain []*pctx
	for c := pc; c != nil; c = c.child {
		chain = append(chain, c)
	}
	return runChain(chain, 0, []*Source{pc.src}, input, false)
}

// runChain の isReturn は ChainModifiers.isReturn(return run で立つ)。
func runChain(chain []*pctx, i int, srcs []*Source, input string, isReturn bool) (int, error) {
	total := 0
	c := chain[i]
	last := i == len(chain)-1
	if !last {
		next := chain[i+1]
		// next.redir が、次の文脈へ移る redirect の節(c の最後の節)
		var out []*Source
		mod := modifiers[next.redir.Key]
		if next.redir.Key == "return run" {
			// ReturnFromCommandCustomModifier: frame.discard() して、最初の実行元だけを return 付きで続ける。
			// (残りの実行元の続きは discard で捨てられる)
			srcs = srcs[:1]
			isReturn = true
			defer func() { frameDiscarded = true }()
		}
		for _, s := range srcs {
			if frameDiscarded {
				break
			}
			if mod == nil {
				out = append(out, s)
				continue
			}
			ss, err := mod(&Ctx{Src: s, args: c.args, input: input, node: next.redir, nodes: c.nodes})
			if err != nil {
				s.reportError(err, input)
				s.fireCallback(false, 0)
				if len(srcs) == 1 {
					return 0, err
				}
				continue
			}
			out = append(out, ss...)
			if len(out) > s.forkLimit() {
				return 0, &SyntaxError{Key: "command.forkLimit", Args: []any{s.forkLimit()}, Cursor: -1}
			}
		}
		if len(out) == 0 {
			if isReturn { // FallthroughTask: frame.returnFailure(); frame.discard()
				frameDiscarded = true
			}
			return 0, nil
		}
		return runChain(chain, i+1, out, input, isReturn)
	}
	h := handlers[c.cmd.Key]
	if isReturn && len(srcs) > 1 { // BuildContexts: isReturn のときは最初の実行元だけ
		srcs = srcs[:1]
	}
	for _, s := range srcs {
		if frameDiscarded {
			break
		}
		s := s
		var res int
		var err error
		if h == nil {
			err = &SyntaxError{Key: "command.failed", Cursor: -1}
			if s != nil {
				s.Env.Unimplemented(c.cmd.Key)
			}
		} else {
			hc := &Ctx{Src: s, args: c.args, input: input, node: c.cmd, nodes: c.nodes}
			res, err = h(hc)
			if err == nil && hc.handled {
				// return コマンド: 自分でコールバックを呼んだ(CommandResultCallback.onSuccess / onFailure)
				total += res
				if frameDiscarded {
					break
				}
				continue
			}
		}
		if err != nil {
			s.reportError(err, input)
			s.fireCallback(false, 0)
			if len(srcs) == 1 {
				return 0, err
			}
			continue
		}
		s.fireCallback(true, res)
		total += res
	}
	return total, nil
}

func pathOf(parts ...string) string { return strings.Join(parts, " ") }
