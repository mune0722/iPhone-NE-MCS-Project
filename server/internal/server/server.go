// Package server は Minecraft Java 版 1.21.4 の最小限のサーバー本体。
//
// ワールドの計算はすべて engine.Engine に任せ(iOS では Neural Engine)、
// ここでは通信・プレイヤー操作の反映・差分の送信だけをする。
package server

import (
	"bufio"
	crand "crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"net"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/engine"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/palette"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/world"
)

const (
	TickRate         = 20
	WaterEvery       = 5  // 水はバニラと同じく 5tick ごと
	LightEvery       = 4  // 光の更新を送る間隔
	CompareEvery     = 20 // 比較モードで CPU 版も回す間隔
	KeepAliveEvery   = 200
	SpawnBX, SpawnBZ = 24, 24
	SpawnX, SpawnZ   = SpawnBX + 0.5, SpawnBZ + 0.5
)

type Config struct {
	Port int
	MOTD string
	Seed int64
}

type Server struct {
	cfg  Config
	Logs *LogBuf

	ln      net.Listener
	quit    chan struct{}
	running atomic.Bool
	wg      sync.WaitGroup

	events chan func()

	// 以下は tick ループの中だけで触る
	world      *world.World
	main       engine.Engine
	cpu        *engine.CPU
	useCPU     bool
	compare    bool
	players    map[int32]*Player
	nextEID    int32
	tick       int64
	rnd        *rand.Rand
	inBuf      []byte
	prevSky    []byte
	prevBlock  []byte
	stats      *statsAcc
	snapMu     sync.Mutex
	snap       Stats
	engineName string
}

func New(cfg Config, main engine.Engine) *Server {
	if cfg.Port == 0 {
		cfg.Port = 25565
	}
	if cfg.MOTD == "" {
		cfg.MOTD = "iPhone Neural Engine Server"
	}
	cpu := engine.NewCPU(world.Shape)
	s := &Server{
		cfg: cfg, Logs: NewLogBuf(2000), events: make(chan func(), 4096),
		world: world.New(cfg.Seed), main: main, cpu: cpu, players: map[int32]*Player{},
		nextEID: 1, rnd: rand.New(rand.NewSource(cfg.Seed + 1)),
		prevSky: make([]byte, world.Shape.N()), prevBlock: make([]byte, world.Shape.N()),
		stats: newStatsAcc(),
	}
	if main == nil {
		s.main = cpu
		s.useCPU = true
	}
	return s
}

// Start はポートを開いて tick ループを始める。
func (s *Server) Start() error {
	if s.running.Load() {
		return errors.New("すでに起動しています")
	}
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", s.cfg.Port))
	if err != nil {
		return err
	}
	s.ln = ln
	s.quit = make(chan struct{})
	s.running.Store(true)
	s.Logs.Info("サーバー起動 ポート %d / Minecraft %s / エンジン: %s", s.cfg.Port, proto.Version, s.current().Name())

	// 最初の1回を回して光などを埋めてから受け付ける
	s.step()
	s.world.MarkAllSent()
	copy(s.prevSky, s.world.SkyLight)
	copy(s.prevBlock, s.world.BlockLight)

	s.wg.Add(2)
	go s.acceptLoop()
	go s.tickLoop()
	return nil
}

func (s *Server) Stop() {
	if !s.running.Load() {
		return
	}
	s.running.Store(false)
	close(s.quit)
	s.ln.Close()
	s.wg.Wait()
	for _, p := range s.players {
		p.close()
	}
	s.players = map[int32]*Player{}
	s.Logs.Info("サーバー停止")
}

func (s *Server) Running() bool { return s.running.Load() }

func (s *Server) current() engine.Engine {
	if s.useCPU {
		return s.cpu
	}
	return s.main
}

// SetMode はエンジンの切り替え("npu" / "cpu")と比較モードの設定。どのスレッドから呼んでもよい。
func (s *Server) SetMode(useCPU, compare bool) {
	s.enqueue(func() {
		if s.useCPU != useCPU || s.compare != compare {
			s.useCPU = useCPU && s.main != s.cpu || s.main == s.cpu
			s.compare = compare
			s.Logs.Info("エンジン: %s / 比較モード: %v", s.current().Name(), s.compare)
		}
	})
}

