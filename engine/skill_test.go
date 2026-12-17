package engine

import (
	"fmt"
	"game/fonts"
	"game/layout"
	"game/mapCreator/mapManage"
	"game/mapCreator/mapManage/monster"
	"game/role/human"
	"game/skills"
	"game/status"
	"game/storage"
	"game/tools"
	"image/color"
	"os"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// 玩家脚底相对锚点的偏移与 TownE1.playerFoot 保持一致：anchor = foot + (3, -30)。
func anchorOfFoot(fx, fy float64) (float64, float64) {
	return fx + 3, fy - 30
}

func newSkillMap(t *testing.T) *mapManage.TownE1 {
	t.Helper()
	resetCombatStatus()
	m := mapManage.NewE1(&asset, storage.New(), nil)
	m.LoadMap()
	m.LoadAnm()
	if len(m.MonsterAI) < 8 {
		t.Fatalf("expected at least 8 imps, got %d", len(m.MonsterAI))
	}
	return m
}

// placeImpFoot 把怪物摆到指定脚底位置，并重置血量避免测试中被打死。
func placeImpFoot(m *monster.MonsterAI, fx, fy float64) {
	dx, dy := m.FootX()-m.X, m.FootY()-m.Y
	m.X, m.Y = fx-dx, fy-dy
	m.MaxHP, m.HP = 500, 500
	m.AggroRange = 0
}

// stepTicks 推进地图若干帧；玩家锚点放到远处，避免小鬼干扰测试区域。
func stepTicks(m *mapManage.TownE1, n int) {
	for i := 0; i < n; i++ {
		m.Update(700, 700, 100, 100)
	}
}

func TestSkillCastEffects(t *testing.T) {
	m := newSkillMap(t)

	// ---- 雷电术：单体即时伤害 18-26 ----
	{
		fx, fy := 1000.0, 1200.0
		px, py := anchorOfFoot(fx, fy)
		m0 := m.MonsterAI[0]
		placeImpFoot(m0, fx+120, fy)
		before := m0.HP
		m.CastSkill("lightning", px, py, m0.FootX(), m0.FootY(), m0.ID())
		dmg := before - m0.HP
		if dmg < 18 || dmg > 26 {
			t.Fatalf("lightning damage = %d, want 18..26", dmg)
		}
		fmt.Printf("lightning dmg=%d\n", dmg)
	}

	// ---- 连锁闪电：最多 4 个目标依次弹射衰减 ----
	{
		cx, cy := 1000.0, 1400.0
		px, py := anchorOfFoot(cx, cy)
		imps := m.MonsterAI[1:6]
		offs := [][2]float64{{0, 0}, {90, 15}, {170, -10}, {250, 20}}
		for i := 0; i < 4; i++ {
			placeImpFoot(imps[i], cx+offs[i][0], cy+offs[i][1])
		}
		placeImpFoot(imps[4], cx+900, cy)
		before := [5]int{}
		for i := 0; i < 5; i++ {
			before[i] = imps[i].HP
		}
		m.CastSkill("chain", px, py, imps[0].FootX(), imps[0].FootY(), imps[0].ID())
		hits := 0
		for i := 0; i < 4; i++ {
			d := before[i] - imps[i].HP
			if d <= 0 || d > 20 {
				t.Fatalf("chain target[%d] dmg=%d out of range", i, d)
			}
			hits++
		}
		if before[4] != imps[4].HP {
			t.Fatalf("far imp should not be chained, dmg=%d", before[4]-imps[4].HP)
		}
		if hits != 4 {
			t.Fatalf("chain should hit 4 targets, got %d", hits)
		}
		fmt.Printf("chain hits=%d\n", hits)
	}

	// ---- 火球术：飞行命中后爆炸范围伤害 20-30 ----
	{
		cx, cy := 1000.0, 1600.0
		px, py := anchorOfFoot(cx, cy)
		imp := m.MonsterAI[0]
		placeImpFoot(imp, cx+170, cy)
		before := imp.HP
		m.CastSkill("fireball", px, py, cx+170, cy, 0)
		stepTicks(m, 1)
		if imp.HP != before {
			t.Fatalf("fireball should not hit instantly, dmg=%d", before-imp.HP)
		}
		stepTicks(m, 34)
		dmg := before - imp.HP
		if dmg < 20 || dmg > 30 {
			t.Fatalf("fireball damage = %d, want 20..30", dmg)
		}
		fmt.Printf("fireball dmg=%d\n", dmg)
	}

	// ---- 陨石术：延迟 48 tick 后范围伤害 38-52，且只结算一次 ----
	{
		cx, cy := 1000.0, 1800.0
		px, py := anchorOfFoot(cx, cy)
		imp := m.MonsterAI[1]
		placeImpFoot(imp, cx+120, cy)
		before := imp.HP
		m.CastSkill("meteor", px, py, imp.FootX(), imp.FootY(), 0)
		stepTicks(m, 40)
		if imp.HP != before {
			t.Fatalf("meteor should not hit before delay, dmg=%d", before-imp.HP)
		}
		stepTicks(m, 9)
		dmg := before - imp.HP
		if dmg < 38 || dmg > 52 {
			t.Fatalf("meteor damage = %d, want 38..52", dmg)
		}
		afterHit := imp.HP
		stepTicks(m, 12)
		if imp.HP != afterHit {
			t.Fatalf("meteor should strike only once, extra dmg=%d", afterHit-imp.HP)
		}
		fmt.Printf("meteor dmg=%d\n", dmg)
	}

	// ---- 冰霜新星：自身周围半径 162 即时伤害 12-18 ----
	{
		cx, cy := 1000.0, 2000.0
		px, py := anchorOfFoot(cx, cy)
		near := m.MonsterAI[2:5]
		offs := [][2]float64{{40, 0}, {100, 20}, {150, -10}}
		for i := range near {
			placeImpFoot(near[i], cx+offs[i][0], cy+offs[i][1])
		}
		far := m.MonsterAI[5]
		placeImpFoot(far, cx+420, cy)
		before := [3]int{}
		for i := range near {
			before[i] = near[i].HP
		}
		farBefore := far.HP
		m.CastSkill("frostnova", px, py, cx, cy, 0)
		for i := range near {
			d := before[i] - near[i].HP
			if d < 12 || d > 18 {
				t.Fatalf("frostnova dmg on near[%d] = %d, want 12..18", i, d)
			}
		}
		if far.HP != farBefore {
			t.Fatalf("frostnova hit far imp outside radius, dmg=%d", farBefore-far.HP)
		}
	}

	// ---- 等离子新星：自身周围半径 195 即时伤害 24-34 ----
	{
		cx, cy := 1000.0, 2200.0
		px, py := anchorOfFoot(cx, cy)
		near := m.MonsterAI[2:5]
		offs := [][2]float64{{60, 0}, {120, 30}, {185, 0}}
		for i := range near {
			placeImpFoot(near[i], cx+offs[i][0], cy+offs[i][1])
		}
		far := m.MonsterAI[6]
		placeImpFoot(far, cx+320, cy)
		before := [3]int{}
		for i := range near {
			before[i] = near[i].HP
		}
		farBefore := far.HP
		m.CastSkill("plasma", px, py, cx, cy, 0)
		for i := range near {
			d := before[i] - near[i].HP
			if d < 24 || d > 34 {
				t.Fatalf("plasma dmg on near[%d] = %d, want 24..34", i, d)
			}
		}
		if far.HP != farBefore {
			t.Fatalf("plasma hit far imp outside radius, dmg=%d", farBefore-far.HP)
		}
	}

	// ---- 奥术飞弹：3 枚追踪飞弹每枚 8-12，总伤害 24-36 ----
	{
		cx, cy := 1000.0, 2400.0
		px, py := anchorOfFoot(cx, cy)
		imp := m.MonsterAI[0]
		placeImpFoot(imp, cx+150, cy)
		before := imp.HP
		m.CastSkill("missiles", px, py, imp.FootX(), imp.FootY(), imp.ID())
		stepTicks(m, 32)
		dmg := before - imp.HP
		if dmg < 24 || dmg > 36 {
			t.Fatalf("missiles total damage = %d, want 24..36", dmg)
		}
		fmt.Printf("missiles dmg=%d\n", dmg)
	}

	// ---- 魔法盾：施放后生效 600 tick ----
	{
		cx, cy := 1000.0, 2600.0
		px, py := anchorOfFoot(cx, cy)
		if skills.Player.ShieldActive() {
			t.Fatal("shield should not be active before cast")
		}
		m.CastSkill("shield", px, py, cx, cy, 0)
		if !skills.Player.ShieldActive() || skills.Player.ShieldTicks != skills.ShieldDurationTicks {
			t.Fatalf("shield not active after cast: ticks=%d", skills.Player.ShieldTicks)
		}
	}

	// ---- 圣光术：立即回复 22% 最大生命并封顶 ----
	{
		cfg := status.Config
		cfg.PlayerMaxHP, cfg.PlayerHP = 100, 40
		cx, cy := 1000.0, 2700.0
		px, py := anchorOfFoot(cx, cy)
		m.CastSkill("holylight", px, py, cx, cy, 0)
		if cfg.PlayerHP != 62 {
			t.Fatalf("holylight should heal 22%% of 100 (40 -> 62), got %d", cfg.PlayerHP)
		}
		cfg.PlayerHP = 95
		m.CastSkill("holylight", px, py, cx, cy, 0)
		if cfg.PlayerHP != 100 {
			t.Fatalf("holylight heal should clamp to max, got %d", cfg.PlayerHP)
		}
	}

	// ---- 闪现：生成离开/到达特效且不报错、不影响生命法力 ----
	{
		cx, cy := 1000.0, 2800.0
		px, py := anchorOfFoot(cx, cy)
		hp, mp := status.Config.PlayerHP, status.Config.PlayerMP
		m.CastSkill("blink", px, py, cx+100, cy, 0)
		if status.Config.PlayerHP != hp || status.Config.PlayerMP != mp {
			t.Fatal("blink map effect should not change player hp/mp")
		}
	}
}

// TestCastAllSkillsNoPanic 遍历全部技能，确保每个技能的数据与特效分支都能安全执行。
func TestCastAllSkillsNoPanic(t *testing.T) {
	m := newSkillMap(t)
	status.Config.PlayerHP = 50
	for i := range skills.List {
		sk := &skills.List[i]
		if !skills.Player.Learn(sk.ID) {
			t.Fatalf("learn %s failed", sk.ID)
		}
		imp := m.MonsterAI[i%len(m.MonsterAI)]
		placeImpFoot(imp, 1200+float64(i)*120, 1500)
		px, py := anchorOfFoot(1200, 1500)
		m.CastSkill(sk.ID, px, py, imp.FootX(), imp.FootY(), imp.ID())
		stepTicks(m, 4)
	}
	stepTicks(m, 80)
	if skills.Player.LearnedCount() != len(skills.List) {
		t.Fatalf("LearnedCount = %d, want %d", skills.Player.LearnedCount(), len(skills.List))
	}
}

// TestSkillRenderSnapshot 渲染技能特效与技能选择面板，生成 PNG 供目视检查。
func TestSkillRenderSnapshot(t *testing.T) {
	if os.Getenv("RENDER_SNAPSHOT") == "" {
		t.Skip("set RENDER_SNAPSHOT=1 to render snapshot PNG (Ebiten RunGame can only run once per process)")
	}
	resetCombatStatus()
	bag := storage.New()
	font := fonts.NewFont(&asset)
	font.LoadFont("resource/font/pf_normal.ttf")
	m := mapManage.NewE1(&asset, bag, font)
	m.LoadMap()
	m.LoadAnm()
	ui := layout.NewUI(&asset, font, m, bag, nil)
	ui.LoadGameImages()
	status.Config.CurrentGameScence = tools.GAMESCENESTART
	status.Config.PlayerHP, status.Config.PlayerMaxHP = 46, 100
	status.Config.PlayerMP, status.Config.PlayerMaxMP = 100, 100
	status.Config.PlayerHurtFlash = 0

	// 使用真实出生点与相机偏移，让快照包含城镇地面而不是纯色背景
	const playerX, playerY = 5280.0, 1880.0
	status.Config.CamerOffsetX = -playerX + float64(status.Config.PLAYERCENTERX)
	status.Config.CamerOffsetY = -playerY + float64(status.Config.PLAYERCENTERY)
	pl := human.NewPlayer(playerX, playerY, tools.SkILL, 2, 4, 0, &asset, m, nil, nil, nil)
	pl.LoadImages("ba", "/man/warrior/", 2)
	offX, offY := status.Config.CamerOffsetX, status.Config.CamerOffsetY
	// 屏幕坐标 → 世界脚底坐标
	wf := func(sx, sy float64) (float64, float64) { return sx - offX, sy - offY }

	for _, id := range []string{"lightning", "fireball", "frostnova", "meteor", "plasma", "shield"} {
		if !skills.Player.Learn(id) {
			t.Fatalf("learn %s failed", id)
		}
	}
	skills.Player.Select("plasma")

	// 把展示用的小鬼摆到玩家周围（屏幕坐标经相机换算为世界坐标），并调高血量避免被打死
	placements := [][2]float64{{230, 195}, {300, 225}, {180, 262}, {455, 175}, {360, 150}}
	for i, p := range placements {
		imp := m.MonsterAI[i]
		fx, fy := wf(p[0], p[1])
		placeImpFoot(imp, fx, fy)
		imp.MaxHP, imp.HP = 2000, 2000
		imp.AggroRange = 0
	}
	for i := 5; i < len(m.MonsterAI); i++ {
		m.MonsterAI[i].AggroRange = 0
	}

	step := func(n int) {
		for i := 0; i < n; i++ {
			m.Update(700, 700, playerX, playerY)
		}
	}

	// 可用环境变量 SKILL_SCENE 只渲染单个技能场景（nova / frost / bolt / meteor / holy / panel / all），
	// 便于逐个目视检查特效；默认渲染综合场景。
	scene := os.Getenv("SKILL_SCENE")
	if scene == "" {
		scene = "all"
	}
	openPanel := false
	mouseX, mouseY := 0, 0
	switch scene {
	case "nova": // 魔法盾 + 等离子新星
		m.CastSkill("shield", playerX, playerY, playerX-3, playerY+30, 0)
		step(24)
		m.CastSkill("plasma", playerX, playerY, playerX-3, playerY+30, 0)
		step(9)
	case "frost": // 冰霜新星（含减速冰棱）
		step(10)
		m.CastSkill("frostnova", playerX, playerY, playerX-3, playerY+30, 0)
		step(9)
	case "bolt": // 雷电术 + 连锁闪电 + 奥术飞弹 + 飞行中的火球
		m0, m1, m2 := m.MonsterAI[0], m.MonsterAI[1], m.MonsterAI[2]
		m.CastSkill("lightning", playerX, playerY, m0.FootX(), m0.FootY(), m0.ID())
		m.CastSkill("chain", playerX, playerY, m1.FootX(), m1.FootY(), m1.ID())
		step(3)
		m.CastSkill("missiles", playerX, playerY, m2.FootX(), m2.FootY(), m2.ID())
		fbx, fby := wf(470, 250)
		m.CastSkill("fireball", playerX, playerY, fbx, fby, 0)
		step(6)
	case "meteor": // 陨石：一颗刚爆炸（第 58 帧），一颗处于下坠预警（第 13 帧）
		mx, my := wf(455, 140)
		m.CastSkill("meteor", playerX, playerY, mx, my, 0)
		step(45)
		mx2, my2 := wf(300, 120)
		m.CastSkill("meteor", playerX, playerY, mx2, my2, 0)
		step(13)
	case "holy": // 圣光术 + 闪现
		status.Config.PlayerHP = 40
		m.CastSkill("holylight", playerX, playerY, playerX-3, playerY+30, 0)
		blx1, bly1 := wf(262, 430)
		blx2, bly2 := wf(170, 390)
		m.CastSkill("blink", blx1+3, bly1-30, blx2, bly2, 0)
		step(8)
	case "panel": // 技能面板 + 冷却遮罩 + 悬停详情
		m0 := m.MonsterAI[0]
		m.CastSkill("lightning", playerX, playerY, m0.FootX(), m0.FootY(), m0.ID())
		m.CastSkill("shield", playerX, playerY, playerX-3, playerY+30, 0)
		step(12)
		skills.Player.TrySpend("plasma")
		skills.Player.TrySpend("lightning")
		status.Config.PlayerMP = 64
		openPanel = true
		ui.ToggleSkillPanel()
		mouseX, mouseY = 694, 266
	default: // all：综合场景
		mx, my := wf(455, 140)
		m.CastSkill("meteor", playerX, playerY, mx, my, 0)
		step(42)
		m.CastSkill("plasma", playerX, playerY, playerX-3, playerY+30, 0)
		step(4)
		m.CastSkill("holylight", playerX, playerY, playerX-3, playerY+30, 0)
		step(4)
		m.CastSkill("shield", playerX, playerY, playerX-3, playerY+30, 0)
		mx2, my2 := wf(330, 120)
		m.CastSkill("meteor", playerX, playerY, mx2, my2, 0)
		step(6)
		m0, m1, m2 := m.MonsterAI[0], m.MonsterAI[1], m.MonsterAI[2]
		m.CastSkill("lightning", playerX, playerY, m0.FootX(), m0.FootY(), m0.ID())
		m.CastSkill("chain", playerX, playerY, m1.FootX(), m1.FootY(), m1.ID())
		step(3)
		m.CastSkill("frostnova", playerX, playerY, playerX-3, playerY+30, 0)
		m.CastSkill("missiles", playerX, playerY, m2.FootX(), m2.FootY(), m2.ID())
		fbx, fby := wf(470, 250)
		m.CastSkill("fireball", playerX, playerY, fbx, fby, 0)
		blx1, bly1 := wf(262, 430)
		blx2, bly2 := wf(170, 395)
		m.CastSkill("blink", blx1+3, bly1-30, blx2, bly2, 0)
		step(8)
		skills.Player.TrySpend("plasma")
		skills.Player.TrySpend("lightning")
		status.Config.PlayerMP = 64
		openPanel = true
		ui.ToggleSkillPanel()
		mouseX, mouseY = 694, 266
	}
	_ = openPanel

	fileName := "test_skill_render_" + scene + ".png"
	g := &snapshotGame{filename: fileName}
	g.render = func(screen *ebiten.Image) {
		screen.Fill(color.RGBA{18, 20, 22, 255})
		mapX, mapY := tools.GetFloorPositionAt(pl.X, pl.Y)
		m.SortLayer(mapX, mapY)
		m.RenderFloor(screen, offX, offY)
		if status.Config.DisplaySort {
			pl.Render(screen)
			m.RenderWall(screen, offX, offY)
			m.Render(screen, 0, 0, offX, offY)
		} else {
			m.RenderWall(screen, offX, offY)
			m.Render(screen, 0, 0, offX, offY)
			pl.Render(screen)
		}
		m.RenderEffects(screen, offX, offY)
		m.RenderDropItems(screen, offX, offY, playerX, playerY, 0, 0)
		ui.DrawUI(screen, mouseX, mouseY)
	}
	if err := ebiten.RunGame(g); err != nil && err != ebiten.Termination {
		t.Fatalf("run game: %v", err)
	}
	if g.err != nil {
		t.Fatalf("write snapshot: %v", g.err)
	}
	fmt.Println("snapshot saved:", fileName)
}
