package command

import (
	"encoding/binary"
	"math"
	"strings"
)

// Msg は文字列コンポーネント(NBT の compound)。
type Msg = map[string]any

// Vec3 は座標。
type Vec3 struct{ X, Y, Z float64 }

// Entity はコマンドから見たエンティティ(プレイヤー・落ちたアイテム・経験値オーブ・これから入るモブ)。
// モブなどの実装側は、これを満たせば @e や /kill などの対象になれる。
type Entity interface {
	ID() int32
	UUID() [16]byte
	Type() string // "minecraft:player" など
	// Name は getName().getString() 相当(@e[name=] や UUID のない表示に使う)。
	Name() string
	// DisplayName は getDisplayName()(チーム色・クリック/ホバー付き)。
	DisplayName() Msg
	Pos() Vec3
	// Rot は (yaw, pitch)。
	Rot() (float32, float32)
	// EyeY は足元から目までの高さ(anchor eyes で使う)。
	EyeHeight() float64
	Alive() bool
	// BoundingBox は当たり判定の幅と高さ(dx dy dz や distance に使う)。
	Size() (width, height float64)
	TeleportTo(x, y, z float64, yaw, pitch float32)
	Tags() []string
	AddTag(string) bool
	RemoveTag(string) bool
	// Kill は /kill(genericKill で 3.4e38 のダメージ)。
	Kill()
	// AsPlayer はプレイヤーなら自分、そうでなければ nil。
	AsPlayer() Player
	// NBT は @e[nbt=] や /data で見るためのデータ。
	NBT() map[string]any
}

// Player は参加中のプレイヤー。
type Player interface {
	Entity
	GameMode() int
	SetGameMode(mode int)
	OpLevel() int
	// Give はアイテムを入れる。入れられた数を返す(入りきらない分は捨てる)。
	Give(item, maxStack, count int32) int32
	// Clear は match に合うアイテムを最大 limit 個(-1 は無制限)取り除く。test なら数えるだけ。一致した数を返す。
	Clear(match func(id int32) bool, limit int32, test bool) int32
}

// Engine は計算エンジンの切り替え(/ne 用)。
type Engine interface {
	Name() string
	UseCPU(cpu bool)
	Compare(on bool)
	Stats() string
}

// Source は CommandSourceStack。
type Source struct {
	Env      Env
	Entity   Entity // nil ならサーバー(コンソール)
	Pos      Vec3
	Pitch    float32
	Yaw      float32
	Anchor   int // 0 feet / 1 eyes
	Perm     int
	Silent   bool
	Dim      string
	Callback func(success bool, result int)
	forked   bool
	label    string // 実行元がエンティティでないときの名前("Server" / "Rcon")
}

func (s *Source) clone() *Source { c := *s; return &c }

func (s *Source) forkLimit() int {
	if s.Env == nil {
		return 65536
	}
	return int(s.Env.Rules().Int("minecraft:max_command_forks"))
}

func (s *Source) fireCallback(ok bool, r int) {
	if s.Callback != nil {
		s.Callback(ok && r != 0, r)
	}
}

// DisplayName は getDisplayName。
func (s *Source) DisplayName() Msg {
	if s.Entity != nil {
		return s.Entity.DisplayName()
	}
	if s.label != "" {
		return Msg{"text": s.label}
	}
	return Msg{"text": "Server"}
}

// TextName は getTextName。
func (s *Source) TextName() string {
	if s.Entity != nil {
		return s.Entity.Name()
	}
	if s.label != "" {
		return s.label
	}
	return "Server"
}

// EyePos は anchor を考えた基準の位置(EntityAnchor.apply)。
func (s *Source) AnchorPos() Vec3 {
	if s.Anchor == 1 && s.Entity != nil {
		return Vec3{s.Pos.X, s.Pos.Y + s.Entity.EyeHeight(), s.Pos.Z}
	}
	return s.Pos
}

