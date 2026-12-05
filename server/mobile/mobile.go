// Package mobile は iOS アプリから使う入口(gomobile bind 用)。
//
// Swift 側は TickEngine を実装して Core ML(Neural Engine)で光の区画バッチを計算する。
package mobile

import (
	"net"
	"path/filepath"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/lightnet"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/server"
)

// TickEngine は Swift 側で実装する計算エンジン(光の区画バッチ)。
// in は入力5面、戻り値は出力2面(どちらも uint8、並びは [面][バッチ][y][z][x]、1区画 18×18×18)。
type TickEngine interface {
	Name() string
	// Batch は1回に計算する区画の数(モデルの形で決まる)。
	Batch() int
	Tick(in []byte) ([]byte, error)
}

type Server struct {
	s *server.Server
}

// NewServer はサーバーを作る。npu が nil なら CPU 版だけで動く。worldDir はワールドの保存先(空なら保存しない)。
func NewServer(port int, worldDir string, npu TickEngine) *Server {
	var e lightnet.Engine
	batch := 32
	if npu != nil {
		e = npu
		batch = npu.Batch()
	}
	cfg := server.Config{Port: port, Seed: 1, WorldDir: worldDir}
	if worldDir != "" {
		// iOS では作業ディレクトリに書けないので、ops.json はワールドの隣(Documents)に置く
		cfg.OpsFile = filepath.Join(filepath.Dir(worldDir), "ops.json")
	}
	return &Server{s: server.New(cfg, e, batch)}
}

// Console はサーバーのコンソールからコマンドを実行する(権限レベル 4。例: "op 名前")。結果はログに出る。
func (m *Server) Console(line string) { m.s.Console(line) }

func (m *Server) Start() error  { return m.s.Start() }
func (m *Server) Stop()         { m.s.Stop() }
func (m *Server) Running() bool { return m.s.Running() }

// Stats は画面表示用の統計(JSON)。
func (m *Server) Stats() string { return m.s.StatsJSON() }

// Logs は seq より新しいログ(JSON 配列)。
func (m *Server) Logs(after int64) string { return m.s.Logs.Since(after) }

// SetMode は計算エンジン(useCPU)と比較モードの切り替え。
func (m *Server) SetMode(useCPU, compare bool) { m.s.SetMode(useCPU, compare) }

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
