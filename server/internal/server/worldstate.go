package server

import (
	"compress/gzip"
	"math/rand/v2"
	"os"
	"path/filepath"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/level"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/nbt"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// 26.3 の世界時計(ServerClockManager)と天気(ServerLevel.advanceWeatherCycle)と難易度。
// 保存はバニラと同じ data/minecraft/world_clocks.dat・weather.dat。

type clock struct {
	ticks   int64
	partial float32
	rate    float32
	paused  bool
}

// tick は ServerClockInstance.tick。
func (c *clock) tick() {
	if c.paused {
		return
	}
	c.partial += c.rate
	n := floorF32(c.partial)
	c.partial -= float32(n)
	c.ticks += int64(n)
}

func floorF32(f float32) int32 {
	i := int32(f)
	if f < float32(i) {
		return i - 1
	}
	return i
}

var clockIDs = []string{"minecraft:overworld", "minecraft:the_end"}

type worldState struct {
	gameTime    int64
	clocks      map[string]*clock
	advanceTime bool
	dirtyClocks map[string]bool

	// 天気(WeatherData と ServerLevel の雨・雷の強さ)
	clearTime, rainTime, thunderTime int
	raining, thundering              bool
	advanceWeather                   bool
	rainLevel, oRainLevel            float32
	thunderLevel, oThunderLevel      float32

	difficulty int

	skyDark                   int // Level.skyDarken(updateSkyBrightness が更新する)
	playersSleepingPercentage int // ゲームルール players_sleeping_percentage(既定 100)
}

func newWorldState() *worldState {
	w := &worldState{clocks: map[string]*clock{}, advanceTime: true, advanceWeather: true, difficulty: 1, playersSleepingPercentage: 100, dirtyClocks: map[string]bool{}}
	for _, id := range clockIDs {
		w.clocks[id] = &clock{rate: 1}
	}
	return w
}

func dataPath(worldDir, name string) string {
	return filepath.Join(worldDir, "data", "minecraft", name+".dat")
}

func readDat(path string) map[string]any {
	root := readRoot(path)
	d, _ := root["data"].(map[string]any)
	return d
}

func readRoot(path string) map[string]any {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	r, err := gzip.NewReader(f)
	if err != nil {
		return nil
	}
	root, err := nbt.Read(r)
	if err != nil {
		return nil
	}
	return root
}

func writeDat(path string, data map[string]any) error {
	return writeRoot(path, map[string]any{"data": data, "DataVersion": int32(5023)})
}

func writeRoot(path string, root map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(f)
	err = nbt.Write(gz, root)
	if err2 := gz.Close(); err == nil {
		err = err2
	}
	if err2 := f.Close(); err == nil {
		err = err2
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (w *worldState) load(worldDir string) {
	defer w.updateSkyBrightness() // ServerLevel の生成時に一度計算される
	if worldDir == "" {
		return
	}
	if d := readDat(dataPath(worldDir, "world_clocks")); d != nil {
		for id, c := range w.clocks {
			if m, ok := d[id].(map[string]any); ok {
				if t, ok := m["total_ticks"].(int64); ok {
					c.ticks = t
				}
				if p, ok := m["partial_tick"].(float32); ok {
					c.partial = p
				}
				if r, ok := m["rate"].(float32); ok {
					c.rate = r
				}
				if p, ok := m["paused"].(int8); ok {
					c.paused = p != 0
				}
			}
		}
	}
	if d := readDat(dataPath(worldDir, "weather")); d != nil {
		i := func(k string) int { v, _ := d[k].(int32); return int(v) }
		b := func(k string) bool { v, _ := d[k].(int8); return v != 0 }
		w.clearTime, w.rainTime, w.thunderTime = i("clear_weather_time"), i("rain_time"), i("thunder_time")
		w.raining, w.thundering = b("raining"), b("thundering")
		if w.raining {
			w.rainLevel, w.oRainLevel = 1, 1
		}
		if w.thundering {
			w.thunderLevel, w.oThunderLevel = 1, 1
		}
	}
}

func (w *worldState) save(worldDir string) error {
	if worldDir == "" {
		return nil
	}
	clocks := map[string]any{}
	for id, c := range w.clocks {
		m := map[string]any{"total_ticks": c.ticks}
		if c.partial != 0 {
			m["partial_tick"] = c.partial
		}
		if c.rate != 1 {
			m["rate"] = c.rate
		}
		if c.paused {
			m["paused"] = int8(1)
		}
		clocks[id] = m
	}
	if err := writeDat(dataPath(worldDir, "world_clocks"), clocks); err != nil {
		return err
	}
	bo := func(b bool) int8 {
		if b {
			return 1
		}
		return 0
	}
	return writeDat(dataPath(worldDir, "weather"), map[string]any{
		"clear_weather_time": int32(w.clearTime), "rain_time": int32(w.rainTime), "thunder_time": int32(w.thunderTime),
		"raining": bo(w.raining), "thundering": bo(w.thundering),
	})
}

// --- パケット ---

var pSetTime = vanilla.Packet("play", "clientbound", "set_time")
var pChangeDifficulty = vanilla.Packet("play", "clientbound", "change_difficulty")

// setTimePacket は ClientboundSetTimePacket(clocks が空なら時刻だけ)。
func (w *worldState) setTimePacket(ids []string) []byte {
	pk := proto.NewPacket(pSetTime)
	pk.I64(w.gameTime)
	pk.VarInt(int32(len(ids)))
	for _, id := range ids {
		c := w.clocks[id]
		pk.VarInt(registry.Entries["minecraft:world_clock"][id])
		pk.VarLong(c.ticks)
		pk.F32(c.partial)
		rate := c.rate
		if c.paused || !w.advanceTime {
			rate = 0
		}
		pk.F32(rate)
	}
	return pk.Frame()
}

func (w *worldState) difficultyPacket() []byte {
	pk := proto.NewPacket(pChangeDifficulty)
	pk.U8(uint8(w.difficulty))
	pk.Bool(false)
	return pk.Frame()
}

func gameEvent(ev uint8, v float32) []byte {
	pk := proto.NewPacket(proto.PGameState)
	pk.U8(ev)
	pk.F32(v)
	return pk.Frame()
}

const (
	evStartRaining       = 1
	evStopRaining        = 2
	evRainLevelChange    = 7
	evThunderLevelChange = 8
)

func (w *worldState) isRaining() bool { return w.rainLevel > 0.2 }

func clampF32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// tickWeather は ServerLevel.advanceWeatherCycle。送るべきパケットを返す。
func (w *worldState) tickWeather() [][]byte {
	was := w.isRaining()
	if w.advanceWeather {
		clear, thunder, rain := w.clearTime, w.thunderTime, w.rainTime
		thundering, raining := w.thundering, w.raining
		if clear > 0 {
			clear--
			thunder = 1
			if thundering {
				thunder = 0
			}
			rain = 1
			if raining {
				rain = 0
			}
			thundering, raining = false, false
		} else {
			if thunder > 0 {
				thunder--
				if thunder == 0 {
					thundering = !thundering
				}
			} else if thundering {
				thunder = uniform(3600, 15600)
			} else {
				thunder = uniform(12000, 180000)
			}
			if rain > 0 {
				rain--
				if rain == 0 {
					raining = !raining
				}
			} else if raining {
				rain = uniform(12000, 24000)
			} else {
				rain = uniform(12000, 180000)
			}
		}
		w.thunderTime, w.rainTime, w.clearTime = thunder, rain, clear
		w.thundering, w.raining = thundering, raining
	}
	w.oThunderLevel = w.thunderLevel
	if w.thundering {
		w.thunderLevel += 0.01
	} else {
		w.thunderLevel -= 0.01
	}
	w.thunderLevel = clampF32(w.thunderLevel, 0, 1)
	w.oRainLevel = w.rainLevel
	if w.raining {
		w.rainLevel += 0.01
	} else {
		w.rainLevel -= 0.01
	}
	w.rainLevel = clampF32(w.rainLevel, 0, 1)
	var out [][]byte
	if w.oRainLevel != w.rainLevel {
		out = append(out, gameEvent(evRainLevelChange, w.rainLevel))
	}
	if w.oThunderLevel != w.thunderLevel {
		out = append(out, gameEvent(evThunderLevelChange, w.thunderLevel))
	}
	if was != w.isRaining() {
		if was {
			out = append(out, gameEvent(evStopRaining, 0))
		} else {
			out = append(out, gameEvent(evStartRaining, 0))
		}
		out = append(out, gameEvent(evRainLevelChange, w.rainLevel), gameEvent(evThunderLevelChange, w.thunderLevel))
	}
	return out
}

func uniform(lo, hi int) int { return lo + rand.IntN(hi-lo+1) }

// joinPackets は PlayerList.sendLevelInfo の時刻・天気の部分。
func (w *worldState) joinPackets() [][]byte {
	out := [][]byte{w.setTimePacket(clockIDs)}
	if w.isRaining() {
		out = append(out, gameEvent(evStartRaining, 0), gameEvent(evRainLevelChange, w.rainLevel), gameEvent(evThunderLevelChange, w.thunderLevel))
	}
	return out
}

// tickWorld は MinecraftServer.tickServer の時計と ServerLevel.tick の天気。
func (s *Server) tickWorld() {
	w := s.world
	w.gameTime++
	command.Timers.Tick(w.gameTime)
	if w.advanceTime {
		for _, id := range clockIDs {
			w.clocks[id].tick()
		}
	}
	for _, b := range w.tickWeather() {
		s.broadcastJoined(b)
	}
	s.borderTick()
	s.tickSleepSkip() // ServerLevel.tick: 寝過ごし → updateSkyBrightness
	w.updateSkyBrightness()
	for _, p := range s.players {
		if p.joined {
			s.tickSleeping(p)
			s.tickSurvival(p)
		}
	}
	if s.tick%20 == 0 { // MinecraftServer: 20 tick ごとに時刻を送る(時計はクライアントが進める)
		s.broadcastJoined(w.setTimePacket(nil))
	}
}

// --- command.World ---

type cmdWorld struct{ s *Server }

func (c cmdWorld) Border() command.Border { return cmdBorder{c.s} }

func (c cmdWorld) GameTime() int64 { return c.s.world.gameTime }

func (c cmdWorld) Clock(id string) (int64, bool, float32, bool) {
	k, ok := c.s.world.clocks[id]
	if !ok {
		return 0, false, 0, false
	}
	return k.ticks, k.paused, k.rate, true
}

func (c cmdWorld) changed(id string) { c.s.broadcastJoined(c.s.world.setTimePacket([]string{id})) }

func (c cmdWorld) SetClockTicks(id string, t int64) {
	c.s.world.clocks[id].ticks = t
	c.changed(id)
}
func (c cmdWorld) SetClockPaused(id string, p bool) {
	c.s.world.clocks[id].paused = p
	c.changed(id)
}
func (c cmdWorld) SetClockRate(id string, r float32) {
	c.s.world.clocks[id].rate = r
	c.changed(id)
}

func (c cmdWorld) SetWeather(clearTime, rainTime int, raining, thundering bool) {
	w := c.s.world
	w.clearTime, w.rainTime, w.thunderTime = clearTime, rainTime, rainTime
	w.raining, w.thundering = raining, thundering
}

func (c cmdWorld) SampleWeather(kind string) int {
	switch kind {
	case "rain_duration":
		return uniform(12000, 24000)
	case "thunder_duration":
		return uniform(3600, 15600)
	}
	return uniform(12000, 180000)
}

func (c cmdWorld) Difficulty() int { return c.s.world.difficulty }
func (c cmdWorld) SetDifficulty(d int) {
	c.s.world.difficulty = d
	c.s.broadcastJoined(c.s.world.difficultyPacket())
}

func (c cmdWorld) DefaultGameMode() int     { return c.s.cfg.GameMode }
func (c cmdWorld) SetDefaultGameMode(m int) { c.s.cfg.GameMode = m }

func (c cmdWorld) WorldSpawn() (x, y, z int, yaw, pitch float32) {
	if sp := c.s.spawn; sp != nil {
		return sp.x, sp.y, sp.z, sp.yaw, sp.pitch
	}
	sx, sz := c.s.level.Spawn()
	h := max(c.s.level.Height(sx, sz), level.SeaLevel)
	return sx, h + 1, sz, 0, 0
}

func (c cmdWorld) SetWorldSpawn(x, y, z int, yaw, pitch float32) {
	c.s.spawn = &worldSpawn{x, y, z, yaw, pitch}
}

func (c cmdWorld) Loaded(x, z int) bool { return c.s.level.Peek(x>>4, z>>4) != nil }

func (c cmdWorld) InWorld(x, y, z int) bool {
	return y >= chunk.MinY && y < chunk.MinY+chunk.Height && x >= -30000000 && x < 30000000 && z >= -30000000 && z < 30000000
}

func (c cmdWorld) InSpawnableBounds(x, y, z int) bool { return c.InWorld(x, y, z) }

func (c cmdWorld) BlockState(x, y, z int) (int32, bool) {
	if !c.InWorld(x, y, z) || !c.Loaded(x, z) {
		return 0, false
	}
	return int32(c.s.level.Get(x, y, z)), true
}

func (c cmdWorld) SetBlockState(x, y, z int, state int32) bool {
	if !c.InWorld(x, y, z) {
		return false
	}
	old := c.s.level.Get(x, y, z)
	if blockstate.States[old].BlockEntity && uint16(state) != old {
		c.s.removeBlockEntity(x, y, z, false)
	}
	c.s.fl.SetBlockCommand(x, y, z, uint16(state))
	c.s.flushFluid()
	c.s.blockUpdate(x, y, z, nil)
	c.s.stats.edit()
	return old != uint16(state)
}

func (c cmdWorld) BreakBlock(x, y, z int, drop bool) bool {
	if !c.InWorld(x, y, z) {
		return false
	}
	old := c.s.level.Get(x, y, z)
	if blockstate.States[old].Air {
		return false
	}
	if blockstate.States[old].BlockEntity {
		c.s.removeBlockEntity(x, y, z, drop)
	}
	if drop && c.s.rules.Bool("block_drops") {
		c.s.dropBlockLootNoTool(x, y, z, old)
	}
	c.s.fl.Destroy(x, y, z)
	c.s.flushFluid()
	c.s.blockUpdate(x, y, z, nil)
	c.s.stats.edit()
	return true
}
