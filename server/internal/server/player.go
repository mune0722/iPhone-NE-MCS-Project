package server

import (
	"bufio"
	"fmt"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/advancement"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

type Player struct {
	s    *Server
	conn net.Conn
	r    *bufio.Reader
	name string
	uuid [16]byte
	addr string
	eid  int32

	// tick ループの中だけで触る
	x, y, z      float64
	yaw, pitch   float32
	sneak        bool
	adv          *advancement.Player // 進捗
	recipes      recipeBook          // レシピブック
	advSig       []invSlot           // 前回の持ち物(inventory_changed の差分用)
	rootVehicle  map[string]any      // 読み込んだ RootVehicle(参加後に乗せ直す)
	onGround     bool
	delayedDig   bool // hasDelayedDestroy
	delayedPos   [3]int
	delayedStart int64
	sv           survival // 体力・空腹など
	menu         *menu    // 開いている画面
	carried      stack    // カーソルで持っているアイテム
	digging      bool     // 採掘中(サバイバル)
	digPos       [3]int   // 採掘中のブロック
	digStart     int64    // 採掘を始めた tick
	moved        bool
	joined       bool
	held         int
	gamemode     int       // 0 サバイバル / 1 クリエイティブ / 2 アドベンチャー / 3 スペクテイター
	inv          [46]stack // インベントリ(窓 0 の番号どおり)
	opLevel      int       // 権限レベル(0〜4)
	tpID         int32
	sleepPos     *[3]int        // 寝ているベッド(頭)の場所
	sleepCount   int            // sleepCounter(寝てからの tick。起きた後は 110 まで数える)
	respawn      *respawnConfig // リスポーン地点
	keptInv      bool           // 直前の死で持ち物を残した(keep_inventory)

	// 送ったチャンクと、これから送るチャンク
	chunks       map[[2]int]bool
	centerX      int
	centerZ      int
	queue        [][2]int
	needRecenter bool

	out       chan []byte
	closeOnce sync.Once
	closed    chan struct{}
	kaID      atomic.Int64
	kaSent    atomic.Int64
	ping      atomic.Int64
}

func newPlayer(s *Server, c net.Conn, r *bufio.Reader, name string, uuid [16]byte) *Player {
	mode := 1 // テストで Server なしのときはクリエイティブ
	if s != nil {
		mode = s.cfg.GameMode
	}
	p := &Player{
		s: s, conn: c, r: r, name: name, uuid: uuid, gamemode: mode, sv: newSurvival(),
		out: make(chan []byte, 8192), closed: make(chan struct{}),
		chunks: map[[2]int]bool{},
	}
	if s == nil {
		p.initInventory() // テスト用
	}
	return p
}

func (p *Player) writeNow(b []byte) { p.conn.Write(b) }

// expect は指定IDのパケットが来るまで読む(それ以外は読み捨て)。
func (p *Player) expect(id int32, f func(*proto.R)) error {
	for i := 0; i < 64; i++ {
		frame, err := proto.ReadFrame(p.r)
		if err != nil {
			return err
		}
		r := proto.NewR(frame)
		got := r.VarInt()
		if got == proto.SCfgKeepAlive && id != proto.SCfgKeepAlive && id != proto.SLoginAck {
			continue
		}
		if got == id {
			if f != nil {
				f(r)
			}
			return r.Err
		}
	}
	return fmt.Errorf("パケット 0x%02X が来ない", id)
}

func (p *Player) startWriter() {
	go func() {
		w := bufio.NewWriterSize(p.conn, 256<<10)
		for {
			select {
			case b := <-p.out:
				w.Write(b)
				// 溜まっている分をまとめて書く
				for more := true; more; {
					select {
					case b2 := <-p.out:
						w.Write(b2)
					default:
						more = false
					}
				}
				if err := w.Flush(); err != nil {
					p.close()
					return
				}
			case <-p.closed:
				return
			}
		}
	}()
}

func (p *Player) send(b []byte) {
	select {
	case p.out <- b:
	case <-p.closed:
	default:
		p.s.Logs.Warn("%s への送信が詰まったので切断します", p.name)
		p.close()
	}
}

func (p *Player) close() {
	p.closeOnce.Do(func() {
		close(p.closed)
		p.conn.Close()
	})
}

// closeAfterFlush は送ったパケットが出るのを少し待ってから切る(キックの文言を届けるため)。
func (p *Player) closeAfterFlush() { time.AfterFunc(300*time.Millisecond, p.close) }

func (p *Player) systemMsg(msg, color string) {
	pk := proto.NewPacket(proto.PSystemChat)
	pk.TextNBTColor(msg, color)
	pk.Bool(false)
	p.send(pk.Frame())
}

func (p *Player) teleport() { p.teleportRel(0) }

// teleportRel は ClientboundPlayerPositionPacket(relatives は Relative のビット)。向きを相対(0)にすると今の向きのまま。
func (p *Player) teleportRel(rel uint32) {
	p.tpID++
	pk := proto.NewPacket(proto.PPosition)
	pk.VarInt(p.tpID)
	pk.F64(p.x)
	pk.F64(p.y)
	pk.F64(p.z)
	pk.F64(0)
	pk.F64(0)
	pk.F64(0)
	if rel&24 != 0 { // Y_ROT | X_ROT: 向きは差(0)
		pk.F32(0)
		pk.F32(0)
	} else {
		pk.F32(p.yaw)
		pk.F32(p.pitch)
	}
	pk.U32(rel)
	p.send(pk.Frame())
}

func (p *Player) keepAlive() {
	id := time.Now().UnixNano()
	p.kaID.Store(id)
	p.kaSent.Store(id)
	pk := proto.NewPacket(proto.PKeepAlive)
	pk.I64(id)
	p.send(pk.Frame())
}

func writeSlot(pk *proto.W, item int32, count int32) {
	writeStack(pk, stack{id: item, n: count})
}

// compDamage は data_component_type の minecraft:damage の番号。
var compDamage = vanilla.Registries["minecraft:data_component_type"]["minecraft:damage"]

// writeStack は ItemStack.OPTIONAL_STREAM_CODEC(数・アイテム・部品の差分 追加/削除)。
func writeStack(pk *proto.W, st stack) {
	if st.empty() {
		pk.VarInt(0)
		return
	}
	pk.VarInt(st.n)
	pk.VarInt(st.id)
	added := int32(0)
	if st.dmg != 0 {
		added++
	}
	list := parseEnch(st.ench)
	if len(list) > 0 {
		added++
	}
	chg := chargedList(st.chg)
	if len(chg) > 0 {
		added++
	}
	nc, cbody := encodeCompWire(st.comp)
	added += nc
	pk.VarInt(added)
	pk.VarInt(0)
	pk.Write(cbody)
	if st.dmg != 0 {
		pk.VarInt(compDamage)
		pk.VarInt(st.dmg)
	}
	if len(list) > 0 {
		pk.VarInt(compEnchantments)
		pk.VarInt(int32(len(list)))
		for _, e := range list {
			pk.VarInt(registry.Entries["minecraft:enchantment"][e.id])
			pk.VarInt(e.level)
		}
	}
	if len(chg) > 0 { // minecraft:charged_projectiles(ItemStack のリスト)
		pk.VarInt(compChargedProjectiles)
		pk.VarInt(int32(len(chg)))
		for _, n := range chg {
			writeStack(pk, stack{id: item.ID(n), n: 1})
		}
	}
}

// compChargedProjectiles は data_component_type の minecraft:charged_projectiles の番号。
var compChargedProjectiles = vanilla.Registries["minecraft:data_component_type"]["minecraft:charged_projectiles"]

// chargedList は stack.chg を読む。
func chargedList(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

// compEnchantments は data_component_type の minecraft:enchantments の番号。
var compEnchantments = vanilla.Registries["minecraft:data_component_type"]["minecraft:enchantments"]

type enchEntry struct {
	id    string
	level int32
}

// parseEnch は stack.ench を読む。
func parseEnch(s string) []enchEntry {
	if s == "" {
		return nil
	}
	var out []enchEntry
	for _, part := range strings.Split(s, ",") {
		id, lv, _ := strings.Cut(part, "=")
		n, _ := strconv.Atoi(lv)
		out = append(out, enchEntry{id, int32(n)})
	}
	return out
}

// formatEnch は parseEnch の逆(id の昇順にそろえる)。
func formatEnch(list []enchEntry) string {
	sort.Slice(list, func(i, j int) bool { return list[i].id < list[j].id })
	parts := make([]string, len(list))
	for i, e := range list {
		parts[i] = e.id + "=" + strconv.Itoa(int(e.level))
	}
	return strings.Join(parts, ",")
}

// readStack は ItemStack.OPTIONAL_STREAM_CODEC を読む。知らない部品が来たらそこで読むのをやめる(以降の部品は捨てる)。
// 部品は最後のフィールドなので、ここで止めても後ろの読み取りには影響しない使い方に限る。
func readStack(r *proto.R) stack {
	n := r.VarInt()
	if n <= 0 {
		return stack{}
	}
	st := stack{id: r.VarInt(), n: n}
	added := r.VarInt()
	removed := r.VarInt() // 削除の数(型の番号が追加の後に並ぶ)
	rest := map[string]any{}
	finish := func() stack {
		st.comp = encodeComp(rest)
		return st
	}
	for i := int32(0); i < added; i++ {
		id := r.VarInt()
		switch id {
		case compDamage:
			st.dmg = r.VarInt()
		case compEnchantments:
			names := registryNames("minecraft:enchantment")
			var list []enchEntry
			for k := r.VarInt(); k > 0; k-- {
				idx, lv := r.VarInt(), r.VarInt()
				if idx >= 0 && int(idx) < len(names) {
					list = append(list, enchEntry{names[idx], lv})
				}
			}
			st.ench = formatEnch(list)
		case compChargedProjectiles:
			var names []string
			for k := r.VarInt(); k > 0 && r.Err == nil; k-- {
				if c := readStack(r); !c.empty() {
					names = append(names, item.Name(c.id))
				}
			}
			st.chg = strings.Join(names, ",")
		default:
			cc := compCodecs[id]
			if cc == nil || r.Err != nil {
				return finish()
			}
			v, ok := cc.read(r)
			if !ok {
				return finish()
			}
			rest[cc.name] = v
		}
	}
	for i := int32(0); i < removed && r.Err == nil; i++ {
		r.VarInt()
	}
	return finish()
}

func (p *Player) sendInventory() {
	pk := proto.NewPacket(proto.PWindowItems)
	pk.VarInt(0)
	pk.VarInt(0)
	pk.VarInt(46)
	for slot := 0; slot < 46; slot++ {
		writeStack(pk, p.inv[slot])
	}
	writeSlot(pk, 0, 0)
	p.send(pk.Frame())
}

// readLoop はプレイ中のパケットを読み、処理を tick ループに渡す。
func (p *Player) readLoop() {
	s := p.s
	defer func() {
		p.close()
		s.enqueue(func() { s.leave(p) })
	}()
	for {
		p.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		frame, err := proto.ReadFrame(p.r)
		if err != nil {
			return
		}
		r := proto.NewR(frame)
		id := r.VarInt()
		switch id {
		case proto.SPPosition:
			x, y, z := r.F64(), r.F64(), r.F64()
			g := r.U8()&1 != 0
			s.enqueue(func() {
				if p.sleeping() { // 眠っている間の位置はサーバーが決める
					return
				}
				dx, dy, dz, was := x-p.x, y-p.y, z-p.z, p.onGround
				p.x, p.y, p.z, p.onGround, p.moved = x, y, z, g, true
				s.afterMove(p, dx, dy, dz, was, g)
			})
		case proto.SPPositionLook:
			x, y, z := r.F64(), r.F64(), r.F64()
			yaw, pitch := r.F32(), r.F32()
			g := r.U8()&1 != 0
			s.enqueue(func() {
				if p.sleeping() || s.isPassenger(p.eid) { // 乗っている間は位置は乗り物が決める
					p.yaw, p.pitch, p.moved = yaw, pitch, true
					return
				}
				dx, dy, dz, was := x-p.x, y-p.y, z-p.z, p.onGround
				p.x, p.y, p.z, p.yaw, p.pitch, p.onGround, p.moved = x, y, z, yaw, pitch, g, true
				s.afterMove(p, dx, dy, dz, was, g)
			})
		case proto.SPLook:
			yaw, pitch := r.F32(), r.F32()
			s.enqueue(func() { p.yaw, p.pitch, p.moved = yaw, pitch, true })
		case proto.SPInput:
			sneak := r.U8()&32 != 0
			s.enqueue(func() { p.sneak = sneak })
		case proto.SPKeepAlive:
			if v := r.I64(); v == p.kaID.Load() {
				p.ping.Store(time.Since(time.Unix(0, p.kaSent.Load())).Milliseconds())
			}
		case proto.SPDig:
			status := r.VarInt()
			x, y, z := r.Position()
			r.I8()
			seq := r.VarInt()
			s.enqueue(func() {
				s.digAction(p, status, x, y, z)
				ack := proto.NewPacket(proto.PAckDigging)
				ack.VarInt(seq)
				p.send(ack.Frame())
			})
		case proto.SPPlace:
			r.VarInt()
			x, y, z := r.Position()
			face := int(r.VarInt())
			cur := [3]float64{float64(r.F32()), float64(r.F32()), float64(r.F32())}
			r.Bool()
			r.Bool()
			seq := r.VarInt()
			s.enqueue(func() {
				s.place(p, x, y, z, face, cur)
				ack := proto.NewPacket(proto.PAckDigging)
				ack.VarInt(seq)
				p.send(ack.Frame())
			})
		case proto.SPHeldItem:
			slot := int(r.I16())
			if slot >= 0 && slot < 9 {
				s.enqueue(func() { p.held = slot; p.stopUsing() })
			}
		case pContainerClick:
			cid := r.VarInt()
			r.VarInt() // stateId(クライアントの予想。こちらは毎回すべて送り直す)
			slot := int(r.I16())
			button := int(int8(r.U8()))
			kind := int(r.VarInt())
			s.enqueue(func() { p.handleClick(cid, slot, button, kind) })
		case pContainerButton:
			cid := r.VarInt()
			id := int(r.VarInt())
			s.enqueue(func() { s.containerButton(p, cid, id) })
		case pRenameItem:
			name := r.String()
			s.enqueue(func() { s.renameItem(p, name) })
		case pInteract:
			eid := r.VarInt()
			hand := int(r.VarInt())
			s.enqueue(func() { s.handleInteract(p, eid, hand) })
		case pAttack:
			eid := r.VarInt()
			s.enqueue(func() { s.handleAttack(p, eid) })
		case pUseItem:
			hand := r.VarInt()
			seq := r.VarInt()
			s.enqueue(func() {
				s.useItem(p, hand)
				ack := proto.NewPacket(proto.PAckDigging)
				ack.VarInt(seq)
				p.send(ack.Frame())
			})
		case pClientCmd:
			if r.VarInt() == 0 { // PERFORM_RESPAWN
				s.enqueue(func() { s.respawn(p) })
			}
		case pPlayerCmd:
			r.VarInt()
			switch r.VarInt() {
			case 0: // STOP_SLEEPING
				s.enqueue(func() { s.stopSleepInBed(p, false, true) })
			case 1:
				s.enqueue(func() { p.sv.sprinting = true })
			case 2:
				s.enqueue(func() { p.sv.sprinting = false })
			case 6: // START_FALL_FLYING
				s.enqueue(func() {
					if !s.tryToStartFallFlying(p) {
						p.sv.fallFlying = false // stopFallFlying
					}
				})
			}
		case pContainerClose:
			cid := r.VarInt()
			s.enqueue(func() {
				if cid == p.cur().id {
					p.closeMenu(true)
				}
			})
		case proto.SPCreativeSlot:
			slot := int(r.I16())
			st := readStack(r)
			if slot >= 0 && slot < 46 {
				s.enqueue(func() {
					p.setSlot(slot, st.id, st.n)
					if slot >= 0 && slot < 46 {
						p.inv[slot].dmg, p.inv[slot].ench, p.inv[slot].chg, p.inv[slot].comp = st.dmg, st.ench, st.chg, st.comp
					}
					if slot >= 1 && slot <= 4 && !p.cur().table {
						p.updateResult()
						p.sendInventory()
					}
				})
			}
		case proto.SPChatMessage:
			msg := r.String()
			s.enqueue(func() {
				s.Logs.Info("<%s> %s", p.name, msg)
				s.chat(fmt.Sprintf("<%s> %s", p.name, msg), "white")
			})
		case proto.SPChatCommand:
			cmd := r.String()
			s.enqueue(func() { s.command(p, cmd) })
		}
	}
}

var (
	regNames   = map[string][]string{}
	regNamesMu sync.Mutex
)

// registryNames は登録簿の番号 → 名前の表。
func registryNames(reg string) []string {
	regNamesMu.Lock()
	defer regNamesMu.Unlock()
	if n, ok := regNames[reg]; ok {
		return n
	}
	m := registry.Entries[reg]
	out := make([]string, len(m)+1)
	for name, id := range m {
		if int(id) >= len(out) {
			out = append(out, make([]string, int(id)-len(out)+1)...)
		}
		out[id] = name
	}
	regNames[reg] = out
	return out
}
