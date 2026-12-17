package human

import (
	"fmt"
	"game/skills"
	"game/status"
	"game/tools"
	"math"
)

// footPos 返回玩家脚底世界坐标。
func (p *Player) footPos() (float64, float64) {
	return p.X + footOffsetX, p.Y + footOffsetY
}

// notice 在屏幕顶部弹出一条短提示。
func (p *Player) notice(msg string) {
	if p.map_c != nil {
		p.map_c.ShowToast(msg)
	}
}

// cancelPendingCast 取消等待接近目标后自动释放的技能。
func (p *Player) cancelPendingCast() {
	p.pendingCastSkill = ""
	p.pendingCastTarget = 0
}

// breakSkillAnim 中断技能施法动作（用于右键移动/普攻立即跟手）。
func (p *Player) breakSkillAnim() {
	if p.State == tools.SkILL {
		p.State = tools.IDLE
		p.Counts = 0
	}
}

// skillFailureNotice 根据失败原因给出明确提示。
func (p *Player) skillFailureNotice(sk *skills.Skill, reason string) {
	name := "技能"
	if sk != nil {
		name = sk.Name
	}
	switch reason {
	case "not_learned":
		p.notice("尚未学习该技能：打开背包双击技能书学习")
	case "cooldown":
		sec := 0.0
		if sk != nil {
			sec = float64(skills.Player.Cooldown(sk.ID)) / 60.0
		}
		p.notice(fmt.Sprintf("%s 冷却中（%.1f 秒）", name, sec))
	case "mana":
		p.notice("法力不足：双击背包里的蓝色药水补充法力")
	default:
		p.notice("无法施放技能")
	}
}

// startSkillAnim 让玩家进入技能施法动作并朝向目标。
func (p *Player) startSkillAnim(aimX, aimY float64) {
	fx, fy := p.footPos()
	dir := tools.Dir16FromVector(aimX-fx, aimY-fy)
	p.clearTarget()
	p.attackTarget = 0
	p.pursueID = 0
	p.cancelPendingCast()
	p.FlagCanAction = false
	p.Counts = 0
	p.swingHit = true
	p.State = tools.SkILL
	p.Direction = dir
	p.OldDirection = dir
	if p.music != nil {
		p.music.PlayMusic("File00002184.wav", tools.MUSICWAV)
	}
}

// tryCastSelected 左键 / F1：释放当前选中的魔法技能。
// 单体技能点击怪物；若超出施法距离会自动走近，进入范围后自动施放。
// 指向地面的技能（火球、陨石、闪现）朝鼠标位置释放并限制在最大射程内。
func (p *Player) tryCastSelected() {
	sk := skills.Player.Selected()
	if sk == nil {
		p.notice("尚未学习魔法：打开背包双击技能书学习（初始背包里有雷电术技能书）")
		return
	}
	if ok, reason := skills.Player.CanCast(sk.ID); !ok {
		p.skillFailureNotice(sk, reason)
		return
	}
	if sk.ID == "holylight" && status.Config.PlayerHP >= status.Config.PlayerMaxHP {
		p.notice("生命已满，无需治疗")
		return
	}

	fx, fy := p.footPos()
	aimX, aimY := p.aimWorld()
	targetID := 0
	if p.map_c != nil {
		targetID = p.map_c.TargetMonsterAt(aimX, aimY)
	}

	switch sk.Target {
	case skills.TargetMonster:
		if targetID == 0 {
			p.notice("请左键点击怪物释放「" + sk.Name + "」")
			return
		}
		if p.map_c == nil {
			return
		}
		_, _, tx, ty, ok := p.map_c.MonsterPos(targetID)
		if !ok {
			return
		}
		if math.Hypot(tx-fx, ty-fy) > sk.Range {
			// 距离不够：先自动接近，进入射程后自动释放
			p.attackTarget = 0
			p.pursueID = 0
			p.breakSkillAnim()
			p.pendingCastSkill = sk.ID
			p.pendingCastTarget = targetID
			p.setDestination(tx, ty, false)
			return
		}
		p.castSkillAt(sk, tx, ty, targetID)

	case skills.TargetPoint:
		if targetID != 0 && p.map_c != nil {
			if _, _, tx, ty, ok := p.map_c.MonsterPos(targetID); ok {
				aimX, aimY = tx, ty
			}
		}
		dx, dy := aimX-fx, aimY-fy
		d := math.Hypot(dx, dy)
		if sk.Range > 0 && d > sk.Range {
			aimX = fx + dx/d*sk.Range
			aimY = fy + dy/d*sk.Range
		}
		if sk.ID == "blink" {
			p.castBlink(aimX, aimY)
			return
		}
		p.castSkillAt(sk, aimX, aimY, 0)

	case skills.TargetSelf:
		p.castSkillAt(sk, fx, fy, 0)
	}
}

