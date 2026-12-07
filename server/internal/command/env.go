package command

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/gamerule"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/nbt"
	"strings"
)

// Env はコマンドから見たサーバー。
type Env interface {
	Players() []Player // 参加順
	// Entities は全エンティティ(プレイヤーを含む)。
	Entities() []Entity
	PlayerByName(name string) Player
	EntityByUUID(u [16]byte) Entity
	Seed() int64
	MaxPlayers() int
	Rules() *gamerule.Rules
	Scoreboard() *Scoreboard
	// Broadcast は全員にシステムメッセージ。
	Broadcast(m Msg)
	// Tell は to(nil ならコンソール)に送る。
	Tell(to Entity, m Msg)
	// Disguised は発言として送る(chat は ChatSay / ChatEmote、name は発言者の名前の表示)。
	Disguised(text Msg, chat int32, name Msg)
	// DisguisedTo は to だけに発言として送る(target は /msg の相手の名前など)。
	DisguisedTo(to Entity, text Msg, chat int32, name Msg, target Msg)
	// ResolveProfile は名前からプロファイル(オンラインならその UUID、そうでなければオフラインの UUID)。
	ResolveProfile(name string) Profile
	// Op は名前のプレイヤーを OP にする(on)か外す。変わったときだけ true。
	Op(name string, on bool) bool
	Engine() Engine
	Admin() Admin
	World() World
	// TestPredicate はロットテーブルの述語(データパックなしなので無条件で false)。
	TestPredicate(id string, e Entity) bool
	// Unimplemented は実装していないコマンドが呼ばれたときのログ。
	Unimplemented(path string)
}

// Run は入力(先頭の / なし)を self(nil ならコンソール)として実行する。
func Run(env Env, self Entity, input string) {
	RunAt(env, newSource(env, self), input)
}

// RunAt は与えた実行元で実行する。
func RunAt(env Env, src *Source, input string) {
	pc, err := parse(src, input)
	if err != nil {
		src.reportParseError(err)
		return
	}
	execute(pc, input)
}

func newSource(env Env, self Entity) *Source {
	s := &Source{Env: env, Entity: self, Dim: "minecraft:overworld"}
	if self == nil {
		s.Perm = 4
		// MinecraftServer.createCommandSourceStack: 位置はワールドのスポーン地点の角(Vec3.atLowerCornerOf)
		if cp, ok := env.(interface{ ConsolePos() Vec3 }); ok {
			s.Pos = cp.ConsolePos()
		}
		return s
	}
	s.Pos = self.Pos()
	s.Yaw, s.Pitch = self.Rot()
	if p := self.AsPlayer(); p != nil {
		s.Perm = p.OpLevel()
	}
	return s
}

// NewSource は外から実行元を作る(RCON などでラベルを付けたいとき)。
func NewSource(env Env, self Entity, label string) *Source {
	s := newSource(env, self)
	s.label = label
	return s
}

// reportParseError は解析エラー(文言と「ここ」の行)を出す。
func (s *Source) reportParseError(e *SyntaxError) {
	s.SendFailure(translate(e.Key, e.Args...))
	if e.Input != "" || e.Cursor >= 0 {
		s.SendFailure(contextOf(e.Input, e.Cursor))
	}
}

func contextOf(input string, cursor int) Msg {
	if cursor > len(input) {
		cursor = len(input)
	}
	cursor = safeCut(input, cursor)
	var parts []any
	if cursor > 10 {
		parts = append(parts, text("..."))
	}
	from := cursor - 10
	if from < 0 {
		from = 0
	}
	from = safeCut(input, from)
	parts = append(parts, text(input[from:cursor]))
	if cursor < len(input) {
		bad := colored(input[cursor:], "red")
		bad["underlined"] = int8(1)
		parts = append(parts, bad)
	}
	parts = append(parts, Msg{"color": "red", "italic": int8(1), "translate": "command.context.here"})
	return Msg{"color": "gray", "text": "", "click_event": Msg{"action": "suggest_command", "command": "/" + input}, "extra": parts}
}

