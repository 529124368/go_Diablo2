package engine

import (
	"fmt"
	"game/fonts"
	"game/layout"
	"game/mapCreator/mapManage"
	"game/role/human"
	"game/skills"
	"game/status"
	"game/storage"
	"game/tools"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func resetCombatStatus() {
	skills.Reset()
	s := status.Config
	s.PlayerMaxHP = 100
	s.PlayerHP = 100
	s.PlayerMaxMP = 100
	s.PlayerMP = 100
	s.PlayerDead = false
	s.ReviveTicks = 0
	s.PlayerHurtFlash = 0
	s.OpenBag = false
	s.IsTakeItem = false
	s.PointerOverUI = false
	s.ClickHandled = false
}

// TestCombatSimulation 无渲染模拟战斗：小鬼追击/攻击/击杀玩家、玩家阵亡复活、玩家攻击击杀小鬼并掉落物品。
func TestCombatSimulation(t *testing.T) {
	resetCombatStatus()
	m := mapManage.NewE1(&asset, storage.New(), nil)
	m.LoadMap()
	m.LoadAnm()

	if len(m.MonsterAI) == 0 {
		t.Fatal("no monsters spawned")
	}
	fmt.Printf("imps=%d\n", len(m.MonsterAI))
	for i, v := range m.MonsterAI {
		fmt.Printf("  imp[%d] name=%s hp=%d anchor=(%.0f,%.0f) foot=(%.0f,%.0f)\n",
			i, v.MonsterrName, v.HP, v.X, v.Y, v.FootX(), v.FootY())
	}

	// 1) 玩家走到鬼堆里站着不动：应被小鬼追上并打死
	px, py := 5150.0, 1930.0 // 脚底 (5040,2000)，紧挨 imp[0]
	minHP := status.Config.PlayerHP
	firstDeadTick := -1
	for i := 0; i < 2000; i++ {
		m.Update(700, 700, px, py)
		if status.Config.PlayerHP < minHP {
			minHP = status.Config.PlayerHP
		}
		if status.Config.PlayerDead && firstDeadTick < 0 {
			firstDeadTick = i
			fmt.Printf("player died at tick %d, ReviveTicks=%d, minHP=%d\n", i, status.Config.ReviveTicks, minHP)
			break
		}
	}
	if firstDeadTick < 0 {
		t.Fatalf("player was never defeated by imps (minHP=%d)", minHP)
	}
	if status.Config.ReviveTicks <= 0 {
		t.Fatalf("ReviveTicks not set on death")
	}

	// 2) 阵亡期间小鬼不再造成伤害，玩家在倒计时结束后满血复活到出生点
	p := human.NewPlayer(5280, 1880, tools.IDLE, 0, 0, 0, &asset, m, nil, nil, nil)
	p.LoadImages("ba", "/man/warrior/", 2)
	cnt := 0
	hpAtDeath := status.Config.PlayerHP
	for i := 0; i < 400 && status.Config.PlayerDead; i++ {
		p.PlayerContr(0, 0, 0, &cnt)
		m.Update(700, 700, p.X, p.Y)
	}
	if status.Config.PlayerDead {
		t.Fatalf("player did not revive, ReviveTicks=%d", status.Config.ReviveTicks)
	}
	if hpAtDeath != 0 {
		t.Fatalf("player HP should be 0 at death, got %d", hpAtDeath)
	}
	if status.Config.PlayerHP != status.Config.PlayerMaxHP {
		t.Fatalf("player not full HP after revive: %d", status.Config.PlayerHP)
	}
	if p.X != 5280 || p.Y != 1880 {
		t.Fatalf("player not at spawn after revive: (%.0f,%.0f)", p.X, p.Y)
	}
	fmt.Printf("player revived at spawn (%.0f,%.0f) HP=%d\n", p.X, p.Y, status.Config.PlayerHP)

	// 3) 玩家主动攻击小鬼：普攻直到击杀（4~5 刀），应立即死亡并掉落物品
	resetCombatStatus()
	ti := -1
	for i, v := range m.MonsterAI {
		if v != nil && !v.IsDead() {
			ti = i
			break
		}
	}
	if ti < 0 {
		t.Fatal("no alive imp to attack")
	}
	tm := m.MonsterAI[ti]
	// 站到目标脚下 30px 处，瞄准目标（玩家脚底 = 锚点 + (-3, 30)）
	apx, apy := tm.FootX()+30+3, tm.FootY()-30
	beforeDrops := m.GroundItemCount()
	swings := 0
	for swings < 30 && !tm.IsDead() {
		m.PlayerAttack(apx, apy, tm.FootX(), tm.FootY(), false)
		swings++
		for k := 0; k < 10; k++ {
			m.Update(700, 700, apx, apy)
		}
	}
	if !tm.IsDead() {
		t.Fatalf("target imp not killed after %d swings (hp=%d)", swings, tm.HP)
	}
	fmt.Printf("target imp killed after %d swings, final hp=%d, drops before=%d\n", swings, tm.HP, beforeDrops)

	// 背对目标时普攻不应命中（正面扇形判定）
	ti2 := -1
	for i, v := range m.MonsterAI {
		if v != nil && !v.IsDead() {
			ti2 = i
			break
		}
	}
	if ti2 >= 0 {
		tm2 := m.MonsterAI[ti2]
		// 站在目标 30px 处，但瞄准相反方向
		ax, ay := tm2.FootX()+30+3, tm2.FootY()-30
		hp0 := tm2.HP
		m.PlayerAttack(ax, ay, tm2.FootX()+500, tm2.FootY(), false)
		if tm2.HP != hp0 {
			t.Fatalf("melee hit should not hit target behind player: hp %d -> %d", hp0, tm2.HP)
		}
		// 技能（范围）应命中
		m.PlayerAttack(ax, ay, tm2.FootX()+500, tm2.FootY(), true)
		if tm2.HP >= hp0 {
			t.Fatalf("skill should hit nearby imp regardless of direction")
		}
		fmt.Printf("facing check ok: melee hp=%d, after skill hp=%d\n", hp0, tm2.HP)
	}

	// 4) 推进若干帧让尸体淡出移除，掉落物出现在地面
	for i := 0; i < 80; i++ {
		m.Update(700, 700, apx, apy)
	}
	afterDrops := m.GroundItemCount()
	fmt.Printf("ground drops before=%d after=%d\n", beforeDrops, afterDrops)
	if afterDrops <= beforeDrops {
		t.Fatalf("no ground item dropped after kill: before=%d after=%d", beforeDrops, afterDrops)
	}

	// 5) 玩家攻击远处目标不应命中
	far := m.MonsterAI[0]
	if far != nil && !far.IsDead() {
		hp := far.HP
		m.PlayerAttack(apx, apy, far.FootX(), far.FootY(), false)
		if math.Hypot(far.FootX()-(apx-3), far.FootY()-(apy+30)) > 120 && far.HP != hp {
			t.Fatalf("melee hit registered beyond range")
		}
	}

	// 6) 点击怪物身体应能选中目标；站在攻击距离内瞄准点击位置应能命中掉血
	if ti3 := func() int {
		for i, v := range m.MonsterAI {
			if v != nil && !v.IsDead() {
				return i
			}
		}
		return -1
	}(); ti3 >= 0 {
		tm3 := m.MonsterAI[ti3]
		// 点在怪物身体中心（渲染位置约在锚点 (X, Y) 附近）
		id := m.TargetMonsterAt(tm3.X, tm3.Y)
		if id != tm3.ID() {
			t.Fatalf("TargetMonsterAt clicked on imp body should return its id %d, got %d", tm3.ID(), id)
		}
		x, y, fx, fy, ok := m.MonsterPos(id)
		if !ok || x != tm3.X || y != tm3.Y {
			t.Fatalf("MonsterPos should return the target position, ok=%v", ok)
		}
		// 玩家站在怪物左侧 40px（脚底距离），鼠标点在怪物身体上
		px2, py2 := fx-40+3, fy-30
		hp0 := tm3.HP
		m.PlayerAttack(px2, py2, x, y+4, false)
		if tm3.HP >= hp0 {
			t.Fatalf("clicking on imp body should deal damage: hp %d -> %d (target foot %.1f,%.1f player foot %.1f,%.1f)",
				hp0, tm3.HP, fx, fy, px2-3, py2+30)
		}
		fmt.Printf("click-aim check ok: hp %d -> %d\n", hp0, tm3.HP)
	}
}

// snapshotGame 在真实 Ebiten 循环中渲染一帧并读回像素保存为 PNG，用于目视检查。
type snapshotGame struct {
	screen   *ebiten.Image
	frame    int
	saved    bool
	err      error
	filename string
	render   func(screen *ebiten.Image)
}

func (g *snapshotGame) Layout(outsideWidth, outsideHeight int) (int, int) {
	return tools.LAYOUTX, tools.LAYOUTY
}

func (g *snapshotGame) Update() error {
	g.frame++
	if g.frame == 2 && !g.saved {
		g.saved = true
		buf := make([]byte, tools.LAYOUTX*tools.LAYOUTY*4)
		g.screen.ReadPixels(buf)
		img := image.NewNRGBA(image.Rect(0, 0, tools.LAYOUTX, tools.LAYOUTY))
		for y := 0; y < tools.LAYOUTY; y++ {
			for x := 0; x < tools.LAYOUTX; x++ {
				o := (y*tools.LAYOUTX + x) * 4
				img.SetNRGBA(x, y, color.NRGBA{R: buf[o], G: buf[o+1], B: buf[o+2], A: buf[o+3]})
			}
		}
		name := g.filename
		if name == "" {
			name = "test_render.png"
		}
		f, err := os.Create(name)
		if err != nil {
			g.err = err
			return err
		}
		g.err = png.Encode(f, img)
		f.Close()
	}
	if g.frame >= 3 {
		return ebiten.Termination
	}
	return nil
}

func (g *snapshotGame) Draw(screen *ebiten.Image) {
	g.screen = screen
	if g.render != nil {
		g.render(screen)
	}
}

func TestRenderSnapshot(t *testing.T) {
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
	status.Config.PlayerHP = 72
	status.Config.PlayerMaxHP = 100
	status.Config.PlayerHurtFlash = 4

	status.Config.CamerOffsetX = 0
	status.Config.CamerOffsetY = 0

	// 地面掉落物：不同尺寸物品（显示在世界坐标 100..460 × 80..240 区域内）
	m.StartDropItemAt("sword", 140, 120)
	m.StartDropItemAt("HP0", 140, 200)
	m.StartDropItemAt("body-4", 260, 140)
	m.StartDropItemAt("book", 360, 200)
	m.StartDropItemAt("ring", 420, 130)
	for i := 0; i < 40; i++ {
		m.Update(700, 700, 5280, 1880)
	}
	// 让 imp[0] 受击（显示血条与受击闪白），并把两只小鬼移到画面中央附近展示
	m.MonsterAI[0].X, m.MonsterAI[0].Y = 220, 220
	m.MonsterAI[0].TakeDamage(20)
	m.MonsterAI[1].X, m.MonsterAI[1].Y = 330, 240
	// 生成一条飘字
	m.PlayerAttack(1500, 1500, 1600, 1600, false)
	m.PlayerAttack(220-3-40, 220+30, 220, 220, false)

	g := &snapshotGame{}
	g.render = func(screen *ebiten.Image) {
		screen.Fill(color.RGBA{70, 82, 62, 255})
		m.Render(screen, 0, 0, 0, 0)
		m.RenderDropItems(screen, 0, 0, 0, 0, 0, 0)
		ui.DrawUI(screen, 0, 0)
	}
	if err := ebiten.RunGame(g); err != nil && err != ebiten.Termination {
		t.Fatalf("run game: %v", err)
	}
	if g.err != nil {
		t.Fatalf("write snapshot: %v", g.err)
	}
	fmt.Println("snapshot saved: engine/test_render.png")
}
