package skills

import (
	"game/status"
	"testing"
)

func resetState() {
	Reset()
	status.Config.PlayerMaxMP = 100
	status.Config.PlayerMP = 100
}

func TestSkillList(t *testing.T) {
	if len(List) != 10 {
		t.Fatalf("expected 10 skills, got %d", len(List))
	}
	seen := map[string]bool{}
	for _, sk := range List {
		if sk.ID == "" || sk.Name == "" || sk.Glyph == "" || sk.Desc == "" {
			t.Fatalf("skill has empty field: %+v", sk)
		}
		if seen[sk.ID] {
			t.Fatalf("duplicate skill id %q", sk.ID)
		}
		seen[sk.ID] = true
		if Get(sk.ID) == nil {
			t.Fatalf("Get(%q) returned nil", sk.ID)
		}
		if IndexOf(sk.ID) < 0 {
			t.Fatalf("IndexOf(%q) < 0", sk.ID)
		}
		if sk.ID != "blink" && sk.ID != "shield" && sk.ID != "holylight" && sk.DmgMax <= 0 {
			t.Fatalf("damage skill %q should have positive damage", sk.ID)
		}
	}
	for _, id := range []string{"lightning", "shield", "meteor", "plasma", "blink"} {
		if Get(id) == nil {
			t.Fatalf("required skill %q missing", id)
		}
	}
	if IndexOf("nope") != -1 || Get("nope") != nil {
		t.Fatal("unknown skill should not resolve")
	}
}

func TestBookNames(t *testing.T) {
	if got := BookName("shield"); got != "book-shield" {
		t.Fatalf("BookName = %q", got)
	}
	if got := IDFromBook("book-shield"); got != "shield" {
		t.Fatalf("IDFromBook = %q", got)
	}
	if got := IDFromBook("book"); got != "lightning" {
		t.Fatalf("legacy book should map to lightning, got %q", got)
	}
	if IDFromBook("book-unknown") != "" || IDFromBook("HP0") != "" || IDFromBook("book-") != "" {
		t.Fatal("non-skill-book names should return empty")
	}
	if !IsBook("book-meteor") || IsBook("sword") {
		t.Fatal("IsBook mismatch")
	}
}

func TestLearnAndSelect(t *testing.T) {
	resetState()
	s := Player
	if s.Learn("nope") {
		t.Fatal("learning unknown skill should fail")
	}
	if s.SelectedID() != "" || s.Selected() != nil {
		t.Fatal("no skill should be selected initially")
	}
	if !s.Learn("lightning") {
		t.Fatal("learn lightning failed")
	}
	if s.SelectedID() != "lightning" {
		t.Fatalf("first learned skill should auto-select, got %q", s.SelectedID())
	}
	if s.Learn("lightning") {
		t.Fatal("learning the same skill twice should fail")
	}
	if !s.Learn("meteor") || s.SelectedID() != "lightning" {
		t.Fatal("learning another skill must not change selection")
	}
	if s.Select("shield") {
		t.Fatal("selecting unlearned skill should fail")
	}
	if !s.Select("meteor") || s.SelectedID() != "meteor" || s.Selected().Name != "陨石术" {
		t.Fatalf("select meteor failed: %q", s.SelectedID())
	}
	if s.LearnedCount() != 2 {
		t.Fatalf("LearnedCount = %d", s.LearnedCount())
	}
	learned := s.Learned()
	if len(learned) != 2 || learned[0].ID != "lightning" || learned[1].ID != "meteor" {
		t.Fatalf("Learned should keep List order: %+v", learned)
	}
	un := s.UnlearnedIDs()
	if len(un) != 8 {
		t.Fatalf("UnlearnedIDs len = %d", len(un))
	}
	for _, id := range un {
		if id == "lightning" || id == "meteor" {
			t.Fatalf("learned skill %q should not be in unlearned pool", id)
		}
	}
}

