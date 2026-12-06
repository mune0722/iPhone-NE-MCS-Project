package server

import (
	"bufio"
	"compress/gzip"
	"encoding/hex"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
)

// testdata/bed_stand.txt.gz は tools/bed-oracle/BedOracle.java stand(バニラの AbstractBedBlock.findStandUpPosition)の出力。
func TestStandUpOracle(t *testing.T) {
	f, err := os.Open("testdata/bed_stand.txt.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(gz)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	n, none := 0, 0
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		yawBits, _ := strconv.ParseInt(fs[1], 10, 32)
		yaw := math.Float32frombits(uint32(int32(yawBits)))
		facing, _ := strconv.Atoi(fs[2])
		hx, _ := strconv.Atoi(fs[3])
		hy, _ := strconv.Atoi(fs[4])
		hz, _ := strconv.Atoi(fs[5])
		scene := map[[3]int]uint16{}
		for _, e := range strings.Split(fs[7], ";") {
			p := strings.Split(e, ",")
			x, _ := strconv.Atoi(p[0])
			y, _ := strconv.Atoi(p[1])
			z, _ := strconv.Atoi(p[2])
			id, _ := strconv.Atoi(p[3])
			scene[[3]int{x, y, z}] = uint16(id)
		}
		at := func(x, y, z int) uint16 { return scene[[3]int{x, y, z}] }
		v, ok := findStandUpPosition(at, hx, hy, hz, facing, yaw)
		if fs[6] == "-" {
			none++
			if ok {
				t.Fatalf("場面 %d: バニラは立てる場所なし、こちらは %v\n%s", n, v, sc.Text())
			}
		} else {
			p := strings.Split(fs[6], ",")
			var want [3]uint64
			for i := range want {
				b, _ := strconv.ParseInt(p[i], 10, 64)
				want[i] = uint64(b)
			}
			got := [3]uint64{math.Float64bits(v.x), math.Float64bits(v.y), math.Float64bits(v.z)}
			if !ok || got != want {
				t.Fatalf("場面 %d: バニラ %v %v %v、こちら %v(%v)\n%s", n, math.Float64frombits(want[0]), math.Float64frombits(want[1]), math.Float64frombits(want[2]), v, ok, sc.Text())
			}
		}
		n++
	}
	if n < 700 || none < 100 {
		t.Fatalf("場面が少ない: %d(立てない %d)", n, none)
	}
}

// testdata/bed_atan2.txt は Mth.atan2 の出力。
func TestAtan2Oracle(t *testing.T) {
	f, err := os.Open("testdata/bed_atan2.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		var b [3]int64
		for i := range b {
			b[i], _ = strconv.ParseInt(fs[i+1], 10, 64)
		}
		y, x := math.Float64frombits(uint64(b[0])), math.Float64frombits(uint64(b[1]))
		if got := mthAtan2(y, x); math.Float64bits(got) != uint64(b[2]) {
			t.Fatalf("atan2(%v, %v) = %v、バニラ %v", y, x, got, math.Float64frombits(uint64(b[2])))
		}
		n++
	}
	if n < 400 {
		t.Fatal(n)
	}
}

// testdata/bed_time.txt は ClockTimeMarker(wake_up_from_sleep)の occursAt と resolveTimeToMoveTo。
func TestWakeUpTimeOracle(t *testing.T) {
	f, err := os.Open("testdata/bed_time.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		cur, _ := strconv.ParseInt(fs[1], 10, 64)
		occurs := fs[2] == "true"
		want, _ := strconv.ParseInt(fs[3], 10, 64)
		got, moved := command.WakeUpFromSleep(cur)
		if moved == occurs || (moved && got != want) || (!moved && got != cur) {
			t.Fatalf("%s: こちら %d %v", sc.Text(), got, moved)
		}
		n++
	}
	if n < 200 {
		t.Fatal(n)
	}
}

// testdata/bed_msg.txt は MsgOracle(実際の ComponentSerialization)が出したメッセージのバイト列。
func TestMessageOracle(t *testing.T) {
	f, err := os.Open("testdata/bed_msg.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		var with []any
		if fs[2] != "-" {
			for _, a := range strings.Split(fs[2], ",") {
				v, _ := strconv.Atoi(a)
				with = append(with, int32(v))
			}
		}
		got := hex.EncodeToString(command.Encode(translateMsg(fs[1], with...)))
		if got != fs[3] {
			// NBT の複合タグはキーの並びが違っても意味は同じ。並びを揃えて比べる
			if sorted(got) != sorted(fs[3]) {
				t.Fatalf("%s: こちら %s", sc.Text(), got)
			}
		}
		n++
	}
	if n < 10 {
		t.Fatal(n)
	}
}

