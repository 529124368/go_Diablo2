package npc

import (
	"embed"
	"game/baseClass"
	"game/status"
	"game/tools"
	"math"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
)

type AIEndPoint struct {
	X, Y float64
	Dir  uint8
}

type NpcAI struct {
	baseClass.PlayerBase                     //继承
	PlayerName                        string //玩家名字
	AIWait, AICount, AIf, AIPathCount int
	AIpath                            []AIEndPoint
	speed                             float64
	moving                            bool
	target                            AIEndPoint
}

// 创建NPC
func NewPlayerAI(x, y float64, state, dir uint8, images *embed.FS) *NpcAI {
	play := &NpcAI{
		PlayerName: "",
		AIWait:     0,
		AICount:    0,
		AIf:        0,
		speed:      50,
	}
	play.X = x //地图坐标X
	play.Y = y //地图坐标Y
	play.State = state
	play.Direction = dir
	play.OldDirection = dir
	play.Asset = images
	play.OpS = &ebiten.DrawImageOptions{}
	play.Op = &ebiten.DrawImageOptions{}
	return play
}

// Update 固定 60TPS 更新 NPC 的巡逻移动与动画（不再依赖渲染帧率）。
func (p *NpcAI) Update() {
	if len(p.AIpath) == 0 {
		if p.State != tools.IDLE {
			p.State = tools.IDLE
			p.Counts = 0
		}
		p.ChangeFrame()
		p.PlayerBase.Render()
		return
	}
	if p.moving {
		dx := p.target.X - p.X
		dy := p.target.Y - p.Y
		dist := math.Hypot(dx, dy)
		step := p.speed / 60.0
		if dist <= step {
			// 精确落到路径点，避免目标附近来回抖动
			p.X = p.target.X
			p.Y = p.target.Y
			p.moving = false
			p.AICount = 0
			p.State = tools.IDLE
			p.Counts = 0
		} else {
			p.X += dx / dist * step
			p.Y += dy / dist * step
			// NPC 素材只有 8 个朝向，按实际移动方向实时更新，避免走得和朝向不一致
			p.Direction = tools.Dir8FromVector(dx, dy)
			if p.State != tools.Walk {
				p.State = tools.Walk
				p.Counts = 0
			}
		}
	} else {
		p.AICount++
		if p.AICount > p.AIWait {
			p.AICount = 0
			p.target = p.AIpath[p.AIf]
			p.AIf++
			if p.AIf >= len(p.AIpath) {
				p.AIf = 0
			}
			p.moving = true
		}
	}
	p.ChangeFrame()
	p.PlayerBase.Render()
}

// 渲染NPC（只绘制，逻辑与帧推进已移至 Update）
func (p *NpcAI) Render(screen *ebiten.Image) {
	anim := "_stand_"
	if p.State == tools.Walk {
		anim = "_walk_"
	}
	dir := p.Direction
	if dir > 7 {
		dir = 7
	}
	counts := p.Counts
	frameNums := p.FrameNums
	if frameNums <= 0 {
		frameNums = 8
	}
	if counts >= frameNums {
		counts = counts % frameNums
	}
	name := strconv.Itoa(int(dir)) + anim + strconv.Itoa(counts)
	img, x, y := p.GetAnimator("man", name, 1)
	if img == nil {
		img, x, y = p.GetAnimator("man", strconv.Itoa(int(dir))+"_stand_0", 1)
		if img == nil {
			return
		}
	}
	// 使用浮点坐标绘制，消除每帧取整造成的 1px 抖动
	baseX := p.X + status.Config.CamerOffsetX
	baseY := p.Y + status.Config.CamerOffsetY
	//Draw Shadow
	p.OpS.GeoM.Reset()
	p.OpS.Filter = ebiten.FilterLinear
	p.OpS.GeoM.Rotate(-0.5)
	p.OpS.GeoM.Scale(1, 0.5)
	p.OpS.ColorM.Scale(0, 0, 0, 1)
	p.OpS.GeoM.Translate(baseX+float64(x)-32-25, baseY+float64(y)+35-30)
	screen.DrawImage(img, p.OpS)
	//Draw Player
	p.Op.GeoM.Reset()
	p.Op.GeoM.Translate(baseX+float64(x)-25, baseY+float64(y)-30)
	p.Op.Filter = ebiten.FilterLinear
	screen.DrawImage(img, p.Op)
}

//设置AI路径
/**
** @params path  AI 移动的路径点
** @params speed 每个路径点停留的帧数（60TPS）
**/
func (p *NpcAI) SetAIPath(path []AIEndPoint, speed int) {
	// 拷贝路径，避免外部切片被修改影响 AI
	p.AIpath = append(p.AIpath[:0], path...)
	p.AIPathCount = len(p.AIpath)
	p.AIf = 0
	p.AIWait = speed
	// 开局先走起来，不在起点干等
	p.AICount = speed
	p.moving = false
	if p.AIPathCount == 0 {
		p.AIWait = 0
		p.AICount = 0
	}
}

// 改变帧数
func (p *NpcAI) ChangeFrame() {
	if p.State == tools.IDLE {
		p.FrameNums = 8
		p.FrameSpeed = 6
	} else {
		p.FrameNums = 8
		p.FrameSpeed = 4
	}
}
