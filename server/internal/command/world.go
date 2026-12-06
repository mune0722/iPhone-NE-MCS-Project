package command

import (
	"math"
	"strconv"
	"strings"
)

// World は時間・天気・難易度(/time /weather /difficulty 用)。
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

// parseTime は TimeArgument(数値に単位 d=24000, s=20, t=1 を付けられる)。
func parseTime(s string, min int64) (int64, bool) {
	unit := 1.0
	switch {
	case strings.HasSuffix(s, "d"):
		unit, s = 24000, s[:len(s)-1]
	case strings.HasSuffix(s, "s"):
		unit, s = 20, s[:len(s)-1]
	case strings.HasSuffix(s, "t"):
		s = s[:len(s)-1]
	}
	f, err := strconv.ParseFloat(s, 32)
	if err != nil {
		return 0, false
	}
	v := int64(math.Round(float64(float32(f)) * unit))
	if v < min {
		return 0, false
	}
	return v, true
}

func javaFloat(f float32) string {
	s := strconv.FormatFloat(float64(f), 'f', -1, 32)
	if !strings.Contains(s, ".") {
		s += ".0"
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

func timeCommand(env Env, w World, input, rest string) {
	args := strings.Fields(rest)
	self := env.Self()
	clock := "minecraft:overworld"
	if len(args) >= 2 && args[0] == "of" {
		clock = ns(args[1])
		if _, _, _, ok := w.Clock(clock); !ok {
			env.Reply(self, errLine("argument.resource.not_found", text(clock), text("minecraft:world_clock")))
			return
		}
		args = args[2:]
	}
	if len(args) == 0 {
		incomplete(env, input)
		return
	}
	ticks, paused, rate, _ := w.Clock(clock)
	switch args[0] {
	case "set":
		if len(args) != 2 {
			incomplete(env, input)
			return
		}
		if v, ok := parseTime(args[1], 0); ok {
			if v == ticks {
				env.Reply(self, errLine("commands.time.set.already_at_time", text(clock), v))
				return
			}
			w.SetClockTicks(clock, v)
			env.Reply(self, translate("commands.time.set.absolute", text(clock), v))
			return
		}
		marker := ns(args[1])
		for _, tl := range timelines {
			if tl.clock != clock {
				continue
			}
			if t, ok := tl.markers[marker]; ok {
				w.SetClockTicks(clock, moveToMarker(ticks, t, tl.period))
				env.Reply(self, translate("commands.time.set.time_marker", text(clock), text(marker)))
				return
			}
		}
		env.Reply(self, errLine("commands.time.no_time_marker_found", text(marker), text(clock)))
	case "add":
		if len(args) != 2 {
			incomplete(env, input)
			return
		}
		v, ok := parseTime(args[1], math.MinInt32)
		if !ok {
			env.Reply(self, errLine("argument.time.invalid_unit"))
			return
		}
		w.SetClockTicks(clock, ticks+v)
		env.Reply(self, translate("commands.time.set.absolute", text(clock), ticks+v))
	case "query":
		if len(args) != 2 {
			incomplete(env, input)
			return
		}
		if args[1] == "gametime" {
			env.Reply(self, translate("commands.time.query.gametime", w.GameTime()))
			return
		}
		name := ns(args[1])
		tl, ok := timelines[name]
		if !ok {
			env.Reply(self, errLine("argument.resource.not_found", text(name), text("minecraft:timeline")))
			env.Reply(self, contextLine(input, false))
			return
		}
		v := ticks
		if tl.period > 0 {
			v = ticks % tl.period
		}
		env.Reply(self, translate("commands.time.query.timeline", text(name), v))
	case "pause", "resume":
		want := args[0] == "pause"
		if paused == want {
			key := "commands.time.pause.already_running"
			if want {
				key = "commands.time.pause.already_paused"
			}
			env.Reply(self, errLine(key, text(clock)))
			return
		}
		w.SetClockPaused(clock, want)
		key := "commands.time.resume"
		if want {
			key = "commands.time.pause"
		}
		env.Reply(self, translate(key, text(clock)))
	case "rate":
		if len(args) != 2 {
			incomplete(env, input)
			return
		}
		f, err := strconv.ParseFloat(args[1], 32)
		if err != nil || f < 0 {
			env.Reply(self, errLine("parsing.float.invalid", text(args[1])))
			return
		}
		r := float32(f)
		if r == rate {
			env.Reply(self, errLine("commands.time.rate.already_same", text(clock), javaFloat(r)))
			return
		}
		w.SetClockRate(clock, r)
		env.Reply(self, translate("commands.time.rate", text(clock), javaFloat(r)))
	default:
		env.Reply(self, errLine("command.unknown.argument"))
		env.Reply(self, contextLine(input, true))
	}
}

func weatherCommand(env Env, w World, input, rest string) {
	args := strings.Fields(rest)
	if len(args) == 0 || len(args) > 2 {
		incomplete(env, input)
		return
	}
	dur := -1
	if len(args) == 2 {
		v, ok := parseTime(args[1], 1)
		if !ok {
			env.Reply(env.Self(), errLine("argument.time.tick_count_too_low", 1, 0))
			return
		}
		dur = int(v)
	}
	pick := func(kind string) int {
		if dur == -1 {
			return w.SampleWeather(kind)
		}
		return dur
	}
	switch args[0] {
	case "clear":
		w.SetWeather(pick("rain_delay"), 0, false, false)
		env.Reply(env.Self(), translate("commands.weather.set.clear"))
	case "rain":
		w.SetWeather(0, pick("rain_duration"), true, false)
		env.Reply(env.Self(), translate("commands.weather.set.rain"))
	case "thunder":
		w.SetWeather(0, pick("thunder_duration"), true, true)
		env.Reply(env.Self(), translate("commands.weather.set.thunder"))
	default:
		env.Reply(env.Self(), errLine("command.unknown.argument"))
		env.Reply(env.Self(), contextLine(input, true))
	}
}

func difficultyCommand(env Env, w World, input, rest string) {
	args := strings.Fields(rest)
	self := env.Self()
	name := func(d int) Msg { return translate("options.difficulty." + difficultyNames[d]) }
	if len(args) == 0 {
		env.Reply(self, translate("commands.difficulty.query", name(w.Difficulty())))
		return
	}
	for d, n := range difficultyNames {
		if n == args[0] {
			if w.Difficulty() == d {
				env.Reply(self, errLine("commands.difficulty.failure", name(d)))
				return
			}
			w.SetDifficulty(d)
			env.Reply(self, translate("commands.difficulty.success", name(d)))
			return
		}
	}
	env.Reply(self, errLine("command.unknown.argument"))
	env.Reply(self, contextLine(input, true))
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
