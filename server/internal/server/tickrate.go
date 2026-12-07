package server

import (
	"fmt"
	"math"
	"time"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

var (
	pTickingState = vanilla.Packet("play", "clientbound", "ticking_state")
	pTickingStep  = vanilla.Packet("play", "clientbound", "ticking_step")
)

// tickRate は TickRateManager と ServerTickRateManager(javap で確認)の移植。
// tick ループと /tick から同じ goroutine(tick ループ)で使うので排他制御はしない。
type tickRate struct {
	s *Server

	rate           float32
	nanosPerTick   int64
	frozen         bool
	frozenTicksRun int32
	runGameElems   bool

	remainingSprint  int64
	sprintStart      time.Time
	sprintTimeSpend  int64
	scheduledSprint  int64
	previousIsFrozen bool

	// MinecraftServer.tickTimesNanos / aggregatedTickTimesNanos / tickCount
	times      [100]int64
	aggregated int64
	count      int32
}

func newTickRate(s *Server) *tickRate {
	t := &tickRate{s: s, runGameElems: true}
	t.setRate(20)
	return t
}

func (t *tickRate) setRate(r float32) {
	if r < 1 {
		r = 1
	}
	t.rate = r
	t.nanosPerTick = int64(float64(time.Second) / float64(r))
}

// tick は TickRateManager.tick(毎 tick の頭)。
func (t *tickRate) tick() {
	t.runGameElems = !t.frozen || t.frozenTicksRun > 0
	if t.frozenTicksRun > 0 {
		t.frozenTicksRun--
	}
}

func (t *tickRate) packets() (state, step []byte) {
	st := proto.NewPacket(pTickingState)
	st.F32(t.rate)
	st.Bool(t.frozen)
	sp := proto.NewPacket(pTickingStep)
	sp.VarInt(t.frozenTicksRun)
	return st.Frame(), sp.Frame()
}

func (t *tickRate) sendState() {
	st, _ := t.packets()
	t.s.broadcastJoined(st)
}

func (t *tickRate) sendStep() {
	_, sp := t.packets()
	t.s.broadcastJoined(sp)
}

func (t *tickRate) isSprinting() bool { return t.scheduledSprint > 0 }

func (t *tickRate) checkShouldSprintThisTick() bool {
	if !t.runGameElems {
		return false
	}
	if t.remainingSprint > 0 {
		t.sprintStart = time.Now()
		t.remainingSprint--
		return true
	}
	t.finishSprint()
	return false
}

func (t *tickRate) endTickWork() {
	t.sprintTimeSpend += time.Since(t.sprintStart).Nanoseconds()
}

func (t *tickRate) finishSprint() {
	done := t.scheduledSprint - t.remainingSprint
	ms := math.Max(1, float64(t.sprintTimeSpend)) / 1e6
	tps := int32(1000 * float64(done) / ms)
	var per float64
	if done == 0 {
		per = float64(float32(t.nanosPerTick) / 1e6)
	} else {
		per = ms / float64(done)
	}
	t.scheduledSprint = 0
	t.sprintTimeSpend = 0
	src := command.NewSource(cmdEnv{t.s}, nil, "")
	src.SendSuccess(command.Translate("commands.tick.sprint.report", tps, fmt.Sprintf("%.2f", per)), true)
	t.remainingSprint = 0
	t.setFrozenRaw(t.previousIsFrozen)
}

func (t *tickRate) setFrozenRaw(b bool) {
	t.frozen = b
	t.sendState()
}

// --- command.TickManager ---

func (t *tickRate) TickRate() float32       { return t.rate }
func (t *tickRate) NanosPerTick() int64     { return t.nanosPerTick }
func (t *tickRate) IsFrozen() bool          { return t.frozen }
func (t *tickRate) IsSprinting() bool       { return t.isSprinting() }
func (t *tickRate) IsSteppingForward() bool { return t.frozenTicksRun > 0 }
func (t *tickRate) SetTickRate(r float32)   { t.setRate(r); t.sendState() }
func (t *tickRate) SetFrozen(b bool)        { t.setFrozenRaw(b) }

func (t *tickRate) StepIfPaused(n int) bool {
	if !t.frozen {
		return false
	}
	t.frozenTicksRun = int32(n)
	t.sendStep()
	return true
}

func (t *tickRate) StopStepping() bool {
	if t.frozenTicksRun > 0 {
		t.frozenTicksRun = 0
		t.sendStep()
		return true
	}
	return false
}

func (t *tickRate) StopSprinting() bool {
	if t.remainingSprint > 0 {
		t.finishSprint()
		return true
	}
	return false
}

func (t *tickRate) RequestSprint(n int) bool {
	was := t.remainingSprint > 0
	t.sprintTimeSpend = 0
	t.scheduledSprint = int64(n)
	t.remainingSprint = int64(n)
	t.previousIsFrozen = t.frozen
	t.setFrozenRaw(false)
	return was
}

// AverageTickNanos は MinecraftServer.getAverageTickTimeNanos。
func (t *tickRate) AverageTickNanos() int64 {
	n := t.count
	if n < 1 {
		n = 1
	}
	if n > 100 {
		n = 100
	}
	return t.aggregated / int64(n)
}

// TickTimesNanos は getTickTimesNanos(リングバッファそのまま 100 個)。
func (t *tickRate) TickTimesNanos() []int64 { return append([]int64(nil), t.times[:]...) }

// record は 1 tick の所要時間を数える。
func (t *tickRate) record(d time.Duration) {
	i := t.count % 100
	t.aggregated -= t.times[i]
	t.aggregated += d.Nanoseconds()
	t.times[i] = d.Nanoseconds()
	t.count++
}
