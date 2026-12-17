package monster

import (
	"embed"
	"game/baseClass"
	"game/status"
	"game/tools"
	"image/color"
	"math"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
)

// 脚底逻辑点相对锚点的偏移基准（按 Scale 缩放）。
// 与精灵实际绘制位置对齐：站立帧脚底约在锚点下方 32px、略偏左 1.5px，
// 这样怪物追击/攻击距离、玩家点击命中与画面看到的位置一致。
const (
	footBaseOffX = -1.5
	footBaseOffY = 32.0
)

// FootOffset 返回指定缩放比例下脚底相对锚点的偏移。
func FootOffset(scale float64) (float64, float64) {
	if scale <= 0 {
		scale = 1
	}
	return footBaseOffX * scale, footBaseOffY * scale
}

const (
	attackTotalTicks = 20 // 攻击动画总时长（10 帧 × FrameSpeed 2）
	attackStrikeTick = 10 // 动画进行到一半时结算伤害
	deadFadeTicks    = 36 // 死亡后淡出时长
)

var barWhite *ebiten.Image

func init() {
	barWhite = ebiten.NewImage(1, 1)
	barWhite.Fill(color.White)
}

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

	// ---------- 战斗属性 ----------
	MaxHP, HP           int     // 生命值
	Damage              int     // 单次攻击伤害
	AggroRange          float64 // 进入战斗的距离
	AttackRange         float64 // 近战攻击距离
	AttackInterval      int     // 两次攻击之间的最小间隔（tick）
	Scale               float64 // 绘制缩放（红色小鬼比玩家矮小）
	TintR, TintG, TintB float64 // 颜色染色（红色小鬼偏红）

	homeX, homeY      float64 // 出生点锚点（死亡后在此坐标重生）
	id                int     // 怪物唯一编号（供玩家锁定目标）
	dead              bool    // 是否已死亡
	deadTicks         int     // 死亡后经过的 tick（用于淡出与移除）
	hitFlash          int     // 受击闪白剩余 tick
	aggro             bool    // 是否已进入战斗
	attackTicks       int     // 攻击动画剩余 tick
	attackCd          int     // 攻击冷却剩余 tick
	attackStruck      bool    // 本次攻击是否已结算伤害
	aggroDropRangeMul float64 // 脱战距离 = AggroRange * 该系数
	slowTicks         int     // 减速剩余 tick（冰霜新星等技能）
	slowMul           float64 // 减速后的速度倍率
}