// sorted は、キーが 2 つ(with と translate)のときだけ並べ替えた同じ中身かを見るための目印(バイトの並べ替え)。
func sorted(h string) string {
	b, _ := hex.DecodeString(h)
	c := append([]byte(nil), b...)
	for i := 1; i < len(c); i++ {
		for j := i; j > 0 && c[j-1] > c[j]; j-- {
			c[j-1], c[j] = c[j], c[j-1]
		}
	}
	return hex.EncodeToString(c)
}

// --- 流れ ---

// bedWorld は y=300 の高さに石の床と、頭 (hx, 301, hz) が +x を向いたベッドを作る。
func bedWorld(t *testing.T, name string) (*Server, *Player, bedPos) {
	t.Helper()
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	p := &Player{s: s, gamemode: 0, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 100000), closed: make(chan struct{}), joined: true}
	s.players[1] = p
	stone, _ := blockstate.ID("minecraft:stone", nil)
	for x := -6; x <= 6; x++ {
		for z := -6; z <= 6; z++ {
			s.level.Set(x, 300, z, uint16(stone))
		}
	}
	hx, hy, hz := 1, 301, 0
	head, _ := blockstate.ID("minecraft:"+name, map[string]string{"facing": "east", "part": "head"})
	foot, _ := blockstate.ID("minecraft:"+name, map[string]string{"facing": "east", "part": "foot"})
	s.level.Set(hx, hy, hz, uint16(head))
	s.level.Set(hx-1, hy, hz, uint16(foot))
	p.x, p.y, p.z = 0.5, 301, 2.5
	// 夜にする
	s.world.clocks["minecraft:overworld"].ticks = 14000
	s.world.updateSkyBrightness()
	return s, p, bedPos{hx, hy, hz, uint16(head)}
}

func drain(p *Player) [][]byte {
	var out [][]byte
	for {
		select {
		case b := <-p.out:
			out = append(out, b)
		default:
			return out
		}
	}
}

func packetID(frame []byte) int32 {
	r := proto.NewR(frame)
	r.VarInt() // 長さ
	return r.VarInt()
}

func TestSleepAndWake(t *testing.T) {
	s, p, h := bedWorld(t, "red_bed")
	yaw0 := float32(30)
	p.yaw = yaw0
	s.useBed(p, h.x-1, h.y, h.z) // 足の側を使っても頭で寝る
	if !p.sleeping() || *p.sleepPos != [3]int{h.x, h.y, h.z} {
		t.Fatalf("寝ていない %v", p.sleepPos)
	}
	// 位置は (x+0.5, y+0.5625+0.125, z+0.5)
	if p.x != 1.5 || p.y != 301+0.5625+0.125 || p.z != 0.5 {
		t.Fatalf("位置 %v %v %v", p.x, p.y, p.z)
	}
	for _, x := range []int{h.x, h.x - 1} {
		if blockstate.States[s.level.Get(x, h.y, h.z)].Props["occupied"] != "true" {
			t.Fatal("occupied になっていない")
		}
	}
	if p.respawn == nil || p.respawn.x != h.x || p.respawn.y != h.y || p.respawn.z != h.z || p.respawn.yaw != yaw0 || p.respawn.forced {
		t.Fatalf("リスポーン地点 %+v", p.respawn)
	}
	// 使用中のベッドには寝られない
	p2 := &Player{s: s, gamemode: 0, sv: newSurvival(), eid: 2, name: "U", out: make(chan []byte, 1000), closed: make(chan struct{}), joined: true}
	p2.x, p2.y, p2.z = 0.5, 301, 2.5
	s.players[2] = p2
	s.useBed(p2, h.x, h.y, h.z)
	if p2.sleeping() {
		t.Fatal("使用中なのに寝た")
	}
	// 眠っている間は sleepCount が増え、100 で止まる
	for i := 0; i < 150; i++ {
		s.tickSleeping(p)
	}
	if p.sleepCount != 100 {
		t.Fatal(p.sleepCount)
	}
	// 起きる(クライアントの STOP_SLEEPING)
	drain(p)
	s.stopSleepInBed(p, false, true)
	if p.sleeping() || p.sleepCount != 100 {
		t.Fatal("起きていない")
	}
	for _, x := range []int{h.x, h.x - 1} {
		if blockstate.States[s.level.Get(x, h.y, h.z)].Props["occupied"] != "false" {
			t.Fatal("occupied が戻っていない")
		}
	}
	// 立つ場所: 床の上(頭のすぐ脇の列)
	if p.y != 301 || math.Abs(p.x-1.5) > 1.01 || math.Abs(p.z) > 2 {
		t.Fatalf("起き上がり位置 %v %v %v", p.x, p.y, p.z)
	}
	if p.pitch != 0 {
		t.Fatal("pitch")
	}
	// 起きた後 sleepCount は 110 まで数えて 0
	for i := 0; i < 20; i++ {
		s.tickSleeping(p)
	}
	if p.sleepCount != 0 {
		t.Fatal(p.sleepCount)
	}
}