func (s *Server) enqueue(f func()) {
	select {
	case s.events <- f:
	default:
		s.Logs.Warn("イベントが詰まっています")
	}
}

func (s *Server) acceptLoop() {
	defer s.wg.Done()
	for {
		c, err := s.ln.Accept()
		if err != nil {
			if s.running.Load() {
				s.Logs.Err("接続の受け付けに失敗: %v", err)
				continue
			}
			return
		}
		go s.handleConn(c)
	}
}

func (s *Server) tickLoop() {
	defer s.wg.Done()
	t := time.NewTicker(time.Second / TickRate)
	defer t.Stop()
	for {
		select {
		case <-s.quit:
			return
		case <-t.C:
			start := time.Now()
		drain:
			for {
				select {
				case f := <-s.events:
					f()
				default:
					break drain
				}
			}
			s.step()
			s.stats.tickDone(time.Since(start))
			s.publish()
		}
	}
}

// step は1tickぶん進める。
func (s *Server) step() {
	s.tick++
	w := s.world
	n := world.Shape.N()
	players := make([]byte, n)
	for _, p := range s.players {
		x, y, z := int(floor(p.x)), int(floor(p.y)), int(floor(p.z))
		if world.InRegion(x, y, z) {
			players[world.Idx(x, y, z)] = 1
		}
	}
	s.inBuf = w.EngineInput(s.rnd, players, s.inBuf)

	eng := s.current()
	t0 := time.Now()
	out, err := eng.Tick(s.inBuf)
	engTime := time.Since(t0)
	if err != nil {
		s.Logs.Err("%s でエラー: %v → CPU 版に切り替えます", eng.Name(), err)
		s.useCPU = true
		eng = s.cpu
		t0 = time.Now()
		out, err = s.cpu.Tick(s.inBuf)
		engTime = time.Since(t0)
		if err != nil {
			s.Logs.Err("CPU 版でもエラー: %v", err)
			return
		}
	}
	s.engineName = eng.Name()
	s.stats.engine(engTime, eng == engine.Engine(s.cpu))

	if s.compare && eng != engine.Engine(s.cpu) && s.tick%CompareEvery == 0 {
		t1 := time.Now()
		ref, err := s.cpu.Tick(s.inBuf)
		cpuTime := time.Since(t1)
		if err == nil {
			bad := 0
			for i := range ref {
				if ref[i] != out[i] {
					bad++
				}
			}
			s.stats.compared(cpuTime, bad)
			if bad > 0 {
				s.Logs.Warn("比較: NPU と CPU の結果が %d セル違います", bad)
			}
		}
	}

	w.ApplyOutput(out, s.tick%WaterEvery == 0)

	t2 := time.Now()
	pkts, changed := w.DiffPackets()
	for _, pk := range pkts {
		s.broadcast(pk)
	}
	if s.tick%LightEvery == 0 {
		s.sendLightChanges()
	}
	s.stats.changes(changed)
	s.stats.sendTime(time.Since(t2))

	if s.tick%KeepAliveEvery == 0 {
		for _, p := range s.players {
			p.keepAlive()
		}
	}
	s.syncPlayers()
}

func (s *Server) sendLightChanges() {
	w := s.world
	changed := map[[2]int]bool{}
	for y := 0; y < world.SizeY; y++ {
		for z := 0; z < world.SizeZ; z++ {
			for x := 0; x < world.SizeX; x++ {
				i := world.Idx(x, y, z)
				if w.SkyLight[i] != s.prevSky[i] || w.BlockLight[i] != s.prevBlock[i] {
					changed[[2]int{x >> 4, z >> 4}] = true
				}
			}
		}
	}
	for c := range changed {
		s.broadcast(w.LightPacket(c[0], c[1]))
	}
	// 最後に送った光として覚えておく(間の tick の変化も取りこぼさない)
	copy(s.prevSky, w.SkyLight)
	copy(s.prevBlock, w.BlockLight)
}

func (s *Server) broadcast(pk []byte) {
	for _, p := range s.players {
		if p.joined {
			p.send(pk)
		}
	}
}

func floor(v float64) float64 {
	i := float64(int64(v))
	if v < i {
		return i - 1
	}
	return i
}

// --- 接続ごとの処理 ---

