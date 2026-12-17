package human

import (
	"embed"
	"game/baseClass"
	"game/controller"
	"game/engine/ws"
	"game/interfaces"
	"game/layout"
	"game/status"
	"game/tools"
	"math"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
)

const (
	OFFSETX int = -30
	OFFSETY int = -50

	// 玩家出生点（进入游戏 / 阵亡后复活）
	playerSpawnX     = 5280.0
	playerSpawnY     = 1880.0
	reviveDelayTicks = 180 // 阵亡后 3 秒复活

	// 玩家脚底到怪物脚底的近战出手距离（小于该值自动挥砍）
	meleeReach = 108.0
)

type Player struct {
	baseClass.PlayerBase                           //继承
	PlayerName           string                    //玩家名字
	MouseX, MouseY       int                       //鼠标X坐标 鼠标Y坐标
	SkillName            string                    //技能名称
	map_c                interfaces.MapInterface   //地图
	uiContr              *layout.UI                //UI
	music                interfaces.MusicInterface //音乐
	WsCon                *ws.WsNetManage           //net
	imgOffset            [4]tools.OffsetXY         //动作图片偏移

	// 移动与寻路状态
	path         []waypoint
	pathIdx      int
	destX, destY float64
	hasTarget    bool
	directMode   bool
	lastMouseX   int
	lastMouseY   int
	stuckTicks   int
	replanTries  int

	// 战斗：每次挥砍/技能只结算一次伤害
	swingHit bool
	// 战斗：右键点中的怪物目标 ID（0 表示无锁定目标）
	attackTarget int
	// 战斗：当前正在追击的目标 ID（避免每帧重复寻路）
	pursueID int
	// 技能：等待接近目标后自动释放的单体技能
	pendingCastSkill  string
	pendingCastTarget int
}

