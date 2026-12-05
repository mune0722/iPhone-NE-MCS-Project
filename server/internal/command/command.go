// Package command は Minecraft のコマンド(/say など)を解析して実行する。
//
// 返す文言は、バニラ 26.3 と同じ翻訳キーと引数の形にする(言語はクライアントが決める)。
// サーバー本体とは Env / Player / Engine の interface でつなぐ(テストでは偽物を使う)。
package command

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/nbt"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// Msg は文字列コンポーネント(NBT の compound)。
type Msg = map[string]any

// チャットの種類(disguised_chat で送る値)。バニラ 26.3 が送っていた値をそのまま使う。
const (
	ChatEmote int32 = 2 // /me
	ChatSay   int32 = 5 // /say
)

// Player は実行者や対象になるプレイヤー。
type Player interface {
	Name() string
	UUID() [16]byte
	Pos() (x, y, z float64)
	Teleport(x, y, z float64)
	GameMode() int
	SetGameMode(mode int)
	OpLevel() int
	// Give はアイテムを入れる。入れられた数を返す(入りきらない分は捨てる)。
	Give(item, maxStack, count int32) int32
	// Clear は一致するアイテム(-1 なら全部)を最大 limit 個(-1 は無制限)取り除く。test なら数えるだけ。一致した数を返す。
	Clear(item, limit int32, test bool) int32
}

// Engine は計算エンジンの切り替え(/ne 用)。
type Engine interface {
	Name() string
	UseCPU(cpu bool)
	Compare(on bool)
	Stats() string
}

// Env はコマンドから見たサーバー。
type Env interface {
	Self() Player
	Players() []Player // 参加順
	Find(name string) Player
	Seed() int64
	Broadcast(m Msg)
	// Disguised は発言として送る(chat は ChatSay / ChatEmote、name は発言者の名前の表示)。
	Disguised(text string, chat int32, name Msg)
	Reply(to Player, m Msg)
	// Op は名前のプレイヤーを OP にする(on)か外す。変わったときだけ true。
	Op(name string, on bool) bool
	Engine() Engine
	World() World
}

// requiredLevel は各コマンドに必要な権限レベル(バニラと同じ。/ne は自作)。
var requiredLevel = map[string]int{
	"say": 2, "me": 0, "seed": 2, "list": 0, "tp": 2, "teleport": 2, "gamemode": 2,
	"give": 2, "clear": 2, "op": 3, "deop": 3, "ne": 2,
	"time": 2, "weather": 2, "difficulty": 2,
}

var gameModes = map[string]int{"survival": 0, "creative": 1, "adventure": 2, "spectator": 3}

var modeNames = [...]string{"survival", "creative", "adventure", "spectator"}

// Run は入力(先頭の / なし)を実行する。
func Run(env Env, input string) {
	name, rest := split(input)
	if env.Self().OpLevel() < requiredLevel[name] {
		unknown(env, input) // 権限がないコマンドは存在しないものとして扱う(バニラと同じ)
		return
	}
	switch name {
	case "say":
		if rest == "" {
			incomplete(env, input)
			return
		}
		env.Disguised(rest, ChatSay, playerComp(env.Self()))
	case "me":
		if rest == "" {
			incomplete(env, input)
			return
		}
		env.Disguised(rest, ChatEmote, playerComp(env.Self()))
	case "seed":
		env.Reply(env.Self(), seedMsg(env.Seed()))
	case "list":
		listPlayers(env)
	case "tp", "teleport":
		tp(env, input, rest)
	case "gamemode":
		gamemode(env, input, rest)
	case "give":
		give(env, input, rest)
	case "clear":
		clear(env, input, rest)
	case "op", "deop":
		opCommand(env, input, rest, name == "op")
	case "ne":
		neCommand(env, rest)
	case "time":
		timeCommand(env, env.World(), input, rest)
	case "weather":
		weatherCommand(env, env.World(), input, rest)
	case "difficulty":
		difficultyCommand(env, env.World(), input, rest)
	default:
		unknown(env, input)
	}
}

func split(s string) (string, string) {
	s = strings.TrimLeft(s, " ")
	if i := strings.IndexByte(s, ' '); i >= 0 {
		return s[:i], strings.TrimLeft(s[i+1:], " ")
	}
	return s, ""
}

// token は空白で区切った語と、入力の中での位置。
type token struct {
	text  string
	start int // 入力の中のバイト位置
}

// tokens は rest(入力の末尾の部分)を語に分ける。start は入力全体の中の位置。
func tokens(input, rest string) []token {
	base := len(input) - len(rest)
	var out []token
	for i := 0; i < len(rest); {
		if rest[i] == ' ' {
			i++
			continue
		}
		j := i
		for j < len(rest) && rest[j] != ' ' {
			j++
		}
		out = append(out, token{rest[i:j], base + i})
		i = j
	}
	return out
}