func (s *Server) handleConn(c net.Conn) {
	addr := c.RemoteAddr().String()
	r := bufio.NewReaderSize(c, 64<<10)
	c.SetDeadline(time.Now().Add(30 * time.Second))
	frame, err := proto.ReadFrame(r)
	if err != nil {
		c.Close()
		return
	}
	pr := proto.NewR(frame)
	if id := pr.VarInt(); id != 0x00 {
		c.Close()
		return
	}
	ver := pr.VarInt()
	_ = pr.String()
	pr.U16()
	next := pr.VarInt()
	switch next {
	case 1:
		s.handleStatus(c, r)
	case 2, 3:
		if ver != proto.ProtocolVersion {
			s.Logs.Warn("%s: プロトコル %d は非対応(%s / %d のみ)", addr, ver, proto.Version, proto.ProtocolVersion)
			pk := proto.NewPacket(proto.LoginDisconnect)
			b, _ := json.Marshal(map[string]string{"text": "Minecraft " + proto.Version + " で接続してください"})
			pk.String(string(b))
			c.Write(pk.Frame())
			c.Close()
			return
		}
		s.handleLogin(c, r, addr)
	default:
		c.Close()
	}
}

func (s *Server) handleStatus(c net.Conn, r *bufio.Reader) {
	defer c.Close()
	for {
		frame, err := proto.ReadFrame(r)
		if err != nil {
			return
		}
		pr := proto.NewR(frame)
		switch pr.VarInt() {
		case 0x00:
			online := s.snapshot().Players
			info := map[string]any{
				"version":     map[string]any{"name": proto.Version, "protocol": proto.ProtocolVersion},
				"players":     map[string]any{"max": 20, "online": len(online)},
				"description": map[string]any{"text": s.cfg.MOTD},
			}
			b, _ := json.Marshal(info)
			pk := proto.NewPacket(proto.StatusInfo)
			pk.String(string(b))
			c.Write(pk.Frame())
		case 0x01:
			v := pr.I64()
			pk := proto.NewPacket(proto.StatusPing)
			pk.I64(v)
			c.Write(pk.Frame())
			return
		}
	}
}

func (s *Server) handleLogin(c net.Conn, r *bufio.Reader, addr string) {
	frame, err := proto.ReadFrame(r)
	if err != nil {
		c.Close()
		return
	}
	pr := proto.NewR(frame)
	if pr.VarInt() != proto.SLoginStart {
		c.Close()
		return
	}
	name := pr.String()
	uuid := pr.UUID()

	p := newPlayer(s, c, r, name, uuid)
	p.addr = addr

	ok := proto.NewPacket(proto.LoginSuccess)
	ok.UUID(uuid)
	ok.String(name)
	ok.VarInt(0)
	var session [16]byte // 26.3: セッション ID(接続ごとにランダム)
	crand.Read(session[:])
	ok.UUID(session)
	p.writeNow(ok.Frame())

	// login_acknowledged を待つ
	if err := p.expect(proto.SLoginAck, nil); err != nil {
		s.Logs.Warn("%s(%s) ログイン中に切断: %v", name, addr, err)
		c.Close()
		return
	}

	// 設定フェーズ
	kp := proto.NewPacket(proto.CfgKnownPacks)
	kp.VarInt(1)
	kp.String("minecraft")
	kp.String("core")
	kp.String(proto.Version)
	p.writeNow(kp.Frame())

	knowsCore := false
	if err := p.expect(proto.SCfgKnownPacks, func(r *proto.R) {
		n := int(r.VarInt())
		for i := 0; i < n; i++ {
			ns, id, ver := r.String(), r.String(), r.String()
			if ns == "minecraft" && id == "core" && ver == proto.Version {
				knowsCore = true
			}
		}
	}); err != nil {
		s.Logs.Warn("%s 設定中に切断: %v", name, err)
		c.Close()
		return
	}
	if !knowsCore {
		s.Logs.Warn("%s: バニラ %s のデータを持っていないクライアントなので切断します", name, proto.Version)
		c.Close()
		return
	}
	// バニラ 26.3 が送るものをそのまま(機能フラグ・レジストリ・タグ)
	p.writeNow(registry.Config)
	p.writeNow(proto.NewPacket(proto.CfgFinish).Frame())
	if err := p.expect(proto.SCfgFinish, nil); err != nil {
		s.Logs.Warn("%s 設定中に切断: %v", name, err)
		c.Close()
		return
	}
	c.SetDeadline(time.Time{})

	p.startWriter()
	s.enqueue(func() { s.join(p) })
	p.readLoop()
}

