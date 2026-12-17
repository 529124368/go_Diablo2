package engine

import (
	"fmt"
	"game/controller"
	"game/engine/ws"
	"game/role/human"
	"game/status"
	"log"

	"game/tools"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
)

// 切换游戏场景
func (g *Game) ChangeScene(name string) {
	//角色选择场景
	if name == "select" {
		//选择角色场景
		status.Config.CurrentGameScence = tools.GAMESCENESELECTROLE
		g.ui.LoadGameCharaSelectImages()
	} else if name == "game" {
		//进入游戏场景
		status.Config.CurrentGameScence = tools.GAMESCENESTART
		w := sync.WaitGroup{}
		var ww *ws.WsNetManage = nil
		if status.Config.IsNetPlay {
			//网络链接
			ww = ws.NewNet(status.Config)
			g.Ws = ww.Con
			go ww.Start()
		}
		w.Add(3)
		//Palyer Init
		go func() {
			g.player = human.NewPlayer(5280, 1880, tools.IDLE, 0, 0, 0, &asset, g.mapManage, ww, g.ui, g.music)
			g.player.LoadImages("ba", "/man/warrior/", 2)
			w.Done()
		}()
		//Ui
		go func() {
			g.ui.LoadGameImages()
			w.Done()
		}()
		//Map Init
		go func() {
			g.mapManage.LoadMap()
			//加载动画
			g.mapManage.LoadAnm()
			w.Done()
		}()
		w.Wait()
		go func() {
		}()
	}
}

// Draw Game Update
func (g *Game) changeScenceGameUpdate() {
	g.count++
	g.count %= 100
	g.countForMap++
	if !status.Config.MusicIsPlay {
		//音乐
		status.Config.MusicIsPlay = true
		g.music.PlayMusic("Bar_act2_complete_tombs.wav", tools.MUSICWAV)
	}
	// 地图火把等动画帧计数放在固定 Update 中推进，不随渲染帧率变化
	if g.countForMap > 4 {
		countsFor20++
		countsFor20 %= 20
		countsFor8++
		countsFor8 %= 8
		g.countForMap = 0
	}
	//更新鼠标坐标信息
	g.player.MouseX = mouseX
	g.player.MouseY = mouseY

	//鼠标滚轮控制（限制缩放范围，避免缩到过小导致地图不可见）
	if _, wy := ebiten.Wheel(); wy != 0 {
		status.Config.MapZoom += int(wy)
		if status.Config.MapZoom < 4 {
			status.Config.MapZoom = 4
		} else if status.Config.MapZoom > 16 {
			status.Config.MapZoom = 16
		}
	}

	// 每帧重置点击消费标记，并记录鼠标是否位于 UI 上（供地面拾取等逻辑判断）
	status.Config.ClickHandled = false
	status.Config.PointerOverUI = g.ui.IsPointerOverUI(mouseX, mouseY)

	// 地图对象固定帧更新：NPC/怪物动画移动、地面掉落动画与拾取交互
	g.mapManage.Update(mouseX, mouseY, g.player.X, g.player.Y)
	// UI 事件（按钮、背包拖拽/装备/丢弃），需在地面拾取之后、玩家移动之前
	g.ui.EventLoop(mouseX, mouseY)

	//控制玩家
	nextx := 0
	nexty := 0
	var dir uint8
	//手机端
	if status.Config.IsMobile {
		g.ui.JoyStickright.Update()
		g.ui.JoyStickleft.Update()
		if g.ui.JoyStickleft.Dir != -1 {
			dir = tools.CaluteDir(g.ui.JoyStickleft.Dir)
			nextx, nexty = tools.CaluteDisXY(10, g.ui.JoyStickleft.Dir)
		} else {
			dir = g.player.Direction
			g.player.StopMove()
		}
	} else {
		//pc端
		dir = tools.CaluteDir(tools.CaluteDirAtan2(status.Config.PLAYERCENTERX, status.Config.PLAYERCENTERY, int64(mouseX), int64(mouseY)))

		//网络
		if status.Config.IsNetPlay && len(g.playerAI) > 0 {
			if controller.MouseOnceLeftPress() || controller.MouseOnceRightPress() {
				for _, v := range g.playerAI {
					v.In(mouseX, mouseY, int(g.player.X), int(g.player.Y))
				}
			}
		}
	}
	//主机玩家控制
	g.player.PlayerContr(nextx, nexty, dir, &g.count)
}

// Draw Game Scence
func (g *Game) ChangeScenceGameDraw(screen *ebiten.Image) {
	defer func() {
		if r := recover(); r != nil {
			// 渲染期异常不应直接终止游戏，记录后丢弃本帧，下一帧继续。
			log.Printf("render recovered: %v", r)
		}
	}()
	//获取玩家当前的地图块坐标
	mapX, mapY := tools.GetFloorPositionAt(g.player.X, g.player.Y)
	//玩家所在地图的逻辑坐标
	status.Config.MapTitleX = mapX
	status.Config.MapTitleY = mapY
	g.mapManage.SortLayer(mapX, mapY)
	//Draw floor
	g.mapManage.RenderFloor(screen, status.Config.CamerOffsetX, status.Config.CamerOffsetY)
	//切换渲染顺序
	if status.Config.DisplaySort {
		//Draw player
		g.player.Render(screen)
		//网络
		if status.Config.IsNetPlay && len(g.playerAI) > 0 {
			for _, v := range g.playerAI {
				v.Render(screen)
			}
		}
		//Draw Wall
		g.mapManage.RenderWall(screen, status.Config.CamerOffsetX, status.Config.CamerOffsetY)
		//Draw map Anmi
		g.mapManage.Render(screen, countsFor20, countsFor8, status.Config.CamerOffsetX, status.Config.CamerOffsetY)

	} else {
		//Draw Wall
		g.mapManage.RenderWall(screen, status.Config.CamerOffsetX, status.Config.CamerOffsetY)
		//Draw map Anmi
		g.mapManage.Render(screen, countsFor20, countsFor8, status.Config.CamerOffsetX, status.Config.CamerOffsetY)
		//Draw player
		g.player.Render(screen)
		//网络
		if status.Config.IsNetPlay && len(g.playerAI) > 0 {
			for _, v := range g.playerAI {
				v.Render(screen)
			}
		}
	}
	//Draw skill effects (plasma / lightning / shield ...) under drops & floating texts
	g.mapManage.RenderEffects(screen, status.Config.CamerOffsetX, status.Config.CamerOffsetY)
	//Draw drop items
	g.mapManage.RenderDropItems(screen, status.Config.CamerOffsetX, status.Config.CamerOffsetY, g.player.X, g.player.Y, mouseX, mouseY)
	//Draw UI
	g.ui.DrawUI(screen, mouseX, mouseY)
	//Draw Debug
	if status.Config.DisPlayDebugInfo {
		re := tools.CaluteDirAtan2(status.Config.PLAYERCENTERX, status.Config.PLAYERCENTERY, int64(mouseX), int64(mouseY))
		ebitenutil.DebugPrint(screen, fmt.Sprintf("FPS %d\nplayer world position %d,%d\nmouse position %d,%d\nDir %v\nCell XY %d,%d",
			int64(ebiten.CurrentFPS()), int64(g.player.X), int64(g.player.Y), g.player.MouseX, g.player.MouseY, tools.CaluteDir(re), mapX, mapY))
	}
}
