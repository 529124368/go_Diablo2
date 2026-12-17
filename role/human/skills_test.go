package human

import (
	"game/interfaces"
	"game/skills"
	"game/status"
	"game/tools"
	"math"
	"strings"
	"testing"
)

type castCall struct {
	skillID  string
	px, py   float64
	aimX     float64
	aimY     float64
	targetID int
}

// skillFakeMap 实现 MapInterface 中施法流程会用到的方法，并记录技能释放调用与提示文本。
type skillFakeMap struct {
	interfaces.MapInterface
	targetID    int
	monsterFoot [2]float64
	casts       []castCall
	toasts      []string
}

func (m *skillFakeMap) GetBlock1Aera(x, y int) bool       { return true }
func (m *skillFakeMap) GetBlock1AeraUpdate(x, y int) bool { return true }
func (m *skillFakeMap) TargetMonsterAt(wx, wy float64) int {
	if m.targetID == 0 {
		return 0
	}
	if math.Hypot(wx-m.monsterFoot[0], wy-m.monsterFoot[1]) <= 40 {
		return m.targetID
	}
	return 0
}
func (m *skillFakeMap) MonsterPos(id int) (x, y, footX, footY float64, ok bool) {
	if id == 0 || id != m.targetID {
		return 0, 0, 0, 0, false
	}
	fx, fy := m.monsterFoot[0], m.monsterFoot[1]
	return fx - footOffsetX, fy - footOffsetY, fx, fy, true
}
func (m *skillFakeMap) CastSkill(skillID string, px, py, aimX, aimY float64, targetID int) {
	m.casts = append(m.casts, castCall{skillID: skillID, px: px, py: py, aimX: aimX, aimY: aimY, targetID: targetID})
	// 与 TownE1.CastSkill 一致：魔法盾由地图侧负责开启
	if skillID == "shield" {
		skills.Player.AddShield(skills.ShieldDurationTicks)
	}
}
func (m *skillFakeMap) ShowToast(msg string) { m.toasts = append(m.toasts, msg) }

func (m *skillFakeMap) lastToast() string {
	if len(m.toasts) == 0 {
		return ""
	}
	return m.toasts[len(m.toasts)-1]
}

func newSkillTestPlayer(m *skillFakeMap) *Player {
	status.Config.ReadMapSizeWidth = 60
	status.Config.ReadMapSizeHeight = 40
	status.Config.PLAYERCENTERX = 395
	status.Config.PLAYERCENTERY = 240
	status.Config.PlayerMaxHP, status.Config.PlayerHP = 100, 100
	status.Config.PlayerMaxMP, status.Config.PlayerMP = 100, 100
	status.Config.PlayerDead = false
	status.Config.CamerOffsetX = 0
	status.Config.CamerOffsetY = 0
	skills.Reset()
	p := NewPlayer(1000, 1000, tools.IDLE, 0, 0, 0, nil, m, nil, nil, nil)
	return p
}

// TestLeftClickCastSkill 左键（tryCastSelected）按当前选中技能释放：扣蓝、进入冷却、进入施法动作并通知地图生成特效。
func TestLeftClickCastSkill(t *testing.T) {
	m := &skillFakeMap{}
	p := newSkillTestPlayer(m)

	// 1) 未学习任何技能：给出提示且不消耗
	p.tryCastSelected()
	if len(m.casts) != 0 || !strings.Contains(m.lastToast(), "尚未学习") {
		t.Fatalf("no skill learned: casts=%d toast=%q", len(m.casts), m.lastToast())
	}

	// 2) 雷电术：点中射程内的怪物 → 立即释放并锁定目标
	skills.Player.Learn("lightning")
	m.targetID = 7
	m.monsterFoot = [2]float64{1100, 1030} // 玩家脚底 (997,1030) 右侧 103px
	// 鼠标指向怪物身体：屏幕坐标 = 目标世界坐标 - 玩家锚点 + 屏幕中心
	p.MouseX = int(1100 - p.X + 395)
	p.MouseY = int(1030 - p.Y + 240)
	p.tryCastSelected()
	if len(m.casts) != 1 {
		t.Fatalf("lightning should cast once, got %d casts", len(m.casts))
	}
	c := m.casts[0]
	if c.skillID != "lightning" || c.targetID != 7 || c.aimX != 1100 || c.aimY != 1030 || c.px != p.X || c.py != p.Y {
		t.Fatalf("unexpected lightning cast: %+v", c)
	}
	if status.Config.PlayerMP != 94 {
		t.Fatalf("lightning should cost 6 MP, got %d", status.Config.PlayerMP)
	}
	if p.State != tools.SkILL {
		t.Fatalf("player should enter skill animation state, got %v", p.State)
	}
	if skills.Player.Cooldown("lightning") != 26 {
		t.Fatalf("lightning cooldown = %d", skills.Player.Cooldown("lightning"))
	}

	// 3) 冷却中再次施放：提示冷却且不扣蓝、不再触发地图特效
	p.State = tools.IDLE
	p.tryCastSelected()
	if len(m.casts) != 1 || status.Config.PlayerMP != 94 {
		t.Fatalf("cast during cooldown should be rejected: casts=%d mp=%d", len(m.casts), status.Config.PlayerMP)
	}
	if !strings.Contains(m.lastToast(), "冷却中") {
		t.Fatalf("cooldown toast = %q", m.lastToast())
	}

	// 4) 没点中怪物：提示点击怪物
	skills.Reset()
	skills.Player.Learn("lightning")
	m.targetID = 0
	p.State = tools.IDLE
	p.tryCastSelected()
	if len(m.casts) != 1 || !strings.Contains(m.lastToast(), "点击怪物") {
		t.Fatalf("cast without target: casts=%d toast=%q", len(m.casts), m.lastToast())
	}
}