func (s *Source) accepts() bool {
	if s.Entity != nil {
		if p := s.Entity.AsPlayer(); p != nil {
			return s.Env.Rules().Bool("minecraft:send_command_feedback")
		}
		return false
	}
	return true
}

// SendSystemMessage は実行元に直接送る。
func (s *Source) SendSystemMessage(m Msg) { s.Env.Tell(s.Entity, m) }

// SendSuccess は sendSuccess(成功の文言。toAdmins なら OP にも見せる)。
func (s *Source) SendSuccess(m Msg, toAdmins bool) {
	own := s.accepts() && !s.Silent
	adm := toAdmins && !s.Silent && s.informAdmins()
	if !own && !adm {
		return
	}
	if own {
		s.SendSystemMessage(m)
	}
	if adm {
		s.broadcastToAdmins(m)
	}
}

func (s *Source) informAdmins() bool {
	if s.Entity != nil {
		if s.Entity.AsPlayer() == nil {
			return false
		}
		return s.Env.Rules().Bool("minecraft:send_command_feedback")
	}
	return true
}

func (s *Source) broadcastToAdmins(m Msg) {
	msg := Msg{"translate": "chat.type.admin", "with": []any{s.DisplayName(), m}, "color": "gray", "italic": int8(1)}
	if s.Env.Rules().Bool("minecraft:send_command_feedback") {
		for _, p := range s.Env.Players() {
			if Entity(p) != s.Entity && p.OpLevel() >= 1 {
				s.Env.Tell(p, msg)
			}
		}
	}
	if s.Entity != nil && s.Env.Rules().Bool("minecraft:log_admin_commands") {
		s.Env.Tell(nil, msg)
	}
}

// SendFailure は赤字のエラー。
func (s *Source) SendFailure(m Msg) {
	if s.Silent {
		return
	}
	if s.Entity != nil && s.Entity.AsPlayer() == nil {
		return
	}
	s.SendSystemMessage(Msg{"text": "", "color": "red", "extra": []any{m}})
}

// reportError は実行中のエラーを出す(forked の連鎖では出さない)。
func (s *Source) reportError(err error, input string) {
	if s.forked {
		return
	}
	if se, ok := err.(*SyntaxError); ok {
		s.SendFailure(translate(se.Key, se.Args...))
		return
	}
	s.SendFailure(translate("command.failed"))
}

func translate(key string, with ...any) Msg {
	if len(with) == 0 {
		return Msg{"translate": key}
	}
	return Msg{"translate": key, "with": normArgs(with)}
}

// normArgs は翻訳の引数を NBT にできる型にそろえる(int → int32、数値はそのまま、文字列も)。
func normArgs(with []any) []any {
	out := make([]any, len(with))
	for i, a := range with {
		switch v := a.(type) {
		case int:
			out[i] = int32(v)
		case uint:
			out[i] = int32(v)
		default:
			out[i] = a
		}
	}
	return out
}

func text(s string) Msg { return Msg{"text": s} }

func colored(s, color string) Msg { return Msg{"text": s, "color": color} }

// fail は文脈なしの実行時エラー。
func fail(key string, args ...any) *SyntaxError {
	return &SyntaxError{Key: key, Args: args, Cursor: -1}
}

// playerComp はプレイヤー名(クリックで /tell、ホバーで情報)。バニラの表示と同じ形。
func playerComp(e Entity) Msg { return e.DisplayName() }

// EntityName は実体の表示名の部品(プレイヤーならクリック/ホバー付き)。
func UUIDInts(u [16]byte) []int32 {
	var ints []int32
	for i := 0; i < 16; i += 4 {
		ints = append(ints, int32(binary.BigEndian.Uint32(u[i:])))
	}
	return ints
}

func fmt6(v float64) string { return strings.TrimSpace(javaFormat6(v)) }

func javaFormat6(v float64) string {
	if math.IsNaN(v) {
		return "NaN"
	}
	return formatFixed(v, 6)
}

// Translate は翻訳コンポーネントを作る(server パッケージから使う)。
func Translate(key string, with ...any) Msg { return translate(key, with...) }
