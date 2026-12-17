package layout

import (
	"game/skills"
	"game/status"
	"game/tools"
	"testing"
)

func resetSkillTest() {
	skills.Reset()
	cfg := status.Config
	cfg.PlayerMaxHP, cfg.PlayerHP = 100, 100
	cfg.PlayerMaxMP, cfg.PlayerMP = 100, 100
	cfg.PlayerDead = false
	cfg.CurrentGameScence = tools.GAMESCENESTART
}

func TestConsumeMPPotion(t *testing.T) {
	resetSkillTest()
	cfg := status.Config
	cfg.PlayerMP = 30
	u := &UI{tick: 300}
	if !u.consumeMPPotion(500, 300) {
		t.Fatal("drinking mana potion below max should succeed")
	}
	if cfg.PlayerMP != 50 {
		t.Fatalf("mana potion should restore 20%% of max MP (30 -> 50), got %d", cfg.PlayerMP)
	}
	if u.hpHealText != "+20 法力" || !u.hpHealColored || u.hpHealUntil != 345 {
		t.Fatalf("unexpected mana feedback: text=%q colored=%v until=%d", u.hpHealText, u.hpHealColored, u.hpHealUntil)
	}
	// 接近满蓝时只补到上限
	cfg.PlayerMP = 95
	if !u.consumeMPPotion(500, 300) || cfg.PlayerMP != 100 || u.hpHealText != "+5 法力" {
		t.Fatalf("mana should clamp to max: mp=%d text=%q", cfg.PlayerMP, u.hpHealText)
	}
	// 满蓝不消耗
	u.hpHealText = ""
	if u.consumeMPPotion(500, 300) {
		t.Fatal("full MP should not consume potion")
	}
	if u.hpHealText != "法力已满" {
		t.Fatalf("full MP hint = %q", u.hpHealText)
	}
	// 阵亡不消耗
	cfg.PlayerMP, cfg.PlayerDead = 10, true
	if u.consumeMPPotion(500, 300) || cfg.PlayerMP != 10 {
		t.Fatalf("dead player should not drink mana potion, mp=%d", cfg.PlayerMP)
	}
}

func TestLearnSkillBook(t *testing.T) {
	resetSkillTest()
	u := &UI{tick: 400}
	if !u.learnSkillBook("book-meteor", 500, 300) {
		t.Fatal("learning meteor from its book should succeed")
	}
	if !skills.Player.Has("meteor") || skills.Player.SelectedID() != "meteor" {
		t.Fatalf("meteor should be learned and auto-selected, selected=%q", skills.Player.SelectedID())
	}
	if u.hpHealText != "学会 陨石术" {
		t.Fatalf("learn feedback = %q", u.hpHealText)
	}
	// 已学会再读同一种书：不消耗并提示
	u.hpHealText = ""
	if u.learnSkillBook("book-meteor", 500, 300) {
		t.Fatal("already learned book should not be consumed")
	}
	if u.hpHealText != "已学会·陨石术" {
		t.Fatalf("duplicate learn feedback = %q", u.hpHealText)
	}
	// 第二本不同技能书不会抢走当前选中
	if !u.learnSkillBook("book-shield", 500, 300) || !skills.Player.Has("shield") {
		t.Fatal("learning shield failed")
	}
	if skills.Player.SelectedID() != "meteor" {
		t.Fatalf("learning another skill should keep selection, got %q", skills.Player.SelectedID())
	}
	if skills.Player.LearnedCount() != 2 {
		t.Fatalf("LearnedCount = %d", skills.Player.LearnedCount())
	}
	// 非技能书物品
	if u.learnSkillBook("HP0", 500, 300) || u.learnSkillBook("book-unknown", 500, 300) {
		t.Fatal("non skill book should not be learnable")
	}
	// 旧版通用技能书 → 雷电术
	if !u.learnSkillBook("book", 500, 300) || !skills.Player.Has("lightning") {
		t.Fatal("legacy book should teach lightning")
	}
}

func TestSkillPanelGeometryAndToggle(t *testing.T) {
	resetSkillTest()
	u := &UI{}
	if u.skillPanelOpen {
		t.Fatal("panel should start closed")
	}
	u.ToggleSkillPanel()
	if !u.skillPanelOpen {
		t.Fatal("ToggleSkillPanel should open panel")
	}
	px, py := u.skillPanelX(), u.skillPanelY()
	if !u.overSkillPanel(px+10, py+10) || !u.overSkillPanel(px+skillPanelW-2, py+skillPanelH-2) {
		t.Fatal("panel bounds should contain its corners")
	}
	if u.overSkillPanel(px-5, py+10) || u.overSkillPanel(px+10, py+skillPanelH+5) {
		t.Fatal("points outside panel should miss")
	}
	// 5×2 共 10 格，格中心应命中对应下标
	for i := range skills.List {
		x, y, w, h := u.skillTileRect(i)
		if x < px || y < py || x+w > px+skillPanelW || y+h > py+skillPanelH {
			t.Fatalf("tile %d out of panel bounds: (%d,%d,%d,%d)", i, x, y, w, h)
		}
		idx, ok := u.skillTileAt(x+w/2, y+h/2)
		if !ok || idx != i {
			t.Fatalf("tile center of %d mapped to idx=%d ok=%v", i, idx, ok)
		}
	}
	if _, ok := u.skillTileAt(px-10, py-10); ok {
		t.Fatal("click outside panel should not hit a tile")
	}
	u.ToggleSkillPanel()
	if u.skillPanelOpen || u.skillHover != -1 {
		t.Fatal("ToggleSkillPanel should close panel and clear hover")
	}
}

func TestPanelClickSelectsLearnedSkill(t *testing.T) {
	resetSkillTest()
	skills.Player.Learn("lightning")
	skills.Player.Learn("plasma")
	u := &UI{}
	u.ToggleSkillPanel()
	// 模拟 EventLoop 中面板点击的处理逻辑：命中格子且已学则切换当前技能
	idx := skills.IndexOf("plasma")
	x, y, w, h := u.skillTileRect(idx)
	hit, ok := u.skillTileAt(x+w/2, y+h/2)
	if !ok || hit != idx {
		t.Fatalf("click on plasma tile should hit idx %d, got %d ok=%v", idx, hit, ok)
	}
	if !skills.Player.Select(skills.List[hit].ID) {
		t.Fatal("select learned plasma failed")
	}
	if skills.Player.SelectedID() != "plasma" {
		t.Fatalf("selected = %q", skills.Player.SelectedID())
	}
	// 未学习格不能被选中
	locked := skills.IndexOf("meteor")
	if skills.Player.Select(skills.List[locked].ID) {
		t.Fatal("unlearned skill should not be selectable")
	}
	if skills.Player.SelectedID() != "plasma" {
		t.Fatal("selection changed by failed select")
	}
	if !isUsableItem("book-meteor") || !isUsableItem("MP0") || !isUsableItem("HP0") || isUsableItem("sword") {
		t.Fatal("isUsableItem mismatch")
	}
	if !isMPPotion("MP0") || isMPPotion("HP0") {
		t.Fatal("isMPPotion mismatch")
	}
}