// --- 文言 ---

func text(s string) Msg { return Msg{"text": s} }

func translate(key string, with ...any) Msg {
	if len(with) == 0 {
		return Msg{"translate": key}
	}
	return Msg{"translate": key, "with": append([]any{}, with...)}
}

func colored(s, color string) Msg { return Msg{"text": s, "color": color} }

// playerComp はプレイヤー名(クリックで /tell、ホバーで情報)。バニラの表示と同じ形。
func playerComp(p Player) Msg {
	n := p.Name()
	u := p.UUID()
	var ints []int32
	for i := 0; i < 16; i += 4 {
		ints = append(ints, int32(binary.BigEndian.Uint32(u[i:])))
	}
	return Msg{
		"text":        n,
		"insertion":   n,
		"click_event": Msg{"action": "suggest_command", "command": "/tell " + n + " "},
		"hover_event": Msg{"action": "show_entity", "id": "minecraft:player", "name": n, "uuid": ints},
	}
}

func seedMsg(seed int64) Msg {
	s := strconv.FormatInt(seed, 10)
	return translate("commands.seed.success", Msg{"translate": "chat.square_brackets", "with": []any{
		Msg{
			"text":        s,
			"color":       "green",
			"insertion":   s,
			"click_event": Msg{"action": "copy_to_clipboard", "value": s},
			"hover_event": Msg{"action": "show_text", "value": Msg{"translate": "chat.copy.click"}},
		},
	}})
}

// itemComp はアイテム名(ブロックなら block.、それ以外は item.)。[ ] で囲んでホバーで表示する。
func itemComp(id int32) Msg {
	name := itemName(id)
	key := "item.minecraft." + name
	if _, ok := vanilla.Registries["minecraft:block"]["minecraft:"+name]; ok {
		key = "block.minecraft." + name
	}
	return Msg{"translate": "chat.square_brackets", "color": "white",
		"hover_event": Msg{"action": "show_item", "id": "minecraft:" + name},
		"with":        []any{Msg{"text": "", "extra": []any{Msg{"translate": key}}}}}
}

// unknown は「Unknown or incomplete command」(入力全体に下線)。
func unknown(env Env, input string) {
	env.Reply(env.Self(), errLine("command.unknown.command"))
	env.Reply(env.Self(), contextLine(input, true))
}

// incomplete は入力が途中で終わったとき(下線なし)。
func incomplete(env Env, input string) {
	env.Reply(env.Self(), errLine("command.unknown.command"))
	env.Reply(env.Self(), contextLine(input, false))
}

func errLine(key string, with ...any) Msg {
	return Msg{"color": "red", "text": "", "extra": []any{translate(key, with...)}}
}

// contextLine はバニラの「...ここ <--[HERE]」の行。長い入力は前を「...」で省く。
func contextLine(input string, underline bool) Msg {
	var parts []any
	if !underline && len(input) > 10 {
		parts = append(parts, text("..."), text(input[len(input)-10:]))
	} else if underline {
		head := colored(input, "red")
		head["underlined"] = int8(1)
		parts = append(parts, head)
	} else {
		parts = append(parts, text(input))
	}
	parts = append(parts, Msg{"color": "red", "italic": int8(1), "translate": "command.context.here"})
	return wrapContext(input, parts)
}

// argContext は引数の位置(input[at:])を下線で示す行(バニラの引数エラーの形)。
func argContext(input string, at int) Msg {
	prefix := input[:at]
	var parts []any
	if len(prefix) > 10 {
		parts = append(parts, text("..."), text(prefix[len(prefix)-10:]))
	} else {
		parts = append(parts, text(prefix))
	}
	bad := colored(input[at:], "red")
	bad["underlined"] = int8(1)
	parts = append(parts, bad, Msg{"color": "red", "italic": int8(1), "translate": "command.context.here"})
	return wrapContext(input, parts)
}

func wrapContext(input string, parts []any) Msg {
	return Msg{"color": "red", "text": "", "extra": []any{Msg{
		"click_event": Msg{"action": "suggest_command", "command": "/" + input},
		"color":       "gray",
		"text":        "",
		"extra":       parts,
	}}}
}

// --- say / me / list / tp / gamemode ---

func listPlayers(env Env) {
	ps := env.Players()
	var names []any
	for i, p := range ps {
		if i > 0 {
			names = append(names, colored(", ", "gray"))
		}
		names = append(names, playerComp(p))
	}
	env.Broadcast(translate("commands.list.players", text(strconv.Itoa(len(ps))), text("20"),
		Msg{"text": "", "extra": names}))
}