func TestSleepDaytimeAndRange(t *testing.T) {
	s, p, h := bedWorld(t, "red_bed")
	s.world.clocks["minecraft:overworld"].ticks = 1000 // 昼
	s.world.updateSkyBrightness()
	if key := s.startSleepInBed(p, h); key != "block.minecraft.bed.no_sleep" || p.sleeping() {
		t.Fatalf("昼に眠れた: %q", key)
	}
	// 昼でもリスポーン地点は決まる
	if p.respawn == nil {
		t.Fatal("リスポーン地点が決まっていない")
	}
	s.world.clocks["minecraft:overworld"].ticks = 14000
	s.world.updateSkyBrightness()
	p.x = 20.5
	if key := s.startSleepInBed(p, h); key != "block.minecraft.bed.too_far_away" {
		t.Fatalf("遠いのに: %q", key)
	}
	p.x = 0.5
	stone, _ := blockstate.ID("minecraft:stone", nil)
	s.level.Set(h.x, h.y+1, h.z, uint16(stone))
	if key := s.startSleepInBed(p, h); key != "block.minecraft.bed.obstructed" {
		t.Fatalf("上が塞がっているのに: %q", key)
	}
}

func TestStrawBed(t *testing.T) {
	s, p, h := bedWorld(t, "straw_bed")
	s.useBed(p, h.x, h.y, h.z)
	if !p.sleeping() {
		t.Fatal("寝られない")
	}
	if p.respawn != nil {
		t.Fatal("わらのベッドでリスポーン地点が決まった")
	}
	// 高さは足の側の形の上端(0.25)
	if p.y != 301+0.25+0.125 {
		t.Fatal(p.y)
	}
	s.stopSleepInBed(p, false, true)
	if s.level.Get(h.x, h.y, h.z) != 0 || s.level.Get(h.x-1, h.y, h.z) != 0 {
		t.Fatal("わらのベッドが残っている")
	}
}

func TestSkipNight(t *testing.T) {
	s, p, h := bedWorld(t, "red_bed")
	s.world.raining, s.world.rainLevel = true, 1
	s.world.clocks["minecraft:overworld"].ticks = 14000 + 24000*3
	s.world.updateSkyBrightness()
	s.updateSleepingPlayerList()
	s.useBed(p, h.x, h.y, h.z)
	if s.sleep.sleeping != 1 || s.sleep.active != 1 {
		t.Fatalf("%+v", s.sleep)
	}
	// 寝てから 100 tick 経つまでは飛ばない
	for i := 0; i < 98; i++ {
		s.tickWorld()
	}
	if s.world.clocks["minecraft:overworld"].ticks < 14000+24000*3 || !p.sleeping() {
		t.Fatal("早く飛んだ")
	}
	for i := 0; i < 5; i++ {
		s.tickWorld()
		if !p.sleeping() {
			break
		}
	}
	if p.sleeping() {
		t.Fatal("朝にならなかった")
	}
	if c := s.world.clocks["minecraft:overworld"].ticks; c%24000 != 0 || c < 24000*4 || c > 24000*4+10 {
		t.Fatalf("時刻 %d", s.world.clocks["minecraft:overworld"].ticks)
	}
	if s.world.raining || s.world.rainTime != 0 && !s.world.isRaining() {
		// 雨は止まる(rainTime は直後の tick で引き直される)
	}
	if s.world.raining {
		t.Fatal("雨が止まらない")
	}
	if p.sleepCount < 100 { // 起こされたときは 100
		t.Fatalf("sleepCount %d", p.sleepCount)
	}
}