// Encode は文字列コンポーネントをネットワーク上の NBT の形にする。
func Encode(m Msg) []byte {
	var b strings.Builder
	if err := nbt.WriteNetwork(&b, m); err != nil {
		panic("コンポーネントが書けない: " + err.Error())
	}
	return []byte(b.String())
}

// --- 引数の取り出し ---

func (c *Ctx) Int(n string) int {
	switch v := c.args[n].(type) {
	case int32:
		return int(v)
	case int:
		return v
	}
	panic("整数の引数ではない: " + n)
}
func (c *Ctx) Int32(n string) int32    { return c.args[n].(int32) }
func (c *Ctx) Long(n string) int64     { return c.args[n].(int64) }
func (c *Ctx) Float(n string) float32  { return c.args[n].(float32) }
func (c *Ctx) Double(n string) float64 { return c.args[n].(float64) }
func (c *Ctx) Bool(n string) bool      { return c.args[n].(bool) }
func (c *Ctx) Str(n string) string     { s, _ := c.args[n].(string); return s }
func (c *Ctx) Arg(n string) any        { return c.args[n] }

func (c *Ctx) Vec3(n string) Vec3 { return c.args[n].(*Coordinates).Position(c.Src) }
func (c *Ctx) BlockPos(n string) [3]int {
	return c.args[n].(*Coordinates).BlockPos(c.Src)
}
func (c *Ctx) Coords(n string) *Coordinates { return c.args[n].(*Coordinates) }

// OptEntities は空でもよい対象(getOptionalEntities)。
func (c *Ctx) OptEntities(n string) ([]Entity, error) {
	es, err := c.args[n].(*Selector).Find(c.Src)
	if err != nil {
		return nil, err
	}
	return es, nil
}

// Entities は対象(空なら No entity was found)。
func (c *Ctx) Entities(n string) ([]Entity, error) {
	es, err := c.OptEntities(n)
	if err != nil {
		return nil, err
	}
	if len(es) == 0 {
		return nil, fail("argument.entity.notfound.entity")
	}
	return es, nil
}

func (c *Ctx) Entity(n string) (Entity, error) {
	es, err := c.Entities(n)
	if err != nil {
		return nil, err
	}
	return es[0], nil
}

// OptPlayers は空でもよいプレイヤー(getOptionalPlayers)。
func (c *Ctx) OptPlayers(n string) ([]Player, error) {
	es, err := c.OptEntities(n)
	if err != nil {
		return nil, err
	}
	var out []Player
	for _, e := range es {
		if p := e.AsPlayer(); p != nil {
			out = append(out, p)
		}
	}
	return out, nil
}

// Players はプレイヤー(空なら No player was found)。
func (c *Ctx) Players(n string) ([]Player, error) {
	ps, err := c.OptPlayers(n)
	if err != nil {
		return nil, err
	}
	if len(ps) == 0 {
		return nil, fail("argument.entity.notfound.player")
	}
	return ps, nil
}

func (c *Ctx) Player(n string) (Player, error) {
	ps, err := c.Players(n)
	if err != nil {
		return nil, err
	}
	return ps[0], nil
}

// SelfEntity は実行元のエンティティ(なければ「An entity is required…」)。
func (c *Ctx) SelfEntity() (Entity, error) {
	if c.Src.Entity == nil {
		return nil, fail("permissions.requires.entity")
	}
	return c.Src.Entity, nil
}

// SelfPlayer は実行元のプレイヤー(なければ「A player is required…」)。
func (c *Ctx) SelfPlayer() (Player, error) {
	if c.Src.Entity == nil || c.Src.Entity.AsPlayer() == nil {
		return nil, fail("permissions.requires.player")
	}
	return c.Src.Entity.AsPlayer(), nil
}

func itoa(i int) string { return strconvItoa(i) }

// gamemode はゲームモード引数(0 サバイバル〜3 スペクテイター)。
func (c *Ctx) gamemode(n string) int { return c.args[n].(int) }