// 创建Monster
func NewMonsterAI(x, y float64, state, dir uint8, images *embed.FS) *MonsterAI {
	monster := &MonsterAI{
		MonsterrName:      "",
		AIWait:            0,
		AICount:           0,
		AIf:               0,
		speed:             tools.SPEED,
		Scale:             1,
		TintR:             1,
		TintG:             1,
		TintB:             1,
		homeX:             x,
		homeY:             y,
		aggroDropRangeMul: 3.0,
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

// SetupRedImp 把当前怪物配置为“红色小鬼”：体型偏小、整体染红、具备近战能力。
func (p *MonsterAI) SetupRedImp() {
	p.MonsterrName = "红色小鬼"
	p.MaxHP, p.HP = 64, 64
	p.Damage = 9
	p.speed = 105
	p.AggroRange = 150
	p.AttackRange = 60
	p.AttackInterval = 78
	p.Scale = 0.85
	p.TintR, p.TintG, p.TintB = 1.0, 0.38, 0.32
	p.aggroDropRangeMul = 3.2
	p.homeX, p.homeY = p.X, p.Y
	p.dead = false
	p.deadTicks = 0
	p.hitFlash = 0
	p.aggro = false
	p.attackTicks = 0
	p.attackCd = 0
	p.attackStruck = false
	p.slowTicks = 0
	p.slowMul = 1
	p.Counts = 0
	p.State = tools.IDLE
	p.Direction = 4
	p.OldDirection = 4
}

// FootX / FootY 返回怪物脚底世界坐标（用于战斗距离判定与掉落物落点）。
func (p *MonsterAI) FootX() float64 {
	ox, _ := FootOffset(p.Scale)
	return p.X + ox
}
func (p *MonsterAI) FootY() float64 {
	_, oy := FootOffset(p.Scale)
	return p.Y + oy
}
func (p *MonsterAI) Foot() (float64, float64) {
	return p.FootX(), p.FootY()
}

// ID 返回怪物唯一编号（0 表示尚未分配）。
func (p *MonsterAI) ID() int { return p.id }

// SetID 设置怪物唯一编号（由地图管理统一分配）。
func (p *MonsterAI) SetID(id int) { p.id = id }

// HitTest 判断世界坐标 (wx,wy) 是否点在该怪物身体上（按当前绘制位置与缩放估算）。
// 判定框比精灵主体略大，鼠标点在怪物身上或边缘都能选中，解决“点怪打不中”的问题。
func (p *MonsterAI) HitTest(wx, wy float64) bool {
	if p.dead {
		return false
	}
	s := p.Scale
	if s <= 0 {
		s = 1
	}
	hw := 26 * s
	if hw < 20 {
		hw = 20
	}
	top := p.Y - 40*s
	bot := p.Y + 36*s
	return wx >= p.X-hw && wx <= p.X+hw && wy >= top && wy <= bot
}

// Home 返回出生点锚点。
func (p *MonsterAI) Home() (float64, float64) { return p.homeX, p.homeY }

// IsDead 返回怪物是否已死亡。
func (p *MonsterAI) IsDead() bool { return p.dead }

// Removable 返回死亡淡出是否结束（可以从场景中移除）。
func (p *MonsterAI) Removable() bool { return p.dead && p.deadTicks >= deadFadeTicks }

// Aggro 返回怪物是否处于战斗状态。
func (p *MonsterAI) Aggro() bool { return p.aggro && !p.dead }

// ApplySlow 对怪物施加持续减速效果（取更强的减速倍率，并刷新持续时间）。
func (p *MonsterAI) ApplySlow(ticks int, mul float64) {
	if p.dead || ticks <= 0 {
		return
	}
	if mul <= 0 || mul > 1 {
		mul = 0.5
	}
	if p.slowTicks <= 0 || mul < p.slowMul {
		p.slowMul = mul
	}
	p.slowTicks = ticks
}

// currentSpeed 返回当前移动速度（考虑减速效果）。
func (p *MonsterAI) currentSpeed() float64 {
	spd := p.speed
	if spd <= 0 {
		spd = 100
	}
	if p.slowTicks > 0 && p.slowMul > 0 && p.slowMul < 1 {
		spd *= p.slowMul
	}
	return spd
}

// TakeDamage 对怪物造成伤害，返回本次伤害是否将其击杀。
func (p *MonsterAI) TakeDamage(dmg int) bool {
	if p.dead {
		return false
	}
	if dmg < 1 {
		dmg = 1
	}
	p.HP -= dmg
	p.hitFlash = 8
	p.aggro = true
	if p.HP <= 0 {
		p.HP = 0
		p.dead = true
		p.deadTicks = 0
		p.State = tools.IDLE
		p.Counts = 0
		p.FrameNums = 20
		p.FrameSpeed = 5
		p.moving = false
		p.attackTicks = 0
		p.attackStruck = true
		return true
	}
	return false
}

// Update 固定 60TPS 更新怪物：战斗（追击/攻击/受击/死亡淡出）与巡逻。
// playerFootX/Y 为玩家脚底世界坐标；canStand 判断某个脚底坐标 (fx,fy) 是否可站立。
func (p *MonsterAI) Update(playerFootX, playerFootY float64, playerDead bool, canStand func(fx, fy float64) bool, hitPlayer func(dmg int)) {
	if p.dead {
		p.deadTicks++
		return
	}
	if p.hitFlash > 0 {
		p.hitFlash--
	}
	if p.attackCd > 0 {
		p.attackCd--
	}
	if p.slowTicks > 0 {
		p.slowTicks--
		if p.slowTicks == 0 {
			p.slowMul = 1
		}
	}

	dx := playerFootX - p.FootX()
	dy := playerFootY - p.FootY()
	dist := math.Hypot(dx, dy)

	if playerDead {
		p.aggro = false
		p.attackTicks = 0
	} else {
		if dist <= p.AggroRange {
			p.aggro = true
		} else if p.aggro && dist > p.AggroRange*p.aggroDropRangeMul && p.attackTicks == 0 {
			// 玩家跑远后脱战，回到出生点巡逻
			p.aggro = false
		}
	}

	if p.aggro && !playerDead {
		p.updateCombat(dx, dy, dist, canStand, hitPlayer)
	} else {
		p.updatePatrol(canStand)
	}
	p.ChangeFrame()
	p.PlayerBase.Render()
}

// updateCombat 追击并攻击玩家。
func (p *MonsterAI) updateCombat(dx, dy, dist float64, canStand func(fx, fy float64) bool, hitPlayer func(dmg int)) {
	p.moving = false
	dir := tools.Dir8FromVector(dx, dy)

	// 攻击动画进行中：保持朝向，动画播完（由 PlayerBase.Render 切回 IDLE）前不移动、不打断
	if p.State == tools.ATTACK {
		p.Direction = dir
		p.OldDirection = dir
		if p.attackTicks > 0 {
			p.attackTicks--
			if !p.attackStruck && p.attackTicks <= attackTotalTicks-attackStrikeTick {
				p.attackStruck = true
				if dist <= p.AttackRange+18 && hitPlayer != nil {
					hitPlayer(p.Damage)
				}
			}
		}
		return
	}
	p.attackTicks = 0

	// 进入攻击距离：冷却好了就挥砍，否则面向玩家待机
	if dist <= p.AttackRange {
		p.Direction = dir
		p.OldDirection = dir
		if p.attackCd <= 0 {
			p.State = tools.ATTACK
			p.Counts = 0
			p.FrameNums = 10
			p.FrameSpeed = 2
			p.attackTicks = attackTotalTicks
			p.attackStruck = false
			p.attackCd = p.AttackInterval
		} else if p.State != tools.IDLE {
			p.State = tools.IDLE
			p.Counts = 0
		}
		return
	}

	// 追击：朝玩家脚底方向移动，X/Y 轴分离检测，贴墙时仍可沿另一轴滑动
	if dist <= 1e-6 {
		return
	}
	spd := p.currentSpeed()
	step := spd / 60.0
	vx := dx / dist * step
	vy := dy / dist * step
	fx, fy := p.FootX(), p.FootY()
	moved := false
	if canStand == nil || canStand(fx+vx, fy) {
		p.X += vx
		moved = true
	}
	if canStand == nil || canStand(p.FootX(), fy+vy) {
		p.Y += vy
		moved = true
	}
	if moved {
		p.Direction = dir
		p.OldDirection = dir
		if p.State != tools.Walk {
			p.State = tools.Walk
			p.Counts = 0
		}
	} else if p.State != tools.IDLE {
		// 被障碍完全挡住时先停下，避免抖动
		p.State = tools.IDLE
		p.Counts = 0
	}
}

// updatePatrol 非战斗状态：沿预设路径点巡逻（没有路径则原地待机）。
func (p *MonsterAI) updatePatrol(canStand func(fx, fy float64) bool) {
	if len(p.AIpath) == 0 {
		if p.State != tools.IDLE {
			p.State = tools.IDLE
			p.Counts = 0
		}
		return
	}
	if p.moving {
		dx := p.target.X - p.X
		dy := p.target.Y - p.Y
		dist := math.Hypot(dx, dy)
		spd := p.currentSpeed()
		step := spd / 60.0
		if dist <= step {
			p.X = p.target.X
			p.Y = p.target.Y
			p.moving = false
			p.AICount = 0
			p.State = tools.IDLE
			p.Counts = 0
		} else {
			vx := dx / dist * step
			vy := dy / dist * step
			fx, fy := p.FootX(), p.FootY()
			moved := false
			if canStand == nil || canStand(fx+vx, fy) {
				p.X += vx
				moved = true
			}
			if canStand == nil || canStand(p.FootX(), fy+vy) {
				p.Y += vy
				moved = true
			}
			if moved {
				p.Direction = tools.Dir8FromVector(dx, dy)
				if p.State != tools.Walk {
					p.State = tools.Walk
					p.Counts = 0
				}
			} else {
				// 被挡住：放弃这个路径点
				p.moving = false
				p.AICount = 0
				p.State = tools.IDLE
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
}

// 渲染怪物（只绘制）
func (p *MonsterAI) Render(screen *ebiten.Image) {
	anim := "_stand_"
	if !p.dead {
		switch p.State {
		case tools.Walk:
			anim = "_walk_"
		case tools.ATTACK:
			anim = "_attack_"
		}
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
	if counts >= frameNums || counts < 0 {
		counts = ((counts % frameNums) + frameNums) % frameNums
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
	scale := p.Scale
	if scale <= 0 {
		scale = 1
	}

	// 死亡淡出与下沉
	alpha := 1.0
	yOff := 0.0
	if p.dead {
		t := float64(p.deadTicks) / float64(deadFadeTicks)
		if t > 1 {
			t = 1
		}
		alpha = 1 - t
		yOff = t * 16
	}

	// 阴影
	p.OpS.GeoM.Reset()
	p.OpS.ColorM.Reset()
	p.OpS.Filter = ebiten.FilterLinear
	p.OpS.GeoM.Rotate(-0.5)
	p.OpS.GeoM.Scale(scale, 0.5*scale)
	p.OpS.ColorM.Scale(0, 0, 0, alpha*0.9)
	p.OpS.GeoM.Translate(baseX+float64(x)*scale-30*scale-25, baseY+float64(y)*scale+35*scale-30+yOff)
	screen.DrawImage(img, p.OpS)

	// 怪物本体（染色 + 受击闪白 + 死亡淡出）
	p.Op.GeoM.Reset()
	p.Op.ColorM.Reset()
	p.Op.Filter = ebiten.FilterLinear
	tr, tg, tb := p.TintR, p.TintG, p.TintB
	if tr == 0 && tg == 0 && tb == 0 {
		tr, tg, tb = 1, 1, 1
	}
	p.Op.ColorM.Scale(tr, tg, tb, 1)
	if p.hitFlash > 0 && !p.dead {
		p.Op.ColorM.Translate(0.55, 0.45, 0.4, 0)
	}
	if alpha < 1 {
		p.Op.ColorM.Scale(1, 1, 1, alpha)
	}
	p.Op.GeoM.Scale(scale, scale)
	p.Op.GeoM.Translate(baseX+float64(x)*scale-25*scale, baseY+float64(y)*scale-30*scale+yOff)
	screen.DrawImage(img, p.Op)

	// 血条：进入战斗或受伤后显示
	if !p.dead && p.MaxHP > 0 && (p.aggro || p.HP < p.MaxHP) {
		p.drawHPBar(screen, baseX+float64(x)*scale-25*scale, baseY+float64(y)*scale-30*scale)
	}
}

// drawHPBar 在怪物头顶绘制血条（参数为精灵绘制左上角屏幕坐标）。
func (p *MonsterAI) drawHPBar(screen *ebiten.Image, sx, sy float64) {
	scale := p.Scale
	if scale <= 0 {
		scale = 1
	}
	w := 42 * scale
	if w < 28 {
		w = 28
	}
	h := 4.0
	bx := sx + 25*scale - w/2
	by := sy - 9
	// 底框
	barRect(screen, bx-1, by-1, w+2, h+2, 0.05, 0.04, 0.04, 0.85)
	barRect(screen, bx, by, w, h, 0.22, 0.05, 0.05, 0.9)
	ratio := float64(p.HP) / float64(p.MaxHP)
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	if ratio > 0 {
		barRect(screen, bx, by, w*ratio, h, 0.86, 0.16, 0.12, 0.95)
	}
}

// barRect 使用 1x1 白色像素绘制半透明矩形。
func barRect(screen *ebiten.Image, x, y, w, h, r, g, b, a float64) {
	if w <= 0 || h <= 0 || barWhite == nil {
		return
	}
	op := ebiten.DrawImageOptions{}
	op.ColorM.Scale(r, g, b, a)
	op.GeoM.Scale(w, h)
	op.GeoM.Translate(x, y)
	screen.DrawImage(barWhite, &op)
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