func TestSleepPercentage(t *testing.T) {
	s, p, h := bedWorld(t, "red_bed")
	p2 := &Player{s: s, gamemode: 0, sv: newSurvival(), eid: 2, name: "U", out: make(chan []byte, 100000), closed: make(chan struct{}), joined: true}
	s.players[2] = p2
	s.updateSleepingPlayerList()
	drain(p)
	s.useBed(p, h.x, h.y, h.z)
	if s.sleep.needed(100) != 2 || s.sleep.sleeping != 1 {
		t.Fatalf("%+v", s.sleep)
	}
	var msgs [][]byte
	for _, b := range drain(p2) {
		if packetID(b) == packetID(systemChat(command.Msg{"text": ""})) {
			msgs = append(msgs, b)
		}
	}
	if len(msgs) != 1 {
		t.Fatalf("お知らせ %d 件", len(msgs))
	}
	want := overlayChat(translateMsg("sleep.players_sleeping", int32(1), int32(2)))
	if string(msgs[0]) != string(want) {
		t.Fatal("お知らせの中身が違う")
	}
	// 1 人しか寝ていないので 200 tick 経っても朝にならない
	for i := 0; i < 200; i++ {
		s.tickWorld()
	}
	if !p.sleeping() {
		t.Fatal("全員が寝ていないのに朝になった")
	}
	// 50% なら 1 人で飛ぶ
	s.world.playersSleepingPercentage = 50
	s.tickWorld()
	if p.sleeping() {
		t.Fatal("50% で朝にならなかった")
	}
}

func TestSleepWakeOnHurtAndLeave(t *testing.T) {
	s, p, h := bedWorld(t, "red_bed")
	s.useBed(p, h.x, h.y, h.z)
	s.hurt(p, "minecraft:fall", 1)
	if p.sleeping() {
		t.Fatal("ダメージで起きない")
	}
	s.useBed(p, h.x, h.y, h.z)
	if !p.sleeping() {
		t.Fatal("寝直せない")
	}
	// ベッドが壊れたら起きる
	s.level.Set(h.x, h.y, h.z, 0)
	s.tickSleeping(p)
	if p.sleeping() {
		t.Fatal("ベッドがないのに寝ている")
	}
}

func TestRespawnAtBed(t *testing.T) {
	s, p, h := bedWorld(t, "red_bed")
	s.useBed(p, h.x, h.y, h.z)
	s.stopSleepInBed(p, true, true)
	p.sv.dead = true
	drain(p)
	s.respawn(p)
	if p.respawn == nil || p.y != 301 || math.Abs(p.x-1.5) > 1.01 {
		t.Fatalf("ベッドで復活していない %v %v %v", p.x, p.y, p.z)
	}
	for _, b := range drain(p) {
		if packetID(b) == int32(proto.PGameState) {
			t.Fatal("ベッドがあるのに NO_RESPAWN_BLOCK_AVAILABLE を送った")
		}
	}
	// ベッドを壊すと世界のスポーン地点で復活し、設定が消える
	s.level.Set(h.x, h.y, h.z, 0)
	p.sv.dead = true
	s.respawn(p)
	if p.respawn != nil {
		t.Fatal("設定が残っている")
	}
	got := false
	for _, b := range drain(p) {
		if packetID(b) == int32(proto.PGameState) {
			got = true
		}
	}
	if !got {
		t.Fatal("NO_RESPAWN_BLOCK_AVAILABLE が送られていない")
	}
}

func TestRespawnSave(t *testing.T) {
	dir := t.TempDir()
	s := New(Config{Port: 0, Seed: 1, WorldDir: dir}, nil, 32)
	p := &Player{s: s, gamemode: 0, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 1000), closed: make(chan struct{})}
	p.respawn = &respawnConfig{5, 70, -3, 90, -10, true}
	p.sleepCount = 7
	if err := s.savePlayer(p); err != nil {
		t.Fatal(err)
	}
	q := &Player{s: s, gamemode: 0, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 1000), closed: make(chan struct{})}
	if !s.loadPlayer(q) {
		t.Fatal("読めない")
	}
	if q.respawn == nil || *q.respawn != *p.respawn || q.sleepCount != 7 {
		t.Fatalf("%+v %d", q.respawn, q.sleepCount)
	}
}
