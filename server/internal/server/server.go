// Package server は Minecraft Java 版 1.21.4 の最小限のサーバー本体。
//
// ワールドの計算(今は光)は lightnet.Engine に任せ(iOS では Neural Engine)、
// ここでは通信・プレイヤー操作の反映・差分の送信だけをする。
package server

import (
	"bufio"
	crand "crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/loot"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/placement"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
	"math/rand"
	"net"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/fluid"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/gamerule"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/level"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/lightnet"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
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
	// WorldDir はワールドの保存先(Anvil 形式)。空なら保存しない
	WorldDir string
	// ViewDistance は送るチャンクの半径(既定 8)
	ViewDistance int
	// OpLevel は /op で付ける権限レベル(server.properties の op-permission-level。既定 4、0 は 4 と扱う)
	OpLevel int
	// OpsFile は OP の一覧(バニラと同じ ops.json の形。既定 "ops.json")
	OpsFile string
	// GameMode は新しく入ったプレイヤーのゲームモード(server.properties の gamemode。0 サバイバル(既定)、1 クリエイティブ、2 アドベンチャー、3 スペクテイター)
	GameMode int
}

type Server struct {
	cfg        Config
	sleep      sleepStatus           // SleepStatus
	containers map[[3]int]*container // 開いているチェストなど(かまどは動いている間ずっと)
	bossbars   *command.BossBars
	cmdStorage map[string]map[string]any // コマンドストレージ(名前空間 → パス → コンパウンド)
	furnaces   map[[3]int]*furnace       // メモリにあるチャンクのかまど・燻製器・溶鉱炉
	orbs       map[int32]*entity.Orb     // 経験値オーブ
	Logs       *LogBuf

	ln   net.Listener
	quit chan struct{}
	tr   *tickRate
	// playerIdleTimeout は /setidletimeout の値(分。0 は無効)。
	playerIdleTimeout int
	running           atomic.Bool
	wg                sync.WaitGroup

	events chan func()

	// 以下は tick ループの中だけで触る
	level         *level.Level
	fl            *fluid.Engine             // 水と溶岩の流れ
	world         *worldState               // 時計・天気・難易度
	items         map[int32]*entity.Item    // 落ちているアイテム
	fallings      map[int32]*entity.Falling // 落下ブロック
	tnts          map[int32]*entity.Tnt     // 着火した TNT
	arrows        map[int32]*entity.Arrow   // 矢・光る矢・三叉槍
	mh            mobHost                   // 動物
	ride          rideState                 // 乗り物と乗客
	lootSeq       *loot.Sequences           // ルートテーブルの乱数列(ワールドのシード由来)
	flChanged     [][3]int                  // 液体の計算でブロックが変わった場所(送信待ち)
	pendingMoving []*placement.MovingPiston // 送信待ちの、動くピストンのブロックエンティティ
	main          lightnet.Engine           // 光の計算(iOS では Core ML / Neural Engine)
	cpu           lightnet.Engine
	batch         int
	useCPU        bool
	compare       bool
	players       map[int32]*Player
	nextEID       int32
	tick          int64
	rnd           *rand.Rand
	stats         *statsAcc
	snapMu        sync.Mutex
	snap          Stats
	engineName    string
	lastLight     level.LightStats
	ops           []opEntry
	forced        map[string]map[int64]bool // 強制読み込みチャンク(次元 → ChunkPos.pack)
	otherTickets  []any                     // chunk_tickets.dat の FORCED 以外のチケット(そのまま書き戻す)
	border        *border                   // ワールドボーダー
	rules         *gamerule.Rules           // ゲームルール
	sb            *command.Scoreboard       // スコアボード
	access        *access                   // BAN 一覧とホワイトリスト
	tags          map[[16]byte][]string     // エンティティのタグ(/tag)
	noSave        bool                      // /save-off
	spawn         *worldSpawn               // /setworldspawn で決めたスポーン地点
}

// worldSpawn は /setworldspawn のスポーン地点。
type worldSpawn struct {
	x, y, z    int
	yaw, pitch float32
}

