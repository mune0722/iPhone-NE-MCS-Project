// Package gamerule はバニラ 26.3 のゲームルール(GameRules)の一覧・既定値・保存。
//
// 名前と型と既定値は 26.3 の GameRules(minecraft:game_rule)と同じ。保存はバニラと同じ
// data/minecraft/game_rules.dat(data の中に、名前 → Byte(真偽)か Int)。
// 26.1 以降は doDaylightCycle が advance_time・advance_weather に、keepInventory が keep_inventory のように
// snake_case に名前が変わっている。
package gamerule

import (
	"compress/gzip"
	"os"
	"path/filepath"
	"sort"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/nbt"
)

// Def はゲームルールの定義。
type Def struct {
	Name    string // minecraft: なし
	IsInt   bool
	Default int32 // 真偽は 0/1
}

func b(n string, d bool) Def {
	v := int32(0)
	if d {
		v = 1
	}
	return Def{Name: n, Default: v}
}
func i(n string, d int32) Def { return Def{Name: n, IsInt: true, Default: d} }

// Defs は全ルール(名前順)。26.3 のサーバーで gamerule に出るもの。
var Defs = []Def{
	b("advance_time", true), b("advance_weather", true), b("allow_entering_nether_using_portals", true),
	b("block_drops", true), b("block_explosion_drop_decay", true), b("command_block_output", true),
	b("command_blocks_work", true), b("drowning_damage", true), b("elytra_movement_check", true),
	b("ender_pearls_vanish_on_death", true), b("entity_drops", true), b("fall_damage", true),
	b("fire_damage", true), i("fire_spread_radius_around_player", 128), b("forgive_dead_players", true),
	b("freeze_damage", true), b("global_sound_events", true), b("immediate_respawn", false),
	b("keep_inventory", false), b("lava_source_conversion", false), b("limited_crafting", false),
	b("locator_bar", true), b("log_admin_commands", true), i("max_block_modifications", 32768),
	i("max_command_forks", 65536), i("max_command_sequence_length", 65536), i("max_entity_cramming", 24),
	i("max_snow_accumulation_height", 1), b("mob_drops", true),
	b("mob_explosion_drop_decay", true), b("mob_griefing", true), b("natural_health_regeneration", true),
	b("player_movement_check", true), i("players_nether_portal_creative_delay", 0),
	i("players_nether_portal_default_delay", 80), i("players_sleeping_percentage", 100),
	b("projectiles_can_break_blocks", true), b("pvp", true), b("raids", true), i("random_tick_speed", 3),
	b("reduced_debug_info", false), i("respawn_radius", 10), b("send_command_feedback", true),
	b("show_advancement_messages", true), b("show_death_messages", true), b("spawn_mobs", true),
	b("spawn_monsters", true), b("spawn_patrols", true), b("spawn_phantoms", true),
	b("spawn_wandering_traders", true), b("spawn_wardens", true), b("spawner_blocks_work", true),
	b("spectators_generate_chunks", true), b("spread_vines", true), b("tnt_explodes", true),
	b("tnt_explosion_drop_decay", false), b("universal_anger", false), b("water_source_conversion", true),
}

var byName = func() map[string]*Def {
	m := map[string]*Def{}
	for k := range Defs {
		m[Defs[k].Name] = &Defs[k]
	}
	return m
}()

// Lookup は名前(minecraft: は付いていても付いていなくてもよい)から定義を引く。
func Lookup(name string) *Def {
	if len(name) > 10 && name[:10] == "minecraft:" {
		name = name[10:]
	}
	return byName[name]
}

// Rules は今のワールドの値。
type Rules struct {
	vals    map[string]int32
	OnSet   func(name string, v int32) // 値が変わったときに呼ばれる(サーバー側の反映用)
	changed bool
}

func New() *Rules { return &Rules{vals: map[string]int32{}} }

func (r *Rules) get(name string) int32 {
	if len(name) > 10 && name[:10] == "minecraft:" {
		name = name[10:]
	}
	if v, ok := r.vals[name]; ok {
		return v
	}
	if d := byName[name]; d != nil {
		return d.Default
	}
	return 0
}

// Bool は真偽のルール(minecraft: 付きでも可)。
func (r *Rules) Bool(name string) bool { return r.get(name) != 0 }

// Int は整数のルール。
func (r *Rules) Int(name string) int32 { return r.get(name) }

// Set は値を入れる(真偽は 0/1)。
func (r *Rules) Set(name string, v int32) {
	if len(name) > 10 && name[:10] == "minecraft:" {
		name = name[10:]
	}
	if r.vals == nil {
		r.vals = map[string]int32{}
	}
	r.vals[name] = v
	r.changed = true
	if r.OnSet != nil {
		r.OnSet(name, v)
	}
}

// Dirty は保存が必要か。
func (r *Rules) Dirty() bool { return r.changed }

// Names は定義済みの名前(並び順は名前順)。
func Names() []string {
	var n []string
	for _, d := range Defs {
		n = append(n, d.Name)
	}
	sort.Strings(n)
	return n
}

func path(worldDir string) string {
	return filepath.Join(worldDir, "data", "minecraft", "game_rules.dat")
}

// Load は game_rules.dat を読む(なければ既定値)。
func (r *Rules) Load(worldDir string) {
	if worldDir == "" {
		return
	}
	f, err := os.Open(path(worldDir))
	if err != nil {
		return
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return
	}
	root, err := nbt.Read(gz)
	if err != nil {
		return
	}
	data, _ := root["data"].(map[string]any)
	for k, v := range data {
		name := k
		if len(name) > 10 && name[:10] == "minecraft:" {
			name = name[10:]
		}
		d := byName[name]
		if d == nil {
			continue
		}
		switch x := v.(type) {
		case int8:
			r.vals[name] = int32(x)
		case int32:
			r.vals[name] = x
		}
	}
}

// Save は game_rules.dat を書く。
func (r *Rules) Save(worldDir string) error {
	if worldDir == "" {
		return nil
	}
	data := map[string]any{}
	for _, d := range Defs {
		v := r.get(d.Name)
		if d.IsInt {
			data["minecraft:"+d.Name] = v
		} else {
			data["minecraft:"+d.Name] = int8(v)
		}
	}
	p := path(worldDir)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(f)
	err = nbt.Write(gz, map[string]any{"data": data, "DataVersion": int32(5023)})
	if e := gz.Close(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	r.changed = false
	return os.Rename(tmp, p)
}