// TestNoManaCannotCast 法力不足时任何技能都不能释放，也不扣蓝/不进冷却。
func TestNoManaCannotCast(t *testing.T) {
	m := &skillFakeMap{}
	p := newSkillTestPlayer(m)
	skills.Player.Learn("fireball")
	status.Config.PlayerMP = 3
	p.MouseX, p.MouseY = 500, 240 // 朝右方地面
	p.tryCastSelected()
	if len(m.casts) != 0 || status.Config.PlayerMP != 3 || p.State != tools.IDLE {
		t.Fatalf("cast without mana should be rejected: casts=%d mp=%d state=%v", len(m.casts), status.Config.PlayerMP, p.State)
	}
	if skills.Player.Cooldown("fireball") != 0 {
		t.Fatal("failed cast must not start cooldown")
	}
	if !strings.Contains(m.lastToast(), "法力不足") {
		t.Fatalf("mana toast = %q", m.lastToast())
	}
}

// TestPointSkillClampRange 指向地面的技能超出射程会被限制到最大施法距离。
func TestPointSkillClampRange(t *testing.T) {
	m := &skillFakeMap{}
	p := newSkillTestPlayer(m)
	skills.Player.Learn("fireball")
	// 鼠标在玩家右侧 900px 处（远超火球术 300 射程）
	p.MouseX, p.MouseY = 395+900, 240
	p.tryCastSelected()
	if len(m.casts) != 1 {
		t.Fatalf("fireball should cast once, got %d", len(m.casts))
	}
	c := m.casts[0]
	fx, fy := p.X+footOffsetX, p.Y+footOffsetY
	if d := math.Hypot(c.aimX-fx, c.aimY-fy); math.Abs(d-300) > 0.01 {
		t.Fatalf("fireball aim should be clamped to range 300, got %.2f (aim %.1f,%.1f)", d, c.aimX, c.aimY)
	}
	if status.Config.PlayerMP != 92 || skills.Player.Cooldown("fireball") != 32 {
		t.Fatalf("fireball cost/cd mismatch: mp=%d cd=%d", status.Config.PlayerMP, skills.Player.Cooldown("fireball"))
	}
}

// TestTargetSkillOutOfRangeApproach 目标超出射程时不会立刻造成伤害，而是记下待施放技能并开始自动接近。
func TestTargetSkillOutOfRangeApproach(t *testing.T) {
	m := &skillFakeMap{}
	p := newSkillTestPlayer(m)
	skills.Player.Learn("lightning")
	m.targetID = 9
	m.monsterFoot = [2]float64{1800, 1030} // 距离约 800 > 270
	p.MouseX = int(1800 - p.X + 395)
	p.MouseY = int(1030 - p.Y + 240)
	p.tryCastSelected()
	if len(m.casts) != 0 {
		t.Fatalf("out-of-range target skill should not cast immediately, casts=%d", len(m.casts))
	}
	if p.pendingCastSkill != "lightning" || p.pendingCastTarget != 9 {
		t.Fatalf("pending cast not recorded: skill=%q target=%d", p.pendingCastSkill, p.pendingCastTarget)
	}
	if status.Config.PlayerMP != 100 || skills.Player.Cooldown("lightning") != 0 {
		t.Fatal("approach phase must not spend mana or trigger cooldown")
	}
	if !p.hasTarget {
		t.Fatal("player should start pathing toward the out-of-range target")
	}
}

