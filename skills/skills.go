// Package skills 定义玩家的魔法技能数据与运行时状态（已学习技能、当前选中技能、
// 冷却倒计时、魔法盾持续时间等）。所有战斗/UI 模块共享这里的唯一玩家状态。
package skills

import (
	"game/status"
	"math"
	"strings"
)

// TargetMode 描述技能的施放目标类型。
type TargetMode int

const (
	TargetMonster TargetMode = iota // 需要点击怪物作为目标
	TargetPoint                     // 朝鼠标点/方向施放（范围或落点技能）
	TargetSelf                      // 以自身为中心施放
)

const (
	ShieldDurationTicks = 600  // 魔法盾持续 10 秒
	ShieldAbsorbRatio   = 0.65 // 魔法盾吸收 65% 伤害
	HealRatio           = 0.22 // 圣光术回复最大生命的比例
	ManaPotionRatio     = 0.20 // 蓝瓶回复最大法力的比例
	BookPrefix          = "book-"
)

// Skill 是一个魔法技能的静态配置。
type Skill struct {
	ID       string
	Name     string
	Glyph    string // 图标上的单字
	Desc     string // 技能说明
	Target   TargetMode
	ManaCost int
	Cooldown int // 冷却 tick（60TPS）
	DmgMin   int
	DmgMax   int
	Range    float64 // 施法距离（自身技能为 0）
	Radius   float64 // 作用半径（单体技能为 0）
	R, G, B  float64 // 主题色（图标与特效）
}

// List 按技能选择面板中的显示顺序排列全部技能。
var List = []Skill{
	{
		ID: "lightning", Name: "雷电术", Glyph: "雷",
		Desc:   "召唤天雷劈击目标，造成 18-26 点伤害。",
		Target: TargetMonster, ManaCost: 6, Cooldown: 26,
		DmgMin: 18, DmgMax: 26, Range: 270, Radius: 46,
		R: 0.55, G: 0.86, B: 1.0,
	},
	{
		ID: "chain", Name: "连锁闪电", Glyph: "链",
		Desc:   "闪电在最多 4 个敌人之间弹射，每次弹射伤害衰减。",
		Target: TargetMonster, ManaCost: 12, Cooldown: 65,
		DmgMin: 14, DmgMax: 20, Range: 240, Radius: 140,
		R: 0.45, G: 0.82, B: 1.0,
	},
	{
		ID: "fireball", Name: "火球术", Glyph: "火",
		Desc:   "发射一枚火球，命中后爆炸并对范围内敌人造成 20-30 点伤害。",
		Target: TargetPoint, ManaCost: 8, Cooldown: 32,
		DmgMin: 20, DmgMax: 30, Range: 300, Radius: 84,
		R: 1.0, G: 0.52, B: 0.18,
	},
	{
		ID: "frostnova", Name: "冰霜新星", Glyph: "冰",
		Desc:   "以自身为中心爆发寒冰，造成 12-18 点伤害并减速敌人 50%。",
		Target: TargetSelf, ManaCost: 14, Cooldown: 95,
		DmgMin: 12, DmgMax: 18, Range: 0, Radius: 162,
		R: 0.55, G: 0.92, B: 1.0,
	},
	{
		ID: "meteor", Name: "陨石术", Glyph: "陨",
		Desc:   "在目标地点召唤陨石，短暂延迟后造成 38-52 点范围伤害。",
		Target: TargetPoint, ManaCost: 20, Cooldown: 150,
		DmgMin: 38, DmgMax: 52, Range: 260, Radius: 102,
		R: 1.0, G: 0.38, B: 0.14,
	},
	{
		ID: "plasma", Name: "等离子新星", Glyph: "星",
		Desc:   "释放等离子冲击波，对周围 195 范围内敌人造成 24-34 点伤害。",
		Target: TargetSelf, ManaCost: 18, Cooldown: 110,
		DmgMin: 24, DmgMax: 34, Range: 0, Radius: 195,
		R: 0.82, G: 0.36, B: 1.0,
	},
	{
		ID: "missiles", Name: "奥术飞弹", Glyph: "弹",
		Desc:   "射出 3 枚追踪飞弹，每枚造成 8-12 点伤害。",
		Target: TargetMonster, ManaCost: 10, Cooldown: 48,
		DmgMin: 8, DmgMax: 12, Range: 290, Radius: 0,
		R: 0.66, G: 0.58, B: 1.0,
	},
	{
		ID: "blink", Name: "闪现", Glyph: "闪",
		Desc:   "瞬间传送到 250 范围内的可通行位置。",
		Target: TargetPoint, ManaCost: 12, Cooldown: 90,
		Range: 250,
		R:     0.4, G: 0.78, B: 1.0,
	},
	{
		ID: "shield", Name: "魔法盾", Glyph: "盾",
		Desc:   "召唤等离子护盾，10 秒内吸收 65% 所受伤害。",
		Target: TargetSelf, ManaCost: 15, Cooldown: 330,
		R: 0.42, G: 0.86, B: 1.0,
	},
	{
		ID: "holylight", Name: "圣光术", Glyph: "圣",
		Desc:   "圣光沐浴自身，立即回复 22% 最大生命。",
		Target: TargetSelf, ManaCost: 16, Cooldown: 180,
		R: 1.0, G: 0.88, B: 0.5,
	},
}

var byID = map[string]*Skill{}

func init() {
	for i := range List {
		byID[List[i].ID] = &List[i]
	}
}

// Get 按技能 ID 查找技能定义。
func Get(id string) *Skill {
	return byID[id]
}

// IndexOf 返回技能在 List 中的下标，不存在返回 -1。
func IndexOf(id string) int {
	for i := range List {
		if List[i].ID == id {
			return i
		}
	}
	return -1
}

