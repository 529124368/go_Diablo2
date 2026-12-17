package monster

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

type MonsterAI struct {
	baseClass.PlayerBase                     //继承
	MonsterrName                      string //怪物名字
	AIWait, AICount, AIf, AIPathCount int
	AIpath                            []AIEndPoint
	speed                             float64
	moving                            bool
	target                            AIEndPoint
}

// 创建Monster
func NewMonsterAI(x, y float64, state, dir uint8, images *embed.FS) *MonsterAI {
	monster := &MonsterAI{
		MonsterrName: "",
		AIWait:       0,
		AICount:      0,
		AIf:          0,
		speed:        tools.SPEED,
	}
	monster.X = x //地图坐标X
	monster.Y = y //地图坐标Y
	monster.State = state
	monster.Direction = dir
	monster.OldDirection = dir
	monster.Asset = images
	monster.OpS = &ebiten.DrawImageOptions{}
	monster.Op = &ebiten.DrawImageOptions{}
	return monster
}

// Update 固定 60TPS 更新怪物移动与动画。
func (p *MonsterAI) Update() {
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
			p.X = p.target.X
			p.Y = p.target.Y
			p.moving = false
			p.AICount = 0
			p.State = tools.IDLE
			p.Counts = 0
		} else {
			p.X += dx / dist * step
			p.Y += dy / dist * step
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

// 渲染怪物（只绘制）
func (p *MonsterAI) Render(screen *ebiten.Image) {
	anim := "_stand_"
	switch p.State {
	case tools.Walk:
		anim = "_walk_"
	case tools.ATTACK:
		anim = "_attack_"
	}
	dir := p.Direction
	if dir > 7 {
		dir = 7
	}
	counts := p.Counts
	frameNums := p.FrameNums
	if frameNums <= 0 {
		frameNums = 20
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
	baseX := p.X + status.Config.CamerOffsetX
	baseY := p.Y + status.Config.CamerOffsetY
	//Draw Shadow
	p.OpS.GeoM.Reset()
	p.OpS.Filter = ebiten.FilterLinear
	p.OpS.GeoM.Rotate(-0.5)
	p.OpS.GeoM.Scale(1, 0.5)
	p.OpS.ColorM.Scale(0, 0, 0, 1)
	p.OpS.GeoM.Translate(baseX+float64(x)-30-25, baseY+float64(y)+35-30)
	screen.DrawImage(img, p.OpS)
	//Draw Monster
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
func (p *MonsterAI) SetAIPath(path []AIEndPoint, speed int) {
	p.AIpath = append(p.AIpath[:0], path...)
	p.AIPathCount = len(p.AIpath)
	p.AIf = 0
	p.AIWait = speed
	p.AICount = speed
	p.moving = false
	if p.AIPathCount == 0 {
		p.AIWait = 0
		p.AICount = 0
	}
}

// 改变帧数（stand 20 帧、walk 10 帧、attack 10 帧，与 FC 素材一致）
func (p *MonsterAI) ChangeFrame() {
	switch p.State {
	case tools.IDLE:
		p.FrameNums = 20
		p.FrameSpeed = 5
	case tools.ATTACK:
		p.FrameNums = 10
		p.FrameSpeed = 2
	default:
		p.FrameNums = 10
		p.FrameSpeed = 3
	}
}