func (s *Server) join(p *Player) {
	w := s.world
	p.eid = s.nextEID
	s.nextEID++
	sy := float64(w.Surface(SpawnBX, SpawnBZ) + 1)
	p.x, p.y, p.z = SpawnX, sy, SpawnZ
	s.players[p.eid] = p

	lg := proto.NewPacket(proto.PLogin)
	lg.I32(p.eid)
	lg.Bool(false) // ハードコア
	lg.VarInt(1)
	lg.String("minecraft:overworld")
	lg.VarInt(20) // 最大人数
	lg.VarInt(8)  // 描画距離
	lg.VarInt(8)  // シミュレーション距離
	lg.Bool(false)
	lg.Bool(true) // リスポーン画面
	lg.Bool(false)
	// spawnInfo
	lg.VarInt(registry.OverworldIndex)
	lg.String("minecraft:overworld")
	lg.I64(0)
	lg.I8(1) // クリエイティブ
	lg.I8(0) // 前のゲームモード(バニラと同じ値)
	lg.Bool(false)
	lg.Bool(true)
	lg.Bool(false) // 死亡地点なし
	lg.VarInt(0)
	lg.VarInt(63)
	lg.Bool(false) // onlineMode
	lg.Bool(false) // enforcesSecureChat
	p.send(lg.Frame())

	ab := proto.NewPacket(proto.PAbilities)
	ab.I8(0x0D)
	ab.F32(0.05)
	ab.F32(0.1)
	p.send(ab.Frame())

	gs := proto.NewPacket(proto.PGameState)
	gs.U8(13)
	gs.F32(0)
	p.send(gs.Frame())

	vp := proto.NewPacket(proto.PViewPosition)
	vp.VarInt(1)
	vp.VarInt(1)
	p.send(vp.Frame())

	t0 := time.Now()
	p.send(proto.NewPacket(proto.PChunkBatchStart).Frame())
	chunks := world.AllChunks()
	for _, c := range chunks {
		p.send(w.ChunkPacket(c[0], c[1]))
	}
	bd := proto.NewPacket(proto.PChunkBatchDone)
	bd.VarInt(int32(len(chunks)))
	p.send(bd.Frame())

	sp := proto.NewPacket(proto.PSpawnPosition)
	sp.String("minecraft:overworld")
	sp.Position(SpawnBX, int(sy), SpawnBZ)
	sp.F32(0)
	sp.F32(0)
	p.send(sp.Frame())

	p.teleport()
	hp := proto.NewPacket(proto.PUpdateHealth)
	hp.F32(20)
	hp.VarInt(20)
	hp.F32(5)
	p.send(hp.Frame())
	p.sendInventory()

	// タブリストと他プレイヤーの表示
	for _, o := range s.players {
		p.send(infoPacket(o))
		if o != p {
			o.send(infoPacket(p))
			p.send(spawnPacket(o))
			o.send(spawnPacket(p))
		}
	}
	p.joined = true
	s.Logs.Info("%s が参加しました(%s)チャンク %d 個を %.0fms で送信", p.name, p.addr, len(chunks), msf(time.Since(t0)))
	s.chat(fmt.Sprintf("%s が参加しました", p.name), "yellow")
	p.systemMsg("この世界は iPhone の Neural Engine で計算されています。/help でコマンド一覧", "aqua")
}

func (s *Server) leave(p *Player) {
	if _, ok := s.players[p.eid]; !ok {
		return
	}
	delete(s.players, p.eid)
	rm := proto.NewPacket(proto.PPlayerRemove)
	rm.VarInt(1)
	rm.UUID(p.uuid)
	de := proto.NewPacket(proto.PEntityDestroy)
	de.VarInt(1)
	de.VarInt(p.eid)
	s.broadcast(rm.Frame())
	s.broadcast(de.Frame())
	s.Logs.Info("%s が退出しました", p.name)
	s.chat(fmt.Sprintf("%s が退出しました", p.name), "yellow")
}

func (s *Server) chat(msg, color string) {
	pk := proto.NewPacket(proto.PSystemChat)
	pk.TextNBTColor(msg, color)
	pk.Bool(false)
	s.broadcast(pk.Frame())
}