// BookName 返回学习该技能所需的技能书物品名。
func BookName(id string) string {
	return BookPrefix + id
}

// IDFromBook 从技能书物品名解析技能 ID，不是技能书时返回空字符串。
func IDFromBook(name string) string {
	if name == "book" {
		// 兼容旧版通用技能书：默认学习雷电术
		return "lightning"
	}
	if strings.HasPrefix(name, BookPrefix) {
		id := strings.TrimPrefix(name, BookPrefix)
		if Get(id) != nil {
			return id
		}
	}
	return ""
}

// IsBook 判断物品名是否为技能书。
func IsBook(name string) bool {
	return IDFromBook(name) != ""
}

// State 保存玩家当前的技能学习、选择与冷却状态。
type State struct {
	learned        map[string]bool
	selected       string
	cooldowns      map[string]int
	ShieldTicks    int
	ShieldMaxTicks int
	ShieldFlash    int
}

// Player 是当前玩家的唯一技能状态。
var Player = NewState()

// NewState 创建一份空的技能状态。
func NewState() *State {
	return &State{
		learned:   make(map[string]bool),
		cooldowns: make(map[string]int),
	}
}

// Reset 重置玩家技能状态（新开游戏或测试使用）。
func Reset() {
	Player = NewState()
}

// Tick 每次固定帧推进：冷却、魔法盾持续时间递减。
func (s *State) Tick() {
	if s == nil {
		return
	}
	for id, cd := range s.cooldowns {
		if cd <= 1 {
			delete(s.cooldowns, id)
		} else {
			s.cooldowns[id] = cd - 1
		}
	}
	if s.ShieldTicks > 0 {
		s.ShieldTicks--
	}
	if s.ShieldFlash > 0 {
		s.ShieldFlash--
	}
}

// Has 返回是否已学会指定技能。
func (s *State) Has(id string) bool {
	if s == nil {
		return false
	}
	return s.learned[id]
}

// Learn 学习技能；已学会或技能不存在返回 false。首个学会的技能会自动选中。
func (s *State) Learn(id string) bool {
	if s == nil || Get(id) == nil || s.learned[id] {
		return false
	}
	s.learned[id] = true
	if s.selected == "" {
		s.selected = id
	}
	return true
}

// Select 切换当前选中的魔法技能（必须已学会）。
func (s *State) Select(id string) bool {
	if s == nil || !s.learned[id] {
		return false
	}
	s.selected = id
	return true
}

// SelectedID 返回当前选中的技能 ID（未选择返回空）。
func (s *State) SelectedID() string {
	if s == nil {
		return ""
	}
	return s.selected
}

// Selected 返回当前选中的技能定义（未学习任何技能返回 nil）。
func (s *State) Selected() *Skill {
	if s == nil {
		return nil
	}
	return Get(s.selected)
}

// Learned 返回已学会的技能（保持 List 顺序）。
func (s *State) Learned() []*Skill {
	res := make([]*Skill, 0, len(s.learned))
	for i := range List {
		if s.learned[List[i].ID] {
			res = append(res, &List[i])
		}
	}
	return res
}

// LearnedCount 返回已学会的技能数量。
func (s *State) LearnedCount() int {
	if s == nil {
		return 0
	}
	return len(s.learned)
}

// Cooldown 返回技能剩余冷却 tick。
func (s *State) Cooldown(id string) int {
	if s == nil {
		return 0
	}
	return s.cooldowns[id]
}

// CanCast 检查技能当前是否可以施放，不可施放时返回原因：
// "not_learned" / "cooldown" / "mana"。
func (s *State) CanCast(id string) (bool, string) {
	sk := Get(id)
	if sk == nil || s == nil || !s.learned[id] {
		return false, "not_learned"
	}
	if s.cooldowns[id] > 0 {
		return false, "cooldown"
	}
	if status.Config.PlayerMP < sk.ManaCost {
		return false, "mana"
	}
	return true, ""
}

// TrySpend 校验并扣除法力、进入冷却。返回 false 时 reason 说明原因。
func (s *State) TrySpend(id string) (bool, string) {
	if ok, reason := s.CanCast(id); !ok {
		return false, reason
	}
	sk := Get(id)
	status.Config.PlayerMP -= sk.ManaCost
	if status.Config.PlayerMP < 0 {
		status.Config.PlayerMP = 0
	}
	if sk.Cooldown > 0 {
		s.cooldowns[id] = sk.Cooldown
	}
	return true, ""
}

// AddShield 刷新魔法盾持续时间。
func (s *State) AddShield(ticks int) {
	if s == nil || ticks <= 0 {
		return
	}
	s.ShieldTicks = ticks
	s.ShieldMaxTicks = ticks
	s.ShieldFlash = 12
}

// ShieldActive 返回魔法盾是否生效中。
func (s *State) ShieldActive() bool {
	return s != nil && s.ShieldTicks > 0
}

// AbsorbDamage 结算魔法盾：生效时吸收部分伤害并返回玩家实际受到的伤害。
func (s *State) AbsorbDamage(dmg int) (taken int, absorbed int) {
	if s == nil || s.ShieldTicks <= 0 || dmg <= 0 {
		return dmg, 0
	}
	absorbed = int(math.Ceil(float64(dmg) * ShieldAbsorbRatio))
	taken = dmg - absorbed
	if taken < 1 {
		taken = 1
		absorbed = dmg - taken
	}
	s.ShieldFlash = 8
	return taken, absorbed
}

// UnlearnedIDs 返回所有尚未学会的技能 ID（供怪物掉落技能书使用）。
func (s *State) UnlearnedIDs() []string {
	pool := make([]string, 0, len(List))
	for i := range List {
		if !s.learned[List[i].ID] {
			pool = append(pool, List[i].ID)
		}
	}
	return pool
}