func TestManaCostAndCooldown(t *testing.T) {
	resetState()
	s := Player
	if ok, reason := s.TrySpend("lightning"); ok || reason != "not_learned" {
		t.Fatalf("unlearned cast: ok=%v reason=%q", ok, reason)
	}
	s.Learn("lightning")
	s.Learn("meteor")

	ok, reason := s.TrySpend("lightning")
	if !ok || reason != "" {
		t.Fatalf("cast lightning failed: %q", reason)
	}
	if status.Config.PlayerMP != 94 {
		t.Fatalf("lightning should cost 6 MP, left %d", status.Config.PlayerMP)
	}
	if cd := s.Cooldown("lightning"); cd != 26 {
		t.Fatalf("lightning cooldown = %d", cd)
	}
	if ok, reason := s.TrySpend("lightning"); ok || reason != "cooldown" {
		t.Fatalf("cast during cooldown should fail: ok=%v reason=%q", ok, reason)
	}
	if status.Config.PlayerMP != 94 {
		t.Fatal("failed cast must not spend mana")
	}

	// 冷却随 Tick 递减，结束后可再次施放
	for i := 0; i < 25; i++ {
		s.Tick()
	}
	if cd := s.Cooldown("lightning"); cd != 1 {
		t.Fatalf("cooldown after 25 ticks = %d", cd)
	}
	if ok, reason := s.CanCast("lightning"); ok || reason != "cooldown" {
		t.Fatalf("still on cooldown: ok=%v reason=%q", ok, reason)
	}
	s.Tick()
	if s.Cooldown("lightning") != 0 {
		t.Fatal("cooldown should be cleared after 26 ticks")
	}
	if ok, _ := s.CanCast("lightning"); !ok {
		t.Fatal("lightning should be castable after cooldown")
	}

	// 法力不足无法释放
	status.Config.PlayerMP = 19
	if ok, reason := s.TrySpend("meteor"); ok || reason != "mana" {
		t.Fatalf("insufficient mana: ok=%v reason=%q", ok, reason)
	}
	if status.Config.PlayerMP != 19 || s.Cooldown("meteor") != 0 {
		t.Fatalf("failed cast changed state: mp=%d cd=%d", status.Config.PlayerMP, s.Cooldown("meteor"))
	}
	status.Config.PlayerMP = 20
	if ok, reason := s.TrySpend("meteor"); !ok || reason != "" {
		t.Fatalf("cast meteor with exact mana failed: %q", reason)
	}
	if status.Config.PlayerMP != 0 {
		t.Fatalf("meteor should cost 20 MP, left %d", status.Config.PlayerMP)
	}
}

func TestShieldAbsorbAndExpire(t *testing.T) {
	resetState()
	s := Player
	if taken, absorbed := s.AbsorbDamage(20); taken != 20 || absorbed != 0 {
		t.Fatalf("no shield: taken=%d absorbed=%d", taken, absorbed)
	}
	s.AddShield(ShieldDurationTicks)
	if !s.ShieldActive() || s.ShieldTicks != 600 || s.ShieldMaxTicks != 600 {
		t.Fatalf("shield not active after AddShield: ticks=%d", s.ShieldTicks)
	}
	taken, absorbed := s.AbsorbDamage(20)
	if absorbed != 13 || taken != 7 {
		t.Fatalf("shield absorb 65%% of 20: taken=%d absorbed=%d", taken, absorbed)
	}
	if taken, absorbed := s.AbsorbDamage(1); taken != 1 || absorbed != 0 {
		t.Fatalf("small hit should be fully taken: taken=%d absorbed=%d", taken, absorbed)
	}
	for i := 0; i < ShieldDurationTicks; i++ {
		s.Tick()
	}
	if s.ShieldActive() || s.ShieldTicks != 0 {
		t.Fatalf("shield should expire after %d ticks, left %d", ShieldDurationTicks, s.ShieldTicks)
	}
	if taken, absorbed := s.AbsorbDamage(20); taken != 20 || absorbed != 0 {
		t.Fatalf("expired shield should not absorb: taken=%d absorbed=%d", taken, absorbed)
	}
	// 重复施放刷新持续时间
	s.AddShield(600)
	for i := 0; i < 300; i++ {
		s.Tick()
	}
	s.AddShield(ShieldDurationTicks)
	if s.ShieldTicks != 600 {
		t.Fatalf("AddShield should refresh duration, got %d", s.ShieldTicks)
	}
}