func tp(env Env, input, rest string) {
	args := strings.Fields(rest)
	self := env.Self()
	switch len(args) {
	case 1:
		dst := env.Find(args[0])
		if dst == nil {
			env.Reply(self, errLine("argument.entity.notfound.entity"))
			return
		}
		x, y, z := dst.Pos()
		self.Teleport(x, y, z)
		env.Reply(self, translate("commands.teleport.success.entity.single", playerComp(self), playerComp(dst)))
	case 2:
		target := env.Find(args[0])
		if target == nil {
			env.Reply(self, errLine("argument.entity.notfound.entity"))
			return
		}
		dst := env.Find(args[1])
		if dst == nil {
			env.Reply(self, errLine("argument.entity.notfound.entity"))
			return
		}
		x, y, z := dst.Pos()
		target.Teleport(x, y, z)
		env.Reply(self, translate("commands.teleport.success.entity.single", playerComp(target), playerComp(dst)))
	case 3:
		x, y, z, ok := coords(self, args)
		if !ok {
			incomplete(env, input)
			return
		}
		self.Teleport(x, y, z)
		env.Reply(self, translate("commands.teleport.success.location.single", playerComp(self),
			text(fmt6(x)), text(fmt6(y)), text(fmt6(z))))
	default:
		incomplete(env, input)
	}
}

// coords は座標を読む。~ は今の位置からの差。整数だけで書いた絶対座標は、x と z をブロックの中心にする(バニラと同じ)。
func coords(self Player, args []string) (float64, float64, float64, bool) {
	cx, cy, cz := self.Pos()
	center := true
	for _, a := range args {
		if strings.Contains(a, ".") {
			center = false
		}
	}
	base := [3]float64{cx, cy, cz}
	var out [3]float64
	for i, a := range args {
		if strings.HasPrefix(a, "~") {
			off := 0.0
			if len(a) > 1 {
				v, err := strconv.ParseFloat(a[1:], 64)
				if err != nil {
					return 0, 0, 0, false
				}
				off = v
			}
			out[i] = base[i] + off
			continue
		}
		v, err := strconv.ParseFloat(a, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, 0, 0, false
		}
		if center && i != 1 {
			v += 0.5
		}
		out[i] = v
	}
	return out[0], out[1], out[2], true
}

// fmt6 は Java の %f と同じ(小数点以下 6 桁)。
func fmt6(v float64) string { return fmt.Sprintf("%.6f", v) }

func gamemode(env Env, input, rest string) {
	args := strings.Fields(rest)
	if len(args) == 0 {
		incomplete(env, "gamemode")
		return
	}
	mode, ok := gameModes[args[0]]
	if !ok {
		env.Reply(env.Self(), errLine("argument.gamemode.invalid", text(args[0])))
		env.Reply(env.Self(), contextLine("gamemode "+rest, false))
		return
	}
	self := env.Self()
	target := self
	if len(args) >= 2 {
		target = env.Find(args[1])
		if target == nil {
			env.Reply(self, errLine("argument.entity.notfound.player"))
			return
		}
	}
	target.SetGameMode(mode)
	gm := translate("gameMode." + modeNames[mode])
	if target == self {
		env.Reply(self, translate("commands.gamemode.success.self", gm))
		return
	}
	env.Reply(self, translate("commands.gamemode.success.other", playerComp(target), gm))
	env.Reply(target, translate("commands.gamemode.success.self", gm))
}

// --- give / clear / op ---

// itemLookup は名前(minecraft: は省略可)から item の番号を引く。
func itemLookup(name string) (int32, string, bool) {
	full := name
	if !strings.Contains(name, ":") {
		full = "minecraft:" + name
	}
	id, ok := vanilla.Registries["minecraft:item"][full]
	return id, full, ok
}

// itemNames は番号から名前(minecraft: なし)。
var itemNames = func() map[int32]string {
	m := map[int32]string{}
	for n, v := range vanilla.Registries["minecraft:item"] {
		m[v] = strings.TrimPrefix(n, "minecraft:")
	}
	return m
}()

func itemName(id int32) string { return itemNames[id] }

// maxStack は最大スタック数(表にないものは 64)。
func maxStack(id int32) int32 {
	if v, ok := stackExceptions[itemName(id)]; ok {
		return v
	}
	return 64
}