// castSkillAt 扣蓝、进入冷却、播放施法动作并通知地图生成技能效果。
func (p *Player) castSkillAt(sk *skills.Skill, aimX, aimY float64, targetID int) bool {
	if ok, reason := skills.Player.TrySpend(sk.ID); !ok {
		p.skillFailureNotice(sk, reason)
		return false
	}
	p.startSkillAnim(aimX, aimY)
	if p.map_c != nil {
		p.map_c.CastSkill(sk.ID, p.X, p.Y, aimX, aimY, targetID)
	}
	return true
}

// castBlink 闪现到鼠标方向最近的可通行落点。
func (p *Player) castBlink(aimX, aimY float64) {
	sk := skills.Get("blink")
	if sk == nil {
		return
	}
	if ok, reason := skills.Player.CanCast(sk.ID); !ok {
		p.skillFailureNotice(sk, reason)
		return
	}
	fx, fy := p.footPos()
	dx, dy := aimX-fx, aimY-fy
	d := math.Hypot(dx, dy)
	if d > sk.Range {
		aimX = fx + dx/d*sk.Range
		aimY = fy + dy/d*sk.Range
		d = sk.Range
	}
	if d < 12 {
		p.notice("闪现距离太近")
		return
	}
	gx, gy := tools.GetFloorPositionAt(aimX, aimY)
	tx, ty, ok := p.nearestWalkableCell(gx, gy)
	if !ok {
		p.notice("无法传送到该位置")
		return
	}
	destAX, destAY := cellAnchor(tx, ty)
	destFX, destFY := destAX+footOffsetX, destAY+footOffsetY
	if math.Hypot(destFX-fx, destFY-fy) > sk.Range+60 {
		p.notice("闪现落点太远")
		return
	}
	oldX, oldY := p.X, p.Y
	if ok, reason := skills.Player.TrySpend(sk.ID); !ok {
		p.skillFailureNotice(sk, reason)
		return
	}
	p.startSkillAnim(aimX, aimY)
	// 先按原位置通知地图生成离开/到达特效，再更新玩家坐标
	if p.map_c != nil {
		p.map_c.CastSkill(sk.ID, oldX, oldY, destFX, destFY, 0)
	}
	p.X, p.Y = destAX, destAY
	status.Config.CamerOffsetX = -p.X + float64(status.Config.PLAYERCENTERX)
	status.Config.CamerOffsetY = -p.Y + float64(status.Config.PLAYERCENTERY)
}

// updatePendingCast 在走向目标途中检查是否已进入技能射程，到了就自动施放。
func (p *Player) updatePendingCast() {
	sk := skills.Get(p.pendingCastSkill)
	if sk == nil || p.map_c == nil {
		p.cancelPendingCast()
		return
	}
	tid := p.pendingCastTarget
	_, _, tx, ty, ok := p.map_c.MonsterPos(tid)
	if !ok {
		p.cancelPendingCast()
		return
	}
	fx, fy := p.footPos()
	if math.Hypot(tx-fx, ty-fy) <= sk.Range {
		p.cancelPendingCast()
		p.breakSkillAnim()
		p.castSkillAt(sk, tx, ty, tid)
		return
	}
	// 目标移动导致路径走完仍未进入射程：重新规划接近路线
	if !p.hasTarget {
		p.setDestination(tx, ty, false)
	}
}
