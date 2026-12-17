package layout

import (
	"game/status"
	"testing"
)

func TestHPGlobeDoubleClickHeal(t *testing.T) {
	cfg := status.Config
	cfg.PlayerMaxHP, cfg.PlayerHP = 100, 50
	cfg.PlayerDead = false

	u := &UI{}
	// 首次点击只记录时间，不回血
	u.tick = 100
	u.doubleClickHPGlobe()
	if cfg.PlayerHP != 50 {
		t.Fatalf("single click should not heal, hp=%d", cfg.PlayerHP)
	}
	// 间隔内第二次点击回血
	u.tick = 110
	u.doubleClickHPGlobe()
	if cfg.PlayerHP != 58 {
		t.Fatalf("double click should heal 8%% of max HP (100 -> 58), got %d", cfg.PlayerHP)
	}
	// 连点第三次不应立刻再回血
	u.tick = 112
	u.doubleClickHPGlobe()
	if cfg.PlayerHP != 58 {
		t.Fatalf("third click should not heal again, hp=%d", cfg.PlayerHP)
	}
	// 再次双击可继续回血且不超过上限
	u.tick = 200
	u.doubleClickHPGlobe()
	u.tick = 205
	u.doubleClickHPGlobe()
	if cfg.PlayerHP != 66 {
		t.Fatalf("second double click should heal to 66, got %d", cfg.PlayerHP)
	}
	cfg.PlayerHP = 99
	u.tick = 300
	u.doubleClickHPGlobe()
	u.tick = 302
	u.doubleClickHPGlobe()
	if cfg.PlayerHP != cfg.PlayerMaxHP {
		t.Fatalf("heal should clamp to max HP, got %d", cfg.PlayerHP)
	}
	// 满血与阵亡不回血
	u.hpHealText = ""
	u.tick = 400
	u.doubleClickHPGlobe()
	u.tick = 402
	u.doubleClickHPGlobe()
	if cfg.PlayerHP != cfg.PlayerMaxHP || u.hpHealText != "生命已满" {
		t.Fatalf("full hp should show hint, text=%q hp=%d", u.hpHealText, cfg.PlayerHP)
	}
	cfg.PlayerHP, cfg.PlayerDead = 30, true
	u.tick = 500
	u.doubleClickHPGlobe()
	u.tick = 502
	u.doubleClickHPGlobe()
	if cfg.PlayerHP != 30 {
		t.Fatalf("dead player should not heal, hp=%d", cfg.PlayerHP)
	}
}

func TestHPGlobeHitRect(t *testing.T) {
	u := &UI{}
	if !u.pointOverHPGlobe(68, 427) {
		t.Fatal("globe center should hit")
	}
	if u.pointOverHPGlobe(200, 427) {
		t.Fatal("point far right should miss")
	}
}

func TestConsumeHPPotion(t *testing.T) {
	cfg := status.Config
	cfg.PlayerMaxHP, cfg.PlayerHP = 100, 40
	cfg.PlayerDead = false

	u := &UI{tick: 200}
	if !u.consumeHPPotion(500, 300) {
		t.Fatal("drinking potion at non-full HP should succeed")
	}
	if cfg.PlayerHP != 48 {
		t.Fatalf("potion should heal 8%% of max HP (40 -> 48), got %d", cfg.PlayerHP)
	}
	if u.hpHealText != "+8" || u.hpHealUntil != 245 || u.hpHealX != 500 || u.hpHealY != 282 {
		t.Fatalf("unexpected heal feedback: text=%q until=%d x=%d y=%d", u.hpHealText, u.hpHealUntil, u.hpHealX, u.hpHealY)
	}
	// 接近满血时只补到上限
	cfg.PlayerHP = 96
	if !u.consumeHPPotion(500, 300) || cfg.PlayerHP != 100 {
		t.Fatalf("potion heal should clamp to max HP, got %d", cfg.PlayerHP)
	}
	// 满血不消耗
	u.hpHealText = ""
	if u.consumeHPPotion(500, 300) {
		t.Fatal("full HP should not consume potion")
	}
	if u.hpHealText != "生命已满" {
		t.Fatalf("full HP should hint, got %q", u.hpHealText)
	}
	// 阵亡不消耗
	cfg.PlayerHP, cfg.PlayerDead = 20, true
	if u.consumeHPPotion(500, 300) || cfg.PlayerHP != 20 {
		t.Fatalf("dead player should not consume potion, hp=%d", cfg.PlayerHP)
	}
}