func give(env Env, input, rest string) {
	toks := tokens(input, rest)
	if len(toks) < 2 || len(toks) > 3 {
		incomplete(env, input)
		return
	}
	self := env.Self()
	target := env.Find(toks[0].text)
	if target == nil {
		env.Reply(self, errLine("argument.entity.notfound.player"))
		return
	}
	id, full, ok := itemLookup(toks[1].text)
	if !ok {
		env.Reply(self, errLine("argument.item.id.invalid", text(full)))
		env.Reply(self, argContext(input, toks[1].start))
		return
	}
	count := int32(1)
	if len(toks) == 3 {
		n, err := strconv.Atoi(toks[2].text)
		if err != nil {
			incomplete(env, input)
			return
		}
		if n < 1 {
			env.Reply(self, errLine("argument.integer.low", text("1"), text(strconv.Itoa(n))))
			env.Reply(self, argContext(input, toks[2].start))
			return
		}
		count = int32(n)
	}
	ms := maxStack(id)
	if limit := 100 * ms; count > limit {
		env.Reply(self, errLine("commands.give.failed.toomanyitems", text(strconv.Itoa(int(limit))), itemComp(id)))
		return
	}
	target.Give(id, ms, count)
	env.Reply(self, translate("commands.give.success.single", text(strconv.Itoa(int(count))), itemComp(id), playerComp(target)))
}

func clear(env Env, input, rest string) {
	toks := tokens(input, rest)
	self := env.Self()
	target := self
	if len(toks) >= 1 {
		target = env.Find(toks[0].text)
		if target == nil {
			env.Reply(self, errLine("argument.entity.notfound.player"))
			return
		}
	}
	item := int32(-1)
	if len(toks) >= 2 {
		id, full, ok := itemLookup(toks[1].text)
		if !ok {
			env.Reply(self, errLine("argument.item.id.invalid", text(full)))
			env.Reply(self, argContext(input, toks[1].start))
			return
		}
		item = id
	}
	limit := int32(-1)
	test := false
	if len(toks) == 3 {
		n, err := strconv.Atoi(toks[2].text)
		if err != nil || n < 0 {
			incomplete(env, input)
			return
		}
		limit = int32(n)
		test = n == 0
	}
	if len(toks) > 3 {
		incomplete(env, input)
		return
	}
	n := target.Clear(item, limit, test)
	if n == 0 {
		env.Reply(self, errLine("clear.failed.single", playerComp(target)))
		return
	}
	key := "commands.clear.success.single"
	if test {
		key = "commands.clear.test.single"
	}
	env.Reply(self, translate(key, text(strconv.Itoa(int(n))), playerComp(target)))
}

func opCommand(env Env, input, rest string, on bool) {
	names := strings.Fields(rest)
	if len(names) == 0 {
		incomplete(env, input)
		return
	}
	self := env.Self()
	for _, n := range names {
		if env.Op(n, on) {
			if on {
				env.Reply(self, translate("commands.op.success", text(n)))
			} else {
				env.Reply(self, translate("commands.deop.success", text(n)))
			}
			continue
		}
		if on {
			env.Reply(self, errLine("commands.op.failed"))
		} else {
			env.Reply(self, errLine("commands.deop.failed"))
		}
	}
}

// --- /ne(計算エンジン。前の /engine /compare /stats をまとめた) ---

const neUsage = "/ne engine npu|cpu  計算エンジンの切り替え\n/ne compare on|off  NPU と CPU の結果・速度を比較\n/ne stats  今の状態"

func neCommand(env Env, rest string) {
	self := env.Self()
	sub, arg := split(rest)
	switch sub {
	case "", "help":
		for _, l := range strings.Split(neUsage, "\n") {
			env.Reply(self, colored(l, "white"))
		}
	case "engine":
		if arg != "npu" && arg != "cpu" {
			env.Reply(self, colored("/ne engine npu|cpu", "red"))
			return
		}
		e := env.Engine()
		e.UseCPU(arg == "cpu")
		env.Broadcast(colored("計算エンジン: "+e.Name(), "aqua"))
	case "compare":
		if arg != "on" && arg != "off" {
			env.Reply(self, colored("/ne compare on|off", "red"))
			return
		}
		env.Engine().Compare(arg == "on")
		env.Broadcast(colored(fmt.Sprintf("比較モード: %v", arg == "on"), "aqua"))
	case "stats":
		env.Reply(self, colored(env.Engine().Stats(), "aqua"))
	default:
		env.Reply(self, colored("知らないサブコマンドです。/ne help", "red"))
	}
}

// Encode は文字列コンポーネントをネットワーク上の NBT の形にする。
func Encode(m Msg) []byte {
	var b strings.Builder
	if err := nbt.WriteNetwork(&b, m); err != nil {
		panic("コンポーネントが書けない: " + err.Error())
	}
	return []byte(b.String())
}

// MaxStack はアイテム番号の最大スタック数(バニラの max_stack_size。表にないものは 64)。
func MaxStack(id int32) int32 { return maxStack(id) }