// 创建玩家
func NewPlayer(x, y float64, state, dir uint8, mx, my int, images *embed.FS, m interfaces.MapInterface, con *ws.WsNetManage, ui *layout.UI, ms interfaces.MusicInterface) *Player {
	play := &Player{
		PlayerName: "",
		MouseX:     mx,
		MouseY:     my,
		SkillName:  "", //技能名字
		map_c:      m,
		WsCon:      con,
		uiContr:    ui,
		music:      ms,
		path:       make([]waypoint, 0, 16),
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

// 加載玩家素材
func (p *Player) LoadImages(name, path string, num uint8) {
	p.PlayerBase.LoadImages(name, path, num)
	p.imgOffset = tools.GetOffetByAction(name)
}

// 停止玩家
func (p *Player) StopMove() {
	p.clearTarget()
	p.attackTarget = 0
	p.pursueID = 0
	p.pendingCastSkill = ""
	p.pendingCastTarget = 0
	p.FlagCanAction = false
}

// aimWorld 返回鼠标指针对应的世界坐标（用于瞄准 / 选择怪物）。
func (p *Player) aimWorld() (float64, float64) {
	return p.X + float64(p.MouseX) - float64(status.Config.PLAYERCENTERX),
		p.Y + float64(p.MouseY) - float64(status.Config.PLAYERCENTERY)
}

// beginAttack 进入普通攻击状态（同一套挥砍动画只结算一次伤害）。
func (p *Player) beginAttack(dir uint8) {
	if p.State != tools.ATTACK {
		p.Counts = 0
		p.swingHit = false
	}
	p.State = tools.ATTACK
	p.Direction = dir
	p.OldDirection = dir
}

// updateTargetCombat 锁定怪物后的自动战斗：距离够就自动出招，不够就自动寻路追击。
// targetX,targetY 为怪物锚点，footX,footY 为怪物脚底世界坐标。
func (p *Player) updateTargetCombat(targetX, targetY, footX, footY float64) {
	myFootX := p.X + footOffsetX
	myFootY := p.Y + footOffsetY
	dist := math.Hypot(footX-myFootX, footY-myFootY)

	// 朝向怪物（16 向）
	dirTo := tools.Dir16FromVector(targetX-p.X, targetY-p.Y)
	if dist <= meleeReach {
		// 进入攻击距离：停下并自动挥砍（每次动画结束后会自动再次进入攻击，直到怪物死亡）
		p.clearTarget()
		p.beginAttack(dirTo)
		return
	}
	// 正在出招时先播完动画，再继续追击
	if p.State == tools.ATTACK || p.State == tools.SkILL {
		return
	}
	// 追不上或目标换了：重新规划寻路到怪物脚下
	if p.pursueID != p.attackTarget || !p.hasTarget {
		p.pursueID = p.attackTarget
		p.setDestination(targetX, targetY, false)
	}
}

// 角色控制（每固定帧由引擎 Update 调用）
// 操作方式：右键点击怪物=普通攻击（自动追击连续挥砍），右键点地面=移动；
// 左键（或 F1）=释放当前选中的魔法技能（消耗法力）。
func (p *Player) PlayerContr(nextX, nextY int, dir uint8, count *int) {
	if status.Config.PlayerHurtFlash > 0 {
		status.Config.PlayerHurtFlash--
	}
	// 阵亡状态：无法行动，倒计时结束后在城镇出生点满血复活
	if status.Config.PlayerDead {
		p.StopMove()
		if p.State != tools.IDLE {
			p.State = tools.IDLE
			p.Counts = 0
		}
		p.swingHit = true
		if status.Config.ReviveTicks > 0 {
			status.Config.ReviveTicks--
			if status.Config.ReviveTicks <= 0 {
				p.revive()
			}
		}
		p.ChangeFrame()
		p.PlayerBase.Render()
		return
	}

	uiOver := p.uiContr != nil && p.uiContr.IsPointerOverUI(p.MouseX, p.MouseY)

	// 移动输入：拿起物品或本帧点击被 UI/拾取消耗时不响应
	if status.Config.IsTakeItem {
		p.StopMove()
	} else if status.Config.IsMobile {
		if status.Config.IsTakeJoyStick {
			tx := p.X + float64(nextX) - float64(status.Config.PLAYERCENTERX)
			ty := p.Y + float64(nextY) - float64(status.Config.PLAYERCENTERY)
			if tx != p.X || ty != p.Y {
				p.attackTarget = 0
				p.pursueID = 0
				p.cancelPendingCast()
				p.setDirectTarget(tx, ty)
			}
		}
	}

	// 待施放技能：自动接近目标，进入射程后自动释放
	if !status.Config.IsTakeItem && !status.Config.IsMobile && p.pendingCastSkill != "" {
		p.updatePendingCast()
	}

	// 右键：点怪物普通攻击；点地面移动（按住拖动可持续改变目的地）
	if controller.MouseRightPress() && !status.Config.IsTakeItem && !status.Config.ClickHandled && !uiOver {
		if controller.MouseOnceRightPress() && p.map_c != nil {
			ax, ay := p.aimWorld()
			p.cancelPendingCast()
			if tid := p.map_c.TargetMonsterAt(ax, ay); tid != 0 {
				// 右键点中怪物：锁定目标，自动追击并连续挥砍
				p.attackTarget = tid
				p.pursueID = 0
				p.breakSkillAnim()
			} else {
				// 右键点空地：取消锁定并走向该点
				p.attackTarget = 0
				p.pursueID = 0
				p.clearTarget()
				p.breakSkillAnim()
				p.setDestination(ax, ay, false)
			}
		} else if p.attackTarget == 0 && p.hasTarget {
			mouseMoved := p.MouseX != p.lastMouseX || p.MouseY != p.lastMouseY
			if mouseMoved {
				ax, ay := p.aimWorld()
				if math.Abs(ax-p.destX) > 3 || math.Abs(ay-p.destY) > 3 {
					p.setDestination(ax, ay, false)
				}
			}
		}
	}

	// 左键：释放当前选中的魔法技能
	if !status.Config.IsMobile && controller.MouseOnceLeftPress() && !status.Config.IsTakeItem && !status.Config.ClickHandled && !uiOver {
		p.tryCastSelected()
	}
	// F1：键盘施放当前魔法技能
	if !status.Config.IsMobile && controller.PressF1Once() && !status.Config.IsTakeItem && !uiOver {
		p.tryCastSelected()
	}
	p.lastMouseX, p.lastMouseY = p.MouseX, p.MouseY

	// 锁定目标后的普通攻击（追击 → 进入近战距离自动挥砍，直到目标死亡/新指令）
	if p.attackTarget != 0 && p.map_c != nil {
		if tx, ty, fx, fy, ok := p.map_c.MonsterPos(p.attackTarget); ok {
			p.updateTargetCombat(tx, ty, fx, fy)
		} else {
			// 目标已死亡或不存在：解除锁定
			p.attackTarget = 0
			p.pursueID = 0
		}
	}

	// 移动与碰撞
	p.PlayerMove(count)
	// 帧动画推进放在固定 60TPS 的 Update 中，避免随显示器刷新率忽快忽慢
	p.ChangeFrame()
	p.PlayerBase.Render()

	// 普通攻击判定：挥砍到第 3 帧时结算一次伤害
	if p.map_c != nil && p.State == tools.ATTACK && !p.swingHit && p.Counts >= 3 {
		p.swingHit = true
		p.attackSettle(false)
	}
}

// attackSettle 把本次挥砍/技能的伤害结算交给地图上的怪物管理。
// 普通攻击：锁定目标时直接朝目标脚底方向结算（确保点中怪物就能砍中）；
// 未锁定目标时以鼠标世界坐标作为瞄准方向（正面扇形）；技能为环绕自身的范围攻击。
func (p *Player) attackSettle(skill bool) {
	aimX, aimY := p.aimWorld()
	if p.attackTarget != 0 && p.map_c != nil {
		if _, _, fx, fy, ok := p.map_c.MonsterPos(p.attackTarget); ok {
			aimX, aimY = fx, fy
		}
	}
	p.map_c.PlayerAttack(p.X, p.Y, aimX, aimY, skill)
}

// revive 在城镇出生点复活并恢复满血。
func (p *Player) revive() {
	p.X, p.Y = playerSpawnX, playerSpawnY
	p.Direction = 0
	p.OldDirection = 0
	p.State = tools.IDLE
	p.Counts = 0
	p.clearTarget()
	status.Config.CamerOffsetX = -p.X + float64(status.Config.PLAYERCENTERX)
	status.Config.CamerOffsetY = -p.Y + float64(status.Config.PLAYERCENTERY)
	status.Config.PlayerHP = status.Config.PlayerMaxHP
	status.Config.PlayerMP = status.Config.PlayerMaxMP
	status.Config.PlayerHurtFlash = 0
	status.Config.PlayerDead = false
	status.Config.ReviveTicks = 0
}

// 渲染角色（只负责绘制，不推进逻辑与帧计数）
func (p *Player) Render(screen *ebiten.Image) {
	var name strings.Builder
	block := 1
	name.WriteString(strconv.Itoa(int(p.Direction)))
	switch p.State {
	case tools.ATTACK:
		status.Config.IsAttack = true
		name.WriteString("_attack_")
	case tools.SkILL:
		status.Config.IsAttack = true
		block = 2
		if p.Counts >= 14 {
			p.Counts = 0
		}
		name.WriteString("_skill_")
	case tools.IDLE:
		status.Config.IsAttack = false
		name.WriteString("_stand_")
	case tools.Walk:
		status.Config.IsAttack = false
		if p.Counts >= 8 {
			p.Counts = 0
		}
		name.WriteString("_run_")
	case tools.RUN:
		status.Config.IsAttack = false
		block = 2
		if p.Counts >= 8 {
			p.Counts = 0
		}
		name.WriteString("_run2_")
	}
	name.WriteString(strconv.Itoa(p.Counts))
	imagess, x, y := p.GetAnimator("man", name.String(), uint8(block))
	if imagess == nil {
		return
	}
	//Idel -> Walk Offset
	if p.State == tools.Walk {
		x += p.imgOffset[0].X
		y += p.imgOffset[0].Y
	}
	//Idel -> RUN Offset
	if p.State == tools.RUN {
		x += p.imgOffset[1].X
		y += p.imgOffset[1].Y
	}
	//Idel -> Walk -> Attack Offset
	if p.State == tools.ATTACK {
		x += p.imgOffset[2].X
		y += p.imgOffset[2].Y
	}
	//Idel -> SKILL-> Offset
	if p.State == tools.SkILL {
		x += p.imgOffset[3].X
		y += p.imgOffset[3].Y
	}
	//Draw Shadow
	p.OpS.GeoM.Reset()
	p.OpS.Filter = ebiten.FilterLinear
	p.OpS.GeoM.Rotate(-0.45)
	p.OpS.GeoM.Scale(1, 0.5)
	p.OpS.ColorM.Scale(0, 0, 0, 1)
	p.OpS.GeoM.Translate(float64(tools.LAYOUTX/2+x+status.Config.ShadowOffsetX+status.Config.UIOFFSETX), float64(tools.LAYOUTY/2+y+status.Config.ShadowOffsetY))
	screen.DrawImage(imagess, p.OpS)
	//Draw Player
	p.Op.GeoM.Reset()
	p.Op.ColorM.Reset()
	p.Op.GeoM.Translate(float64(tools.LAYOUTX/2+OFFSETX+x+status.Config.UIOFFSETX), float64(tools.LAYOUTY/2+OFFSETY+y))
	p.Op.Filter = ebiten.FilterLinear
	if status.Config.PlayerDead {
		// 阵亡：整体压暗
		p.Op.ColorM.Scale(0.45, 0.32, 0.32, 0.9)
	} else if status.Config.PlayerHurtFlash > 0 {
		// 受击：泛红闪烁
		p.Op.ColorM.Scale(1.35, 0.5, 0.5, 1)
	}
	screen.DrawImage(imagess, p.Op)
}