func (s *Server) syncPlayers() {
	for _, p := range s.players {
		if !p.moved {
			continue
		}
		p.moved = false
		tp := proto.NewPacket(proto.PEntityTeleport)
		tp.VarInt(p.eid)
		tp.F64(p.x)
		tp.F64(p.y)
		tp.F64(p.z)
		tp.F64(0)
		tp.F64(0)
		tp.F64(0)
		tp.F32(p.yaw)
		tp.F32(p.pitch)
		tp.U32(0)
		tp.Bool(p.onGround)
		hr := proto.NewPacket(proto.PEntityHeadRot)
		hr.VarInt(p.eid)
		hr.I8(angle(p.yaw))
		a, b := tp.Frame(), hr.Frame()
		for _, o := range s.players {
			if o != p && o.joined {
				o.send(a)
				o.send(b)
			}
		}
	}
}

func angle(deg float32) int8 {
	return int8(int32(deg*256/360) & 0xFF)
}

func infoPacket(p *Player) []byte {
	pk := proto.NewPacket(proto.PPlayerInfo)
	pk.U8(0x01 | 0x04 | 0x08) // add_player, update_game_mode, update_listed
	pk.VarInt(1)
	pk.UUID(p.uuid)
	pk.String(p.name)
	pk.VarInt(0)
	pk.VarInt(1)
	pk.Bool(true)
	return pk.Frame()
}

var playerEntityType = vanilla.Registries["minecraft:entity_type"]["minecraft:player"]

func spawnPacket(p *Player) []byte {
	pk := proto.NewPacket(proto.PSpawnEntity)
	pk.VarInt(p.eid)
	pk.UUID(p.uuid)
	pk.VarInt(playerEntityType)
	pk.F64(p.x)
	pk.F64(p.y)
	pk.F64(p.z)
	pk.U8(0) // 速度 0(LpVec3 のゼロ)
	pk.I8(angle(p.pitch))
	pk.I8(angle(p.yaw))
	pk.I8(angle(p.yaw))
	pk.VarInt(0)
	return pk.Frame()
}

// --- ブロック操作 ---

var faces = [6][3]int{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}

var itemToBlock = map[int32]byte{
	world.ItemStone: palette.Stone, world.ItemDirt: palette.Dirt, world.ItemGrass: palette.Grass,
	world.ItemGlass: palette.Glass, world.ItemLeaves: palette.Leaves, world.ItemTorch: palette.Torch,
	world.ItemGlowstone: palette.Glowstone, world.ItemRedstoneBlk: palette.RedstoneBlock,
	world.ItemRedstone: palette.RedstoneDust, world.ItemLamp: palette.RedstoneLamp,
	world.ItemSeeds: palette.Wheat, world.ItemWaterBucket: palette.WaterSource,
}

// resend は1ブロックの今の状態を全員に送る(クライアントの予測を正す)。
func (s *Server) resend(x, y, z int) {
	w := s.world
	pk := proto.NewPacket(proto.PBlockChange)
	pk.Position(x, y, z)
	pk.VarInt(w.StateAt(x, y, z))
	s.broadcast(pk.Frame())
}

func (s *Server) setBlock(x, y, z int, b byte) {
	w := s.world
	i := world.Idx(x, y, z)
	w.Block[i] = b
	w.Crop[i] = 0
	if b == palette.WaterSource {
		w.Water[i] = 8
	} else if b != palette.Air {
		w.Water[i] = 0
	}
	s.stats.edit()
}

func (s *Server) dig(p *Player, x, y, z int) {
	if world.InRegion(x, y, z) {
		old := s.world.Block[world.Idx(x, y, z)]
		s.setBlock(x, y, z, palette.Air)
		s.Logs.Info("%s が %s を壊しました (%d, %d, %d)", p.name, palette.Names[old], x, y, z)
	} else {
		p.systemMsg("ここは計算範囲の外なので変更できません", "red")
	}
	s.resend(x, y, z)
}

