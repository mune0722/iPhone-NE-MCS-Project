// Package placement は「ブロックを置くとき、どの状態になるか」を決める。
// バニラの getStateForPlacement と updateShape、canSurvive、置き換えの判定に相当する。
// 入力はアイテム・クリックした場所と面・カーソル・プレイヤーの向きとスニーク・周りのブロック。
package placement

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// World は周りのブロックを読む。範囲外は空気を返すこと。
type World interface {
	Get(x, y, z int) uint16
}

// Click は use_item_on 1回分の入力。
type Click struct {
	Item       string  // "minecraft:oak_stairs"
	X, Y, Z    int     // クリックしたブロック
	Face       int     // 0=下 1=上 2=北 3=南 4=西 5=東(バニラの Direction の番号)
	CX, CY, CZ float64 // ブロック内のカーソル位置(0〜1)
	Yaw, Pitch float32
	Sneak      bool
	// NoGameMaster は、プレイヤーが op ではない(コマンドブロックなどを置けない)。
	NoGameMaster bool
	PX, PY, PZ   float64 // プレイヤーの足元(いまは使わない向きの判定用)
}

// Change は1か所の変化。
type Change struct {
	X, Y, Z int
	State   uint16
}

// 面の向き(バニラの Direction)
const (
	Down = iota
	Up
	North
	South
	West
	East
)

// Offsets は面ごとの隣のずれ。
var Offsets = [6][3]int{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}

var dirNames = [6]string{"down", "up", "north", "south", "west", "east"}

// Opposite は反対の面。
func Opposite(d int) int { return d ^ 1 }

var air = func() uint16 { id, _ := blockstate.ID("minecraft:air", nil); return uint16(id) }()

func st(id uint16) *blockstate.State { return &blockstate.States[id] }

// DirName は向きの番号の名前("north" など)。
func DirName(d int) string { return dirNames[d] }