// TestSelfSkillShieldAndHeal 自身技能：魔法盾生效、圣光术回血，满血时提示且不消耗。
func TestSelfSkillShieldAndHeal(t *testing.T) {
	m := &skillFakeMap{}
	p := newSkillTestPlayer(m)

	skills.Player.Learn("shield")
	p.tryCastSelected()
	if len(m.casts) != 1 || m.casts[0].skillID != "shield" {
		t.Fatalf("shield should cast, casts=%d", len(m.casts))
	}
	if !skills.Player.ShieldActive() || skills.Player.ShieldTicks != skills.ShieldDurationTicks {
		t.Fatalf("shield not active: ticks=%d", skills.Player.ShieldTicks)
	}
	if status.Config.PlayerMP != 85 {
		t.Fatalf("shield should cost 15 MP, got %d", status.Config.PlayerMP)
	}

	// 圣光术：满血提示不消耗；受伤后回 22%
	skills.Reset()
	skills.Player.Learn("holylight")
	status.Config.PlayerMP = 100
	p.State = tools.IDLE
	p.tryCastSelected()
	if len(m.casts) != 1 || status.Config.PlayerMP != 100 || !strings.Contains(m.lastToast(), "生命已满") {
		t.Fatalf("holylight at full hp: casts=%d mp=%d toast=%q", len(m.casts), status.Config.PlayerMP, m.lastToast())
	}
	status.Config.PlayerHP = 40
	p.tryCastSelected()
	if len(m.casts) != 2 || m.casts[1].skillID != "holylight" {
		t.Fatalf("holylight should cast when injured, casts=%d", len(m.casts))
	}
	if status.Config.PlayerMP != 84 {
		t.Fatalf("holylight should cost 16 MP, got %d", status.Config.PlayerMP)
	}
}

// TestBlinkMovesPlayer 闪现：传送到附近可通行格，扣蓝并进入冷却，旧位置与落点都通知地图生成特效。
func TestBlinkMovesPlayer(t *testing.T) {
	m := &skillFakeMap{}
	p := newSkillTestPlayer(m)
	skills.Player.Learn("blink")
	startX, startY := p.X, p.Y
	// 鼠标在玩家右侧 120px 处
	p.MouseX, p.MouseY = 395+150, 240
	p.tryCastSelected()
	if len(m.casts) != 1 || m.casts[0].skillID != "blink" {
		t.Fatalf("blink should cast, casts=%d", len(m.casts))
	}
	c := m.casts[0]
	if c.px != startX || c.py != startY {
		t.Fatalf("blink effect origin should be old position: got (%.1f,%.1f)", c.px, c.py)
	}
	if p.X == startX && p.Y == startY {
		t.Fatal("player should be teleported by blink")
	}
	destFX, destFY := p.X+footOffsetX, p.Y+footOffsetY
	if math.Abs(c.aimX-destFX) > 0.01 || math.Abs(c.aimY-destFY) > 0.01 {
		t.Fatalf("blink effect dest should equal new foot position: aim (%.1f,%.1f) foot (%.1f,%.1f)", c.aimX, c.aimY, destFX, destFY)
	}
	moved := math.Hypot(destFX-(startX+footOffsetX), destFY-(startY+footOffsetY))
	if moved < 80 || moved > 310 {
		t.Fatalf("blink distance out of expected range: %.1f", moved)
	}
	if status.Config.PlayerMP != 88 || skills.Player.Cooldown("blink") != 90 {
		t.Fatalf("blink cost/cd mismatch: mp=%d cd=%d", status.Config.PlayerMP, skills.Player.Cooldown("blink"))
	}
	if p.State != tools.SkILL {
		t.Fatalf("blink should enter skill animation, state=%v", p.State)
	}
	// 距离太近不传送、不消耗
	skills.Reset()
	skills.Player.Learn("blink")
	status.Config.PlayerMP = 100
	p.State = tools.IDLE
	// 鼠标点在玩家脚底上（屏幕中心下方 30px，脚底相对锚点有偏移）
	p.MouseX, p.MouseY = 395, 240+30
	p.tryCastSelected()
	if len(m.casts) != 1 || status.Config.PlayerMP != 100 || !strings.Contains(m.lastToast(), "太近") {
		t.Fatalf("short blink should be rejected: casts=%d mp=%d toast=%q", len(m.casts), status.Config.PlayerMP, m.lastToast())
	}
}