func (s *Server) place(p *Player, x, y, z, face int) {
	w := s.world
	item := p.hotbar[p.held]
	defer s.resend(x, y, z)
	// クワで耕す
	if item == world.ItemDiamondHoe {
		if world.InRegion(x, y, z) {
			b := w.Block[world.Idx(x, y, z)]
			if b == palette.Grass || b == palette.Dirt {
				s.setBlock(x, y, z, palette.Farmland)
			}
		}
		return
	}
	b, ok := itemToBlock[item]
	if !ok || face < 0 || face > 5 {
		return
	}
	tx, ty, tz := x+faces[face][0], y+faces[face][1], z+faces[face][2]
	defer s.resend(tx, ty, tz)
	if !world.InRegion(tx, ty, tz) {
		p.systemMsg("ここは計算範囲の外なので置けません", "red")
		return
	}
	cur := w.Block[world.Idx(tx, ty, tz)]
	if cur != palette.Air {
		return
	}
	if b == palette.Wheat && (ty == 0 || w.Block[world.Idx(tx, ty-1, tz)] != palette.Farmland) {
		p.systemMsg("種は耕した土(クワで右クリック)の上に植えてください", "gray")
		return
	}
	s.setBlock(tx, ty, tz, b)
	s.Logs.Info("%s が %s を置きました (%d, %d, %d)", p.name, palette.Names[b], tx, ty, tz)
}

func (s *Server) command(p *Player, cmd string) {
	s.Logs.Info("%s がコマンド: /%s", p.name, cmd)
	f := strings.Fields(cmd)
	if len(f) == 0 {
		return
	}
	switch f[0] {
	case "help":
		p.systemMsg("/engine npu|cpu  計算エンジンの切り替え", "white")
		p.systemMsg("/compare on|off  NPU と CPU の結果・速度を比較", "white")
		p.systemMsg("/stats  今の状態", "white")
	case "engine":
		if len(f) > 1 {
			s.useCPU = f[1] == "cpu" || s.main == s.cpu
			s.Logs.Info("エンジン: %s", s.current().Name())
			s.chat("計算エンジン: "+s.current().Name(), "aqua")
		}
	case "compare":
		if len(f) > 1 {
			s.compare = f[1] == "on"
			s.chat(fmt.Sprintf("比較モード: %v", s.compare), "aqua")
		}
	case "stats":
		st := s.snapshot()
		p.systemMsg(fmt.Sprintf("TPS %.1f / MSPT %.2fms / エンジン %s %.2fms", st.TPS, st.MSPT, st.Engine, st.EngineMs), "aqua")
	default:
		p.systemMsg("知らないコマンドです。/help", "red")
	}
}

// --- 統計 ---

