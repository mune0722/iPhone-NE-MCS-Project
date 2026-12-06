package command

import (
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
)

// --- /ne(計算エンジン。前の /engine /compare /stats をまとめた) ---

const neUsage = "/ne engine npu|cpu  計算エンジンの切り替え\n/ne compare on|off  NPU と CPU の結果・速度を比較\n/ne stats  今の状態"

func init() {
	register("ne", func(c *Ctx) (int, error) { return neCommand(c, ""), nil })
	register("ne <args>", func(c *Ctx) (int, error) { return neCommand(c, c.Str("args")), nil })
}

func split(s string) (string, string) {
	s = strings.TrimLeft(s, " ")
	if i := strings.IndexByte(s, ' '); i >= 0 {
		return s[:i], strings.TrimLeft(s[i+1:], " ")
	}
	return s, ""
}

func neCommand(c *Ctx, rest string) int {
	env := c.Src.Env
	sub, arg := split(rest)
	say := func(m Msg) { c.Src.SendSystemMessage(m) }
	switch sub {
	case "", "help":
		for _, l := range strings.Split(neUsage, "\n") {
			say(colored(l, "white"))
		}
	case "engine":
		if arg != "npu" && arg != "cpu" {
			say(colored("/ne engine npu|cpu", "red"))
			return 0
		}
		e := env.Engine()
		e.UseCPU(arg == "cpu")
		env.Broadcast(colored("計算エンジン: "+e.Name(), "aqua"))
	case "compare":
		if arg != "on" && arg != "off" {
			say(colored("/ne compare on|off", "red"))
			return 0
		}
		env.Engine().Compare(arg == "on")
		env.Broadcast(colored(fmt.Sprintf("比較モード: %v", arg == "on"), "aqua"))
	case "stats":
		say(colored(env.Engine().Stats(), "aqua"))
	default:
		say(colored("知らないサブコマンドです。/ne help", "red"))
		return 0
	}
	return 1
}

// CommandsPacket は権限レベルに合わせた commands パケット(枠つき)。バニラ 26.3 が送った木に、自作の /ne を足したもの。
func CommandsPacket(level int) []byte {
	lv := min(max(level, 0), 4)
	body := patchCommandsBody(registry.CommandsBody(lv), lv)
	return append(binary.AppendUvarint(nil, uint64(len(body))), body...)
}

// patchCommandsBody は木の末尾に /ne の 2 つの節を足し、根の子に ne を加える(レベル 2 以上のみ)。
func patchCommandsBody(body []byte, lv int) []byte {
	if lv < 2 {
		return body
	}
	r := &rd{b: body}
	pkt := r.varint()
	n := r.varint()
	// 節を 1 つずつ読み飛ばして、根(節 0)の位置と末尾を求める
	type span struct{ start, end int }
	off := func() int { return len(body) - len(r.b) }
	spans := make([]span, n)
	for i := 0; i < n && r.err == nil; i++ {
		st := off()
		flags := r.u8()
		cn := r.varint()
		for j := 0; j < cn; j++ {
			r.varint()
		}
		if flags&8 != 0 {
			r.varint()
		}
		nd := &Node{}
		if flags&3 != 0 {
			r.str()
		}
		if flags&3 == 2 {
			nd.Parser = r.varint()
			readProps(r, nd)
			if flags&0x10 != 0 {
				r.str()
			}
		}
		spans[i] = span{st, off()}
	}
	if r.err != nil {
		return body
	}
	endNodes := off()
	// 根の作り直し
	rr := &rd{b: body[spans[0].start:spans[0].end]}
	flags := rr.u8()
	cn := rr.varint()
	var kids []int
	for j := 0; j < cn; j++ {
		kids = append(kids, rr.varint())
	}
	_ = rr
	neIdx, argsIdx := n, n+1
	kids = append(kids, neIdx)

	var out []byte
	out = binary.AppendUvarint(out, uint64(pkt))
	out = binary.AppendUvarint(out, uint64(n+2))
	// 根
	out = append(out, flags)
	out = binary.AppendUvarint(out, uint64(len(kids)))
	for _, k := range kids {
		out = binary.AppendUvarint(out, uint64(k))
	}
	out = append(out, body[spans[0].end:endNodes]...)
	// ne: literal(1) + executable(4)、子は args
	out = append(out, 1|4)
	out = binary.AppendUvarint(out, 1)
	out = binary.AppendUvarint(out, uint64(argsIdx))
	out = binary.AppendUvarint(out, 2)
	out = append(out, 'n', 'e')
	// args: argument(2) + executable(4)、string greedy(parser 5, kind 2)
	out = append(out, 2|4)
	out = binary.AppendUvarint(out, 0)
	out = binary.AppendUvarint(out, 4)
	out = append(out, 'a', 'r', 'g', 's')
	out = binary.AppendUvarint(out, ArgString)
	out = binary.AppendUvarint(out, 2)
	out = append(out, body[endNodes:]...)
	return out
}
