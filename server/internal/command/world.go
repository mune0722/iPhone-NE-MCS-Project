package command

import (
	"math"
	"strings"
)

// World は時間・天気・難易度・ブロック・スポーン地点・ワールドボーダーなど(サーバー側の世界)。
type World interface {
	GameTime() int64
	// Clock は時計(minecraft:overworld など)の状態。ok=false なら存在しない。
	Clock(id string) (ticks int64, paused bool, rate float32, ok bool)
	SetClockTicks(id string, ticks int64)
	SetClockPaused(id string, paused bool)
	SetClockRate(id string, rate float32)
	// SetWeather は MinecraftServer.setWeatherParameters(晴れの時間, 雨(雷)の時間, 雨, 雷)。
	SetWeather(clearTime, rainTime int, raining, thundering bool)
	// SampleWeather は天気の継続時間の既定値をバニラの乱数の範囲から引く(rain_delay / rain_duration / thunder_duration)。
	SampleWeather(kind string) int
	Difficulty() int
	SetDifficulty(d int)
	DefaultGameMode() int
	SetDefaultGameMode(m int)
	// WorldSpawn はワールドのスポーン地点(ブロック座標と向き)。
	WorldSpawn() (x, y, z int, yaw, pitch float32)
	SetWorldSpawn(x, y, z int, yaw, pitch float32)
	// Loaded は x,z のチャンクが読み込まれているか。InWorld は高さを含めて世界の中か。
	Loaded(x, z int) bool
	InWorld(x, y, z int) bool
	// InSpawnableBounds は Level.isInSpawnableBounds(水平 ±30000000、高さは世界の範囲内)。
	InSpawnableBounds(x, y, z int) bool
	// BlockState はブロックの状態の番号(読み込まれていなければ ok=false)。
	BlockState(x, y, z int) (state int32, ok bool)
	// SetBlockState は置く(隣への更新・クライアントへの送信込み)。変わったなら true。
	SetBlockState(x, y, z int, state int32) bool
	// BreakBlock はブロックを壊す(ドロップあり)。
	BreakBlock(x, y, z int, drop bool) bool
	// ForceChunk は ServerLevel.setChunkForced(変わったなら true)。ForcedChunks は ChunkPos.pack の昇順。
	ForceChunk(dim string, cx, cz int, forced bool) bool
	ForcedChunks(dim string) []int64
	// Border はワールドボーダー。
	Border() Border
}

// Border は WorldBorder(大きさはゲーム時刻に沿って動く。時間は tick)。
type Border interface {
	Size() float64
	LerpTime() int64 // 動いている間の残り tick
	Center() (x, z float64)
	Damage() float64 // damage_per_block
	Buffer() float64 // safe_zone
	WarningTime() int
	WarningBlocks() int
	SetCenter(x, z float64)
	SetSize(size float64)
	LerpSize(from, to float64, ticks int64)
	SetDamage(v float64)
	SetBuffer(v float64)
	SetWarningTime(ticks int)
	SetWarningBlocks(n int)
}

// timeline はバニラの data/minecraft/timeline(26.3)。
type timeline struct {
	clock   string
	period  int64 // 0 なら周期なし
	markers map[string]int64
	shown   map[string]bool
}

var timelines = map[string]timeline{
	"minecraft:day": {"minecraft:overworld", 24000,
		map[string]int64{"minecraft:day": 1000, "minecraft:midnight": 18000, "minecraft:night": 13000, "minecraft:noon": 6000,
			"minecraft:roll_village_siege": 18000, "minecraft:wake_up_from_sleep": 0},
		map[string]bool{"minecraft:day": true, "minecraft:midnight": true, "minecraft:night": true, "minecraft:noon": true}},
	"minecraft:early_game":        {"minecraft:overworld", 0, nil, nil},
	"minecraft:moon":              {"minecraft:overworld", 192000, nil, nil},
	"minecraft:villager_schedule": {"minecraft:overworld", 24000, nil, nil},
}

var difficultyNames = [...]string{"peaceful", "easy", "normal", "hard"}

func ns(s string) string {
	if !strings.Contains(s, ":") {
		return "minecraft:" + s
	}
	return s
}

// moveToMarker は ClockTimeMarker.resolveTimeToMoveTo(次にその時刻になる時点へ進める)。
func moveToMarker(cur, ticks, period int64) int64 {
	if period == 0 {
		return ticks
	}
	d := ticks - cur%period
	if d <= 0 {
		d += period
	}
	return cur + d
}

// WakeUpFromSleep は ServerLevel.tick の寝過ごし(タイムライン day のマーカー wake_up_from_sleep まで時計を進める)。
// 今ちょうどその時刻なら動かさない(ClockTimeMarker.occursAt)。動かすときは新しい ticks と true を返す。
func WakeUpFromSleep(cur int64) (int64, bool) {
	tl := timelines["minecraft:day"]
	t := tl.markers["minecraft:wake_up_from_sleep"]
	if cur%tl.period == t {
		return cur, false
	}
	return moveToMarker(cur, t, tl.period), true
}

var _ = math.MaxInt32