type PlayerInfo struct {
	Name string  `json:"name"`
	Addr string  `json:"addr"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Z    float64 `json:"z"`
	Ping int     `json:"ping"`
}

type Stats struct {
	Running         bool         `json:"running"`
	Port            int          `json:"port"`
	Version         string       `json:"version"`
	Tick            int64        `json:"tick"`
	TPS             float64      `json:"tps"`
	MSPT            float64      `json:"mspt"`
	Engine          string       `json:"engine"`
	EngineIsCPU     bool         `json:"engine_is_cpu"`
	EngineMs        float64      `json:"engine_ms"`
	EngineMsMax     float64      `json:"engine_ms_max"`
	SendMs          float64      `json:"send_ms"`
	EngineShare     float64      `json:"engine_share"` // tick 時間のうちエンジンが占める割合
	Cells           int          `json:"cells"`
	CellsPerSec     float64      `json:"cells_per_sec"`
	ChangesPerSec   float64      `json:"changes_per_sec"`
	EditsTotal      int64        `json:"edits_total"`
	Compare         bool         `json:"compare"`
	CompareCPUMs    float64      `json:"compare_cpu_ms"`
	CompareMismatch int          `json:"compare_mismatch"`
	CompareRuns     int64        `json:"compare_runs"`
	History         []float64    `json:"history_engine_ms"`
	HistoryMSPT     []float64    `json:"history_mspt"`
	LitLamps        int          `json:"lit_lamps"`
	PoweredDust     int          `json:"powered_dust"`
	WaterCells      int          `json:"water_cells"`
	PathCells       int          `json:"path_cells"`
	Players         []PlayerInfo `json:"players"`
}

func msf(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

type statsAcc struct {
	tickTimes         []float64
	engTimes          []float64
	lastEng, lastSend float64
	engCPU            bool
	changesWin        []int
	edits             int64
	cmpCPU            float64
	cmpBad            int
	cmpRuns           int64
	tickStamps        []time.Time
}

func newStatsAcc() *statsAcc { return &statsAcc{} }

func push(a []float64, v float64, n int) []float64 {
	a = append(a, v)
	if len(a) > n {
		a = a[len(a)-n:]
	}
	return a
}

func (a *statsAcc) tickDone(d time.Duration) {
	a.tickTimes = push(a.tickTimes, msf(d), 100)
	a.tickStamps = append(a.tickStamps, time.Now())
	if len(a.tickStamps) > 41 {
		a.tickStamps = a.tickStamps[len(a.tickStamps)-41:]
	}
}
func (a *statsAcc) engine(d time.Duration, cpu bool) {
	a.lastEng = msf(d)
	a.engCPU = cpu
	a.engTimes = push(a.engTimes, a.lastEng, 100)
}
func (a *statsAcc) sendTime(d time.Duration) { a.lastSend = msf(d) }
func (a *statsAcc) changes(n int) {
	a.changesWin = append(a.changesWin, n)
	if len(a.changesWin) > 20 {
		a.changesWin = a.changesWin[len(a.changesWin)-20:]
	}
}
func (a *statsAcc) edit() { a.edits++ }
func (a *statsAcc) compared(cpu time.Duration, bad int) {
	a.cmpCPU = msf(cpu)
	a.cmpBad = bad
	a.cmpRuns++
}

func avg(a []float64) float64 {
	if len(a) == 0 {
		return 0
	}
	t := 0.0
	for _, v := range a {
		t += v
	}
	return t / float64(len(a))
}

func (s *Server) publish() {
	a := s.stats
	w := s.world
	st := Stats{
		Running: true, Port: s.cfg.Port, Version: proto.Version, Tick: s.tick,
		Engine: s.engineName, EngineIsCPU: a.engCPU, EngineMs: a.lastEng, SendMs: a.lastSend,
		Cells: world.Shape.N(), EditsTotal: a.edits, Compare: s.compare,
		CompareCPUMs: a.cmpCPU, CompareMismatch: a.cmpBad, CompareRuns: a.cmpRuns,
	}
	if n := len(a.tickStamps); n > 1 {
		span := a.tickStamps[n-1].Sub(a.tickStamps[0]).Seconds()
		if span > 0 {
			st.TPS = float64(n-1) / span
		}
	}
	st.MSPT = avg(a.tickTimes)
	for _, v := range a.engTimes {
		if v > st.EngineMsMax {
			st.EngineMsMax = v
		}
	}
	if st.MSPT > 0 {
		st.EngineShare = avg(a.engTimes) / st.MSPT
	}
	st.CellsPerSec = float64(st.Cells) * st.TPS
	tot := 0
	for _, c := range a.changesWin {
		tot += c
	}
	if len(a.changesWin) > 0 {
		st.ChangesPerSec = float64(tot) / float64(len(a.changesWin)) * TickRate
	}
	st.History = append([]float64(nil), a.engTimes...)
	st.HistoryMSPT = append([]float64(nil), a.tickTimes...)
	if s.tick%10 == 0 {
		for i := range w.Lamp {
			if w.Lamp[i] > 0 {
				st.LitLamps++
			}
			if w.Redstone[i] > 0 {
				st.PoweredDust++
			}
			if w.Water[i] > 0 {
				st.WaterCells++
			}
			if w.Path[i] > 0 {
				st.PathCells++
			}
		}
	} else {
		s.snapMu.Lock()
		st.LitLamps, st.PoweredDust, st.WaterCells, st.PathCells = s.snap.LitLamps, s.snap.PoweredDust, s.snap.WaterCells, s.snap.PathCells
		s.snapMu.Unlock()
	}
	for _, p := range s.players {
		st.Players = append(st.Players, PlayerInfo{p.name, p.addr, p.x, p.y, p.z, int(p.ping.Load())})
	}
	sort.Slice(st.Players, func(i, j int) bool { return st.Players[i].Name < st.Players[j].Name })
	s.snapMu.Lock()
	s.snap = st
	s.snapMu.Unlock()
}

func (s *Server) snapshot() Stats {
	s.snapMu.Lock()
	defer s.snapMu.Unlock()
	st := s.snap
	st.Running = s.running.Load()
	return st
}

// StatsJSON はアプリの画面用の統計。
func (s *Server) StatsJSON() string {
	b, _ := json.Marshal(s.snapshot())
	return string(b)
}