// New はサーバーを作る。main は光の計算エンジン(nil なら CPU 版)、batch はその1回あたりの区画数。
func New(cfg Config, main lightnet.Engine, batch int) *Server {
	if cfg.Port == 0 {
		cfg.Port = 25565
	}
	if cfg.ViewDistance == 0 {
		cfg.ViewDistance = 8
	}
	if cfg.OpLevel == 0 {
		cfg.OpLevel = 4
	}
	if cfg.OpsFile == "" {
		cfg.OpsFile = "ops.json"
	}
	if cfg.MOTD == "" {
		cfg.MOTD = "iPhone Neural Engine Server"
	}
	cpu := lightnet.CPU{}
	if batch <= 0 {
		batch = 32
	}
	s := &Server{
		cfg: cfg, Logs: NewLogBuf(2000), events: make(chan func(), 4096),
		level: level.New(cfg.WorldDir, cfg.Seed), main: main, cpu: cpu, batch: batch, players: map[int32]*Player{},
		nextEID: 1, rnd: rand.New(rand.NewSource(cfg.Seed + 1)),
		stats: newStatsAcc(),
	}
	s.fl = fluid.New(fluidWorld{s.level})
	s.items = map[int32]*entity.Item{}
	s.fallings = map[int32]*entity.Falling{}
	s.tnts = map[int32]*entity.Tnt{}
	s.arrows = map[int32]*entity.Arrow{}
	s.containers = map[[3]int]*container{}
	s.furnaces = map[[3]int]*furnace{}
	s.orbs = map[int32]*entity.Orb{}
	s.world = newWorldState()
	s.world.load(cfg.WorldDir)
	s.rules = gamerule.New()
	s.rules.Load(cfg.WorldDir)
	s.sb = command.NewScoreboard()
	s.access = newAccess(filepath.Dir(cfg.OpsFile))
	s.hookRules()
	s.loadScoreboard()
	s.loadSpawn()
	s.border = newBorder()
	s.forced = map[string]map[int64]bool{}
	s.loadForced()
	s.loadBorder()
	s.loadTimers()
	s.lootSeq = loot.NewSequences(cfg.Seed)
	s.fl.OnSet = func(x, y, z int, old, new uint16) { s.flChanged = append(s.flChanged, [3]int{x, y, z}) }
	s.fl.RandomChunks = s.randomTickChunks
	s.fl.Light = s.level.LightAt
	s.tr = newTickRate(s)
	s.fl.SkyDarken = func() int { return s.world.skyDarken() }
	s.fl.Raining = func() bool { return s.world.rainLevel > 0.2 }
	s.fl.Difficulty = func() int { return s.world.difficulty }
	s.fl.CanSpreadFireAround = func(x, y, z int) bool { // fire_spread_radius_around_player(-1 なら常に、そうでなければ近くにプレイヤー)
		r := int(s.rules.Int("fire_spread_radius_around_player"))
		if r == -1 {
			return true
		}
		for _, p := range s.players {
			if dx, dy, dz := p.x-float64(x)-0.5, p.y-float64(y)-0.5, p.z-float64(z)-0.5; p.joined && dx*dx+dy*dy+dz*dz < float64(r*r) {
				return true
			}
		}
		return false
	}
	s.fl.RainingAt = func(x, y, z int) bool { // Level.isRainingAt:雨が降っていて、空が見え、高さマップより上で、そのバイオームの降水が雨
		if s.world.rainLevel <= 0.2 {
			return false
		}
		if sky, _ := s.level.LightAt(x, y, z); sky < 15 { // canSeeSky
			return false
		}
		if s.level.MotionBlockingY(x, z) > y {
			return false
		}
		return feature.PrecipitationAt(s.level.BiomeNameAt(x, y, z), x, y, z) == feature.PrecipRain
	}
	s.fl.OnBlockEvent = s.sendBlockEvent
	s.fl.OnFalling = s.spawnFalling
	s.fl.OnDispense = s.dispenseFrom
	s.fl.OnGrowTree = s.growTree
	s.fl.OnPrimeTnt = s.primeTnt
	s.fl.TntExplodes = func() bool { return s.rules.Bool("tnt_explodes") }
	s.fl.OnSound = func(name string, x, y, z int, volume, pitch float32) {
		s.playSound(name, 4, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, volume, pitch)
	}
	s.fl.ClockTicks = func() int64 {
		if c := s.world.clocks["minecraft:overworld"]; c != nil {
			return c.ticks
		}
		return 0
	}
	s.fl.OnLevelEvent = func(typ int32, x, y, z int, data int32) { mobWorld{s}.LevelEvent(typ, x, y, z, data) }
	s.fl.OnMoving = s.sendMovingPiston
	s.fl.OnBroken = func(x, y, z int, old uint16) {
		if s.rules.Bool("block_drops") {
			s.dropBlockLootNoTool(x, y, z, old) // Block.dropResources(state, level, pos, blockEntity)
		}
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
	if err := s.loadOps(); err != nil {
		s.Logs.Err("ops.json を読めません: %v", err)
	}
	s.ln = ln
	s.quit = make(chan struct{})
	s.running.Store(true)
	s.Logs.Info("サーバー起動 ポート %d / Minecraft %s / エンジン: %s", s.cfg.Port, proto.Version, s.current().Name())

	if s.cfg.WorldDir != "" {
		s.Logs.Info("ワールドの保存先: %s", s.cfg.WorldDir)
	}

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
	s.saveAllPlayers()
	for _, p := range s.players {
		p.close()
	}
	s.players = map[int32]*Player{}
	if err := s.world.save(s.cfg.WorldDir); err != nil {
		s.Logs.Err("時計・天気の保存に失敗: %v", err)
	}
	s.saveWorldExtras()
	s.saveMobs(nil)
	if n, err := s.level.SaveAll(); err != nil {
		s.Logs.Err("ワールドの保存に失敗: %v", err)
	} else {
		s.Logs.Info("チャンク %d 個を保存しました", n)
	}
	s.Logs.Info("サーバー停止")
}

func (s *Server) Running() bool { return s.running.Load() }

func (s *Server) current() lightnet.Engine {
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
	tr := s.tr
	next := time.Now()
	for {
		// MinecraftServer.runServer: スプリント中は待たない。それ以外は nanosecondsPerTick ごと。
		if tr.isSprinting() && tr.checkShouldSprintThisTick() {
			next = time.Now()
		} else {
			npt := time.Duration(tr.nanosPerTick)
			if time.Since(next) > 2*time.Second+20*npt {
				next = time.Now()
			}
			next = next.Add(npt)
			if d := time.Until(next); d > 0 {
				select {
				case <-s.quit:
					return
				case <-time.After(d):
				}
			}
		}
		select {
		case <-s.quit:
			return
		default:
		}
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
		tr.tick()
		s.step(tr.runGameElems)
		tr.endTickWork()
		d := time.Since(start)
		tr.record(d)
		s.stats.tickDone(d)
		s.publish()
	}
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

	if m := s.loginDenied(name, uuid, addr); m != nil {
		pk := proto.NewPacket(proto.LoginDisconnect)
		b, _ := json.Marshal(m)
		pk.String(string(b))
		c.Write(pk.Frame())
		c.Close()
		s.Logs.Info("%s(%s) はログインを断りました", name, addr)
		return
	}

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

func (s *Server) leave(p *Player) {
	if _, ok := s.players[p.eid]; !ok {
		return
	}
	s.stopSleepInBed(p, true, false) // ServerPlayer.disconnect
	delete(s.players, p.eid)
	s.updateSleepingPlayerList() // onTrackingEnd
	p.closeMenu(false)           // 持っているアイテムを戻し、チェストを閉じる
	if p.joined {
		if err := s.savePlayer(p); err != nil {
			s.Logs.Err("%s のデータの保存に失敗: %v", p.name, err)
		}
		s.leaveVehicle(p)
	}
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
	pk.VarInt(int32(p.gamemode))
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

func (s *Server) command(p *Player, cmd string) {
	s.Logs.Info("%s がコマンド: /%s", p.name, cmd)
	command.Run(cmdEnv{s}, cmdPlayer{p}, cmd)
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
	LightSections   int          `json:"light_sections"`
	LightPending    int          `json:"light_pending"`
	FluidPending    int          `json:"fluid_pending"` // 予約されている液体ティック
	FluidTicks      int64        `json:"fluid_ticks"`   // 処理した液体ティックの合計
	LightBatches    int          `json:"light_batches"`
	LightBatchSize  int          `json:"light_batch_size"`
	LoadedChunks    int          `json:"loaded_chunks"`
	GeneratedChunks int64        `json:"generated_chunks"`
	ReadChunks      int64        `json:"read_chunks"`
	ChunksSent      int64        `json:"chunks_sent"`
	ChunkMs         float64      `json:"chunk_ms"`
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
	chunksSent        int64
	chunkMs           float64
}

func (a *statsAcc) chunkSend(n int, d time.Duration) {
	a.chunksSent += int64(n)
	a.chunkMs = msf(d) / float64(n)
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
