// Package mobile は iOS アプリから使う入口(gomobile bind 用)。
//
// Swift 側は TickEngine を実装して Core ML(Neural Engine)で tick を計算する。
package mobile

import (
	"fmt"
	"net"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/engine"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/server"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/world"
)

// TickEngine は Swift 側で実装する計算エンジン。
// in は入力5面(uint8)、戻り値は出力7面(uint8)。並びは [面][y][z][x]。
type TickEngine interface {
	Name() string
	Tick(in []byte) ([]byte, error)
}

type Server struct {
	s *server.Server
}

// NewServer はサーバーを作る。npu が nil なら CPU 版だけで動く。worldDir はワールドの保存先(空なら保存しない)。
func NewServer(port int, worldDir string, npu TickEngine) *Server {
	var e engine.Engine
	if npu != nil {
		e = npu
	}
	return &Server{s: server.New(server.Config{Port: port, Seed: 1, WorldDir: worldDir}, e)}
}

func (m *Server) Start() error  { return m.s.Start() }
func (m *Server) Stop()         { m.s.Stop() }
func (m *Server) Running() bool { return m.s.Running() }

// Stats は画面表示用の統計(JSON)。
func (m *Server) Stats() string { return m.s.StatsJSON() }

// Logs は seq より新しいログ(JSON 配列)。
func (m *Server) Logs(after int64) string { return m.s.Logs.Since(after) }

// SetMode は計算エンジン(useCPU)と比較モードの切り替え。
func (m *Server) SetMode(useCPU, compare bool) { m.s.SetMode(useCPU, compare) }

// WorldShape は "Y,Z,X"。
func WorldShape() string {
	return fmt.Sprintf("%d,%d,%d", world.SizeY, world.SizeZ, world.SizeX)
}

// LocalIPs は同じネットワークから接続するための IPv4 アドレス(カンマ区切り)。
func LocalIPs() string {
	var ips []string
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLinkLocalUnicast() {
				ips = append(ips, n.IP.String())
			}
		}
	}
	return strings.Join(ips, ",")
}
