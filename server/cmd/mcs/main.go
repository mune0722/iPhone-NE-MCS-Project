// mcs は PC(Linux/Windows)で動かす確認用のサーバー。エンジンは CPU 版。
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/server"
)

func main() {
	port := flag.Int("port", 25565, "待ち受けポート")
	stats := flag.Duration("stats", 0, "統計を表示する間隔(0で表示しない)")
	worldDir := flag.String("world", "world", "ワールドの保存先(Anvil 形式、空なら保存しない)")
	view := flag.Int("view", 8, "描画距離(チャンク)")
	seed := flag.Int64("seed", 1, "ワールドのシード")
	mode := flag.Int("gamemode", 0, "新しいプレイヤーのゲームモード(0 サバイバル、1 クリエイティブ、2 アドベンチャー、3 スペクテイター)")
	flag.Parse()
	s := server.New(server.Config{Port: *port, Seed: *seed, WorldDir: *worldDir, ViewDistance: *view, GameMode: *mode}, nil, 32)
	s.Logs.Echo = func(e server.LogEntry) {
		fmt.Printf("%s [%s] %s\n", time.UnixMilli(e.Time).Format("15:04:05"), e.Level, e.Msg)
	}
	if err := s.Start(); err != nil {
		fmt.Println("起動できません:", err)
		os.Exit(1)
	}
	if *stats > 0 {
		go func() {
			for range time.Tick(*stats) {
				fmt.Println(s.StatsJSON())
			}
		}()
	}
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	<-c
	s.Stop()
}
