package main

import (
	"game/engine"
	"log"
	"runtime/debug"

	"github.com/hajimehoshi/ebiten/v2"
)

const (
	SCREENWIDTH  int = 490
	SCREENHEIGHT int = 300
)

func main() {
	// 设置软内存上限：现代 Go 的 GC 会据此更积极地回收，
	// 300MB 对纹理资源偏紧张，放宽到 512MB 减少不必要的 GC 抖动。
	debug.SetMemoryLimit(512 * 1024 * 1024)
	//设置log级别
	log.SetFlags(log.Llongfile)
	//配置窗体显示属性
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	//size
	ebiten.SetWindowSize(SCREENWIDTH*2, SCREENHEIGHT*2)
	//title
	ebiten.SetWindowTitle("Golang_DibaloⅡ")
	//TPS
	ebiten.SetTPS(60)
	gameStart := engine.NewGame()
	// 必须在使用资源前注册 defer，且先于 RunGame；
	// RunGame 正常返回后再清理连接，避免退出时泄漏。
	defer func() {
		if gameStart.Ws != nil {
			gameStart.CloseCon()
		}
	}()
	if err := ebiten.RunGame(gameStart); err != nil {
		log.Printf("game exited with error: %v", err)
	}
}
