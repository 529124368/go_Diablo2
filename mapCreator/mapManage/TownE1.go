package mapManage

import (
	"embed"
	"errors"
	"fmt"
	"game/baseClass"
	"game/controller"
	"game/fonts"
	"game/layout"
	"game/mapCreator/dat"
	"game/mapCreator/ds1"
	"game/mapCreator/dt1"
	"game/mapCreator/mapManage/monster"
	"game/mapCreator/mapManage/npc"
	"game/maps"
	"game/skills"
	"game/status"
	"game/storage"
	"game/tools"
	"image/color"
	"math"
	"math/rand"
	"strconv"
	"strings"

	"github.com/OpenDiablo2/OpenDiablo2/d2common/d2enum"
	"github.com/hajimehoshi/ebiten/v2"
)

var Scale float64 = 1

type postion struct {
	x float64
	y float64
}

// 地面掉落物品
type groundItem struct {
	id       int
	name     string
	pos      postion // 物品落点中心的世界坐标（绘制时加相机偏移）
	anim     int     // 掉落动画帧 0..16
	dropping bool    // 是否仍在播放掉落动画
}

// 战斗飘字（伤害数字 / 击杀 / 提示）
type floatText struct {
	x, y        float64 // 世界坐标（文字中心）
	text        string
	ttl, maxTtl int
	r, g, b     float64
	large       bool
}

// 等待重生的怪物
type impRespawn struct {
	x, y float64
	at   int // 重生的 tick
}

const (
	groundAnimEnd       = 16
	groundPickupRange   = 95.0
	groundLabelToastTtl = 60
	groundNameGap       = 10.0 // 物品名称标签与闪光点之间的间距
	groundPickupRadius  = 28.0 // 鼠标点选/悬停地面物品的判定半径
	groundNameBoxH      = 15.0 // 名称标签高度
	impRespawnTicks     = 1200 // 红色小鬼死亡后 20 秒重生
	reviveDelayTick     = 180  // 玩家阵亡后 3 秒复活（与 human 包保持一致）

	// 玩家脚底相对锚点的偏移（与 human 包的 footOffsetX/Y 保持一致）
	playerFootOffX = -3.0
	playerFootOffY = 30.0
)

// playerFoot 把玩家锚点换算为脚底世界坐标。
func playerFoot(px, py float64) (float64, float64) {
	return px + playerFootOffX, py + playerFootOffY
}

// 红色小鬼普通掉落物品表（技能书按几率单独掉落）
var impDrops = []string{"HP0", "HP0", "MP0", "MP0", "MP0", "ring", "blet", "dun", "sword-1", "body-4", "shose", "neck"}

type TownE1 struct {
	baseClass.MapBase                 //继承
	anmiList          []*ebiten.Image //火把动画图集
	wayList           []*ebiten.Image //瞬间移动动画图集
	huodui            []*ebiten.Image //火堆动画图集
	dropItemsList     []*groundItem   //掉落物品一览
	floatTexts        []*floatText    //战斗飘字
	impRespawns       []impRespawn    //等待重生的红色小鬼
	nextDropID        int
	nextMonsterID     int
	op                []*ebiten.DrawImageOptions
	xyPos             [17]postion
	bag               *storage.Bag
	NPCAI             [4]*npc.NpcAI        //AI NPC
	MonsterAI         []*monster.MonsterAI //AI Monster

	playerX, playerY float64 // 玩家锚点世界坐标（由引擎 Update 传入）
	mouseX, mouseY   int
	hoverItemID      int
	toastMsg         string
	toastTicks       int
	tick             int
	hudWhite         *ebiten.Image
	rectOp           ebiten.DrawImageOptions

	// 技能特效
	skillVfx     []*skillVfx
	projectiles  []*skillProjectile
	meteors      []*meteorStrike
	plasmaShader *ebiten.Shader
	shaderTried  bool
}

func NewE1(images *embed.FS, b *storage.Bag, f *fonts.FontBase) *TownE1 {
	a := &TownE1{
		anmiList:      make([]*ebiten.Image, 0, 20),
		wayList:       make([]*ebiten.Image, 0, 15),
		huodui:        make([]*ebiten.Image, 0, 20),
		dropItemsList: make([]*groundItem, 0, 8),
		floatTexts:    make([]*floatText, 0, 16),
		impRespawns:   make([]impRespawn, 0, 8),
		op:            make([]*ebiten.DrawImageOptions, 0, 17),
		bag:           b,
		hudWhite:      ebiten.NewImage(1, 1),
	}
	a.hudWhite.Fill(color.White)
	a.Fonts = f
	a.Image = images
	return a
}

// 加载动画资源
func (t *TownE1) LoadAnm() {
	//#######################加载静态物品
	t.LoadXyList()
	//写入缓存
	var pa strings.Builder
	for i := 0; i < 20; i++ {
		pa.Reset()
		pa.WriteString(tools.ObjectPath)
		pa.WriteString("/fire/frame_")
		pa.WriteString(strconv.Itoa(i))
		pa.WriteString(".png")
		o, _ := t.Image.ReadFile(pa.String())
		t.anmiList = append(t.anmiList, tools.GetEbitenImage(o))
		pa.Reset()
		pa.WriteString(tools.ObjectPath)
		pa.WriteString("/huodui/frame_")
		pa.WriteString(strconv.Itoa(i))
		pa.WriteString(".png")
		o, _ = t.Image.ReadFile(pa.String())
		t.huodui = append(t.huodui, tools.GetEbitenImage(o))
	}
	for i := 0; i < 15; i++ {
		pa.Reset()
		pa.WriteString(tools.ObjectPath)
		pa.WriteString("/waypoint/frame_")
		pa.WriteString(strconv.Itoa(i))
		pa.WriteString(".png")
		o, _ := t.Image.ReadFile(pa.String())
		t.wayList = append(t.wayList, tools.GetEbitenImage(o))

	}
	//########################加载NPC
	//设置NPC DC
	t.NPCAI[0] = npc.NewPlayerAI(4580, 2041, 0, 0, t.Image)
	t.NPCAI[0].LoadImages("DC", "/NPC/", 1)
	aiPath := make([]npc.AIEndPoint, 0, 3)
	aiPath = append(aiPath, npc.AIEndPoint{X: 4674, Y: 1999, Dir: 2})
	aiPath = append(aiPath, npc.AIEndPoint{X: 4780, Y: 2041, Dir: 3})
	aiPath = append(aiPath, npc.AIEndPoint{X: 4580, Y: 2041, Dir: 5})
	t.NPCAI[0].SetAIPath(aiPath, 100)
	// //设置NPC PS
	t.NPCAI[1] = npc.NewPlayerAI(6003, 2048, 0, 4, t.Image)
	t.NPCAI[1].LoadImages("PS", "/NPC/", 1)
	aiPath = make([]npc.AIEndPoint, 0, 2)
	aiPath = append(aiPath, npc.AIEndPoint{X: 6200, Y: 2048, Dir: tools.CaluteDir(tools.CaluteDirAtan2(6003, 2048, 6200, 2048))})
	aiPath = append(aiPath, npc.AIEndPoint{X: 6003, Y: 2048, Dir: tools.CaluteDir(tools.CaluteDirAtan2(6200, 2048, 6003, 2048))})
	t.NPCAI[1].SetAIPath(aiPath, 100)

	// //设置NPC RC
	t.NPCAI[2] = npc.NewPlayerAI(4799, 1702, 0, 4, t.Image)
	t.NPCAI[2].LoadImages("RC", "/NPC/", 1)
	aiPath = make([]npc.AIEndPoint, 0, 4)
	aiPath = append(aiPath, npc.AIEndPoint{X: 4980, Y: 1758, Dir: 3})
	aiPath = append(aiPath, npc.AIEndPoint{X: 4892, Y: 1867, Dir: 0})
	aiPath = append(aiPath, npc.AIEndPoint{X: 4728, Y: 1812, Dir: 1})
	aiPath = append(aiPath, npc.AIEndPoint{X: 4799, Y: 1702, Dir: 2})
	t.NPCAI[2].SetAIPath(aiPath, 100)
	// //设置NPC GH
	t.NPCAI[3] = npc.NewPlayerAI(3226, 1914, 0, 3, t.Image)
	t.NPCAI[3].LoadImages("GH", "/NPC/", 1)
	aiPath = make([]npc.AIEndPoint, 0, 4)
	aiPath = append(aiPath, npc.AIEndPoint{X: 3424, Y: 1914, Dir: 7})
	aiPath = append(aiPath, npc.AIEndPoint{X: 3360, Y: 2033, Dir: 0})
	aiPath = append(aiPath, npc.AIEndPoint{X: 3290, Y: 1849, Dir: 1})
	aiPath = append(aiPath, npc.AIEndPoint{X: 3226, Y: 1914, Dir: 0})
	t.NPCAI[3].SetAIPath(aiPath, 100)

	//########################加载Monster：红色小鬼（可战斗、可被击杀、会反击玩家）
	// 出生点使用可通行地砖的锚点坐标（锚点 = 地砖世界坐标 + (110, -70)）。
	// 前几个围绕玩家出生点 (5280,1880) 布置，其余在城镇广场附近游荡。
	t.MonsterAI = t.MonsterAI[:0]
	impSpawns := [][2]float64{
		{5070, 1890}, // tile(35,14) 西北方向第一只，走近即触发战斗
		{5390, 2050}, // tile(39,14) 东南方向
		{5070, 1810}, // tile(34,13)
		{4910, 1810}, // tile(33,14)
		{4910, 1890}, // tile(34,15)
		{5310, 2090}, // tile(39,15)
		{4990, 2090}, // tile(37,17)
		{5550, 2130}, // tile(41,14)
	}
	for _, sp := range impSpawns {
		t.spawnImp(sp[0], sp[1])
	}
}

// spawnImp 在指定锚点生成一只红色小鬼，并赋予其战斗属性。
func (t *TownE1) spawnImp(x, y float64) *monster.MonsterAI {
	m := monster.NewMonsterAI(x, y, tools.IDLE, 4, t.Image)
	// 第一只加载图集，其余共享同一份图集，避免重复占用显存
	if len(t.MonsterAI) > 0 && t.MonsterAI[0] != nil {
		m.RepeatedImages(t.MonsterAI[0].Plist_sheet, t.MonsterAI[0].Plist_png)
	} else {
		m.LoadImages("FC", "/monster/", 1)
	}
	m.SetupRedImp()
	t.nextMonsterID++
	m.SetID(t.nextMonsterID)
	t.MonsterAI = append(t.MonsterAI, m)
	return m
}

// 加载动画坐标
func (t *TownE1) LoadXyList() {
	syList := [17]string{
		"21,23", "23,21", "22,16", "21,11", "24,9", "27,13", "33,11", "34,7", "38,8", "41,9", "44,7", "41,12", "46,17", "46,14", "43,25", "35,10", "31,16",
	}
	for i, k := range syList {
		re := strings.Split(k, ",")
		x, _ := strconv.Atoi(re[0])
		y, _ := strconv.Atoi(re[1])
		xx, yy, _ := t.GetCellXY(x, y)
		t.xyPos[i].x = xx
		t.xyPos[i].y = yy
		opr := &ebiten.DrawImageOptions{}
		opr.GeoM.Translate(xx, yy)
		opr.GeoM.Scale(Scale, Scale)
		t.op = append(t.op, opr)
	}
}

// footWalkable 判断脚底世界坐标所在格是否可通行。
func (t *TownE1) footWalkable(fx, fy float64) bool {
	tx, ty := tools.GetFloorPositionAt(fx, fy)
	w, h := status.Config.ReadMapSizeWidth, status.Config.ReadMapSizeHeight
	if tx < 0 || ty < 0 || tx >= w || ty >= h {
		return false
	}
	return t.GetBlock1Aera(tx, ty) || t.GetBlock1AeraUpdate(tx, ty)
}

// Update 固定 60TPS 更新地图对象：NPC/怪物 AI 与战斗、地面掉落动画、拾取交互、战斗飘字与地图缓存清理。
func (t *TownE1) Update(mx, my int, playerX, playerY float64) {
	t.mouseX, t.mouseY = mx, my
	t.playerX, t.playerY = playerX, playerY
	t.tick++
	if t.toastTicks > 0 {
		t.toastTicks--
	}
	// 技能冷却与魔法盾持续时间按固定帧递减
	skills.Player.Tick()
	// 定期清理视野外的地图图片缓存（主线程执行，避免并发读写）
	if t.tick%900 == 0 {
		t.ClearMap()
	}

	// NPC 固定帧更新
	for _, v := range t.NPCAI {
		if v != nil {
			v.Update()
		}
	}

	// 玩家脚底世界坐标（与 human 包保持一致）
	footX, footY := playerFoot(playerX, playerY)

	// 怪物更新（追击 / 攻击玩家 / 受击 / 死亡淡出）
	alive := t.MonsterAI[:0]
	for _, v := range t.MonsterAI {
		if v == nil {
			continue
		}
		if !v.IsDead() || !v.Removable() {
			v.Update(footX, footY, status.Config.PlayerDead, t.footWalkable, t.hurtPlayer)
		}
		if v.Removable() {
			hx, hy := v.Home()
			t.impRespawns = append(t.impRespawns, impRespawn{x: hx, y: hy, at: t.tick + impRespawnTicks})
			continue
		}
		alive = append(alive, v)
	}
	t.MonsterAI = alive

	// 小鬼重生（玩家离出生点较远时才刷新）
	for i := 0; i < len(t.impRespawns); i++ {
		r := t.impRespawns[i]
		if t.tick < r.at {
			continue
		}
		if math.Hypot(r.x-playerX, r.y-playerY) < 240 {
			r.at = t.tick + 60
			t.impRespawns[i] = r
			continue
		}
		t.spawnImp(r.x, r.y)
		t.impRespawns = append(t.impRespawns[:i], t.impRespawns[i+1:]...)
		i--
	}

	// 掉落动画推进
	for _, it := range t.dropItemsList {
		if it.dropping {
			it.anim++
			if it.anim >= groundAnimEnd {
				it.anim = groundAnimEnd
				it.dropping = false
			}
		}
	}

	// 战斗飘字推进
	if len(t.floatTexts) > 0 {
		dst := t.floatTexts[:0]
		for _, ft := range t.floatTexts {
			ft.ttl--
			if ft.ttl <= 0 {
				continue
			}
			ft.y -= 0.7
			dst = append(dst, ft)
		}
		for i := len(dst); i < len(t.floatTexts); i++ {
			t.floatTexts[i] = nil
		}
		t.floatTexts = dst
	}

	// 技能特效、投射物与陨石推进
	t.updateSkillEffects()

	// 地面物品悬停与拾取
	mwx := float64(mx) - status.Config.CamerOffsetX
	mwy := float64(my) - status.Config.CamerOffsetY

	var hover *groundItem
	t.hoverItemID = 0
	if !status.Config.IsTakeItem && !status.Config.PointerOverUI {
		bestDist := math.MaxFloat64
		for _, it := range t.dropItemsList {
			if it.dropping {
				continue
			}
			cx, cy := it.pos.x, it.pos.y
			// 鼠标落在闪光点附近或名称标签上都可拾取，取离鼠标最近的一个
			inPoint := math.Hypot(cx-mwx, cy-mwy) <= groundPickupRadius
			lx, ly, lw, lh := t.groundLabelBox(it)
			inLabel := mwx >= lx && mwx <= lx+lw && mwy >= ly && mwy <= ly+lh
			if !inPoint && !inLabel {
				continue
			}
			if math.Hypot(cx-footX, cy-footY) > groundPickupRange {
				continue
			}
			d := math.Hypot(cx-mwx, cy-mwy)
			if d < bestDist {
				bestDist = d
				hover = it
			}
		}
		if hover != nil {
			t.hoverItemID = hover.id
			layout.ChangeMouseicon(1)
			if controller.MouseOnceLeftPress() && !status.Config.ClickHandled {
				status.Config.ClickHandled = true
				if t.bag != nil && t.bag.InsertBag(hover.name) {
					t.removeGroundItem(hover.id)
					t.hoverItemID = 0
					layout.ChangeMouseicon(2)
				} else {
					t.showToast("背包已满")
				}
			}
		} else {
			layout.ChangeMouseicon(2)
		}
	}
}

// GroundItemCount 返回当前地面掉落物数量（供测试/调试使用）。
func (t *TownE1) GroundItemCount() int { return len(t.dropItemsList) }

func (t *TownE1) showToast(msg string) {
	t.toastMsg = msg
	t.toastTicks = groundLabelToastTtl
}

// ShowToast 实现 MapInterface：在屏幕顶部显示一条短提示。
func (t *TownE1) ShowToast(msg string) {
	t.showToast(msg)
}

func (t *TownE1) removeGroundItem(id int) {
	dst := t.dropItemsList[:0]
	for _, it := range t.dropItemsList {
		if it.id != id {
			dst = append(dst, it)
		}
	}
	for i := len(dst); i < len(t.dropItemsList); i++ {
		t.dropItemsList[i] = nil
	}
	t.dropItemsList = dst
}

// StartDropItem 在玩家脚边生成一件掉落物（带落地动画），自动避开障碍和已有物品。
func (t *TownE1) StartDropItem(name string) {
	fx, fy := playerFoot(t.playerX, t.playerY)
	t.StartDropItemAt(name, fx, fy)
}

// StartDropItemAt 在指定脚底世界坐标 (baseX,baseY) 附近生成掉落物：
// 优先选择脚边一圈偏移点，都不可用则以所在格为中心逐圈找可通行且不重叠的落点。
func (t *TownE1) StartDropItemAt(name string, baseX, baseY float64) {
	// 优先在落点周围的几个偏移点（相对脚底，向画面下方/两侧散开）
	offsets := [][2]float64{
		{0, 46}, {32, 30}, {-32, 30}, {46, 10}, {-46, 10},
		{0, 72}, {58, 46}, {-58, 46}, {24, 58}, {-24, 58},
	}
	overlaps := func(cx, cy float64) bool {
		for _, it := range t.dropItemsList {
			if math.Hypot(it.pos.x-cx, it.pos.y-cy) < 30 {
				return true
			}
		}
		return false
	}
	var chosenX, chosenY float64
	found := false
	for _, off := range offsets {
		cx, cy := baseX+off[0], baseY+off[1]
		if t.footWalkable(cx, cy) && !overlaps(cx, cy) {
			chosenX, chosenY = cx, cy
			found = true
			break
		}
	}
	if !found {
		// 兜底：以落点所在格为中心向外逐圈找可通行且不重叠的格子
		ptx, pty := tools.GetFloorPositionAt(baseX, baseY)
		for r := 1; r <= 4 && !found; r++ {
			for dy := -r; dy <= r && !found; dy++ {
				for dx := -r; dx <= r && !found; dx++ {
					if absInt(dx) != r && absInt(dy) != r {
						continue
					}
					tx, ty := ptx+dx, pty+dy
					if tx < 0 || ty < 0 || tx >= status.Config.ReadMapSizeWidth || ty >= status.Config.ReadMapSizeHeight {
						continue
					}
					if !(t.GetBlock1Aera(tx, ty) || t.GetBlock1AeraUpdate(tx, ty)) {
						continue
					}
					cx, cy := tools.TileToWorld(tx, ty)
					if overlaps(cx, cy) {
						continue
					}
					chosenX, chosenY = cx, cy
					found = true
				}
			}
		}
	}
	if !found {
		chosenX, chosenY = baseX, baseY+46
	}
	t.nextDropID++
	it := &groundItem{
		id:       t.nextDropID,
		name:     name,
		pos:      postion{x: chosenX, y: chosenY},
		anim:     0,
		dropping: true,
	}
	t.dropItemsList = append(t.dropItemsList, it)
}

// ---------- 战斗模块 ----------

// hurtPlayer 红色小鬼命中玩家时调用：扣血、受击闪烁、飘字，血量归零则阵亡。
func (t *TownE1) hurtPlayer(dmg int) {
	if status.Config.PlayerDead {
		return
	}
	if dmg < 1 {
		dmg = 1
	}
	fx, fy := playerFoot(t.playerX, t.playerY)
	// 魔法盾：吸收大部分伤害并反馈
	if taken, absorbed := skills.Player.AbsorbDamage(dmg); absorbed > 0 {
		dmg = taken
		t.spawnFloat(fx, fy-94, "护盾 -"+strconv.Itoa(absorbed), 0.55, 0.86, 1.0, false)
	}
	status.Config.PlayerHP -= dmg
	status.Config.PlayerHurtFlash = 10
	t.spawnFloat(fx, fy-78, "-"+strconv.Itoa(dmg), 1.0, 0.36, 0.3, false)
	if status.Config.PlayerHP <= 0 {
		status.Config.PlayerHP = 0
		status.Config.PlayerDead = true
		status.Config.ReviveTicks = reviveDelayTick
		t.spawnFloat(fx, fy-96, "你被击败了", 1.0, 0.3, 0.25, true)
	}
}

// PlayerAttack 结算一次玩家近战攻击。
// 普通攻击：命中正面扇形范围内、距离 108 以内的所有怪物；
// 技能（战吼）：命中以自身为圆心、半径 155 内的所有怪物，伤害更高。
// px,py 为玩家锚点；aimX,aimY 为瞄准的世界坐标。
func (t *TownE1) PlayerAttack(px, py, aimX, aimY float64, skill bool) {
	footX, footY := playerFoot(px, py)
	ax, ay := aimX-footX, aimY-footY
	al := math.Hypot(ax, ay)
	if al > 1e-6 {
		ax /= al
		ay /= al
	} else {
		al = 0
	}
	const meleeRange = 120.0
	hitAny := false
	for _, m := range t.MonsterAI {
		if m == nil || m.IsDead() {
			continue
		}
		mx, my := m.FootX(), m.FootY()
		dx, dy := mx-footX, my-footY
		d := math.Hypot(dx, dy)
		if skill {
			if d > 160 {
				continue
			}
		} else {
			if d > meleeRange {
				continue
			}
			// 正面扇形判定（约 ±90°），避免背后的怪也被砍到
			if al > 0 && d > 1 {
				if (dx*ax+dy*ay)/d < 0.0 {
					continue
				}
			}
		}
		dmg := 14 + rand.Intn(9)
		if skill {
			dmg = 30 + rand.Intn(12)
		}
		dead := m.TakeDamage(dmg)
		hitAny = true
		t.spawnFloat(mx, my-88, "-"+strconv.Itoa(dmg), 1.0, 0.86, 0.36, dead)
		if dead {
			t.onMonsterKilled(m)
		}
	}
	if skill && hitAny {
		t.spawnFloat(footX, footY-104, "战吼!", 1.0, 0.9, 0.5, true)
	}
}

// onMonsterKilled 怪物被击杀：飘字并在其脚下掉落一件随机物品（可被拾取）。
// 有约 38% 的几率掉落一本尚未学会的技能书。
func (t *TownE1) onMonsterKilled(m *monster.MonsterAI) {
	mx, my := m.FootX(), m.FootY()
	name := ""
	if pool := skills.Player.UnlearnedIDs(); len(pool) > 0 && rand.Float64() < 0.38 {
		name = skills.BookName(pool[rand.Intn(len(pool))])
	}
	if name == "" {
		name = impDrops[rand.Intn(len(impDrops))]
	}
	t.StartDropItemAt(name, mx, my)
	t.spawnFloat(mx, my-74, "击杀!", 1.0, 0.85, 0.35, true)
}

// TargetMonsterAt 返回世界坐标 (wx,wy) 点击到的存活怪物 ID，未点中返回 0。
// 先按怪物实际身体范围命中；都没命中时，把点击点附近 28px 内最近的怪物作为容错目标。
func (t *TownE1) TargetMonsterAt(wx, wy float64) int {
	bestID := 0
	bestDist := math.MaxFloat64
	for _, m := range t.MonsterAI {
		if m == nil || m.IsDead() {
			continue
		}
		if m.HitTest(wx, wy) {
			d := math.Hypot(m.X-wx, m.Y-wy)
			if d < bestDist {
				bestDist = d
				bestID = m.ID()
			}
		}
	}
	if bestID != 0 {
		return bestID
	}
	const assist = 28.0
	for _, m := range t.MonsterAI {
		if m == nil || m.IsDead() {
			continue
		}
		d := math.Hypot(m.X-wx, m.Y-wy)
		if d <= assist && d < bestDist {
			bestDist = d
			bestID = m.ID()
		}
	}
	return bestID
}

// MonsterPos 返回指定怪物当前的锚点与脚底世界坐标。
func (t *TownE1) MonsterPos(id int) (x, y, footX, footY float64, ok bool) {
	if id == 0 {
		return 0, 0, 0, 0, false
	}
	for _, m := range t.MonsterAI {
		if m != nil && m.ID() == id && !m.IsDead() {
			return m.X, m.Y, m.FootX(), m.FootY(), true
		}
	}
	return 0, 0, 0, 0, false
}

// spawnFloat 添加一条战斗飘字（世界坐标 x,y 为文字中心）。
func (t *TownE1) spawnFloat(x, y float64, text string, r, g, b float64, large bool) {
	ttl := 48
	if large {
		ttl = 66
	}
	if len(t.floatTexts) >= 48 {
		t.floatTexts = t.floatTexts[1:]
	}
	t.floatTexts = append(t.floatTexts, &floatText{
		x: x, y: y, text: text,
		ttl: ttl, maxTtl: ttl,
		r: r, g: g, b: b, large: large,
	})
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// drawRectSimple 使用 1x1 白色像素绘制半透明矩形。
func (t *TownE1) drawRectSimple(screen *ebiten.Image, x, y, w, h float64, r, g, b, a float64) {
	if t.hudWhite == nil || w <= 0 || h <= 0 {
		return
	}
	t.rectOp = ebiten.DrawImageOptions{}
	t.rectOp.ColorM.Scale(r, g, b, a)
	t.rectOp.GeoM.Scale(w, h)
	t.rectOp.GeoM.Translate(x, y)
	screen.DrawImage(t.hudWhite, &t.rectOp)
}

// groundLabelBox 计算地面物品名称标签在世界坐标下的矩形（用于鼠标悬停/点击判定）。
func (t *TownE1) groundLabelBox(it *groundItem) (x, y, w, h float64) {
	text := tools.ItemDisplayName(it.name)
	tw := 28
	if t.Fonts != nil {
		tw = t.Fonts.Measure(1, text)
	}
	w = float64(tw + 10)
	h = groundNameBoxH
	x = it.pos.x - w/2
	y = it.pos.y - groundNameGap - h
	return
}

// drawGroundLabel 在闪光点上方绘制物品名称（只显示名称，不显示物品图标）。
func (t *TownE1) drawGroundLabel(screen *ebiten.Image, it *groundItem, cx, cy float64, hovered bool) {
	if t.Fonts == nil {
		return
	}
	text := tools.ItemDisplayName(it.name)
	tw := t.Fonts.Measure(1, text)
	w := float64(tw + 10)
	h := groundNameBoxH
	x := cx - w/2
	y := cy - groundNameGap - h
	if y < 2 {
		y = cy + groundNameGap
	}
	if x < 2 {
		x = 2
	}
	if x+w > float64(tools.LAYOUTX)-2 {
		x = float64(tools.LAYOUTX) - w - 2
	}
	if hovered {
		t.drawRectSimple(screen, x-1, y-1, w+2, h+2, 1.0, 0.86, 0.46, 0.95)
		t.drawRectSimple(screen, x, y, w, h, 0.10, 0.08, 0.04, 0.92)
		t.Fonts.Render(screen, 1, int(x)+5, int(y)+13, text, 7.2, 150, color.RGBA{R: 255, G: 248, B: 210, A: 255})
	} else {
		t.drawRectSimple(screen, x-1, y-1, w+2, h+2, 0.30, 0.25, 0.16, 0.80)
		t.drawRectSimple(screen, x, y, w, h, 0.04, 0.04, 0.05, 0.72)
		t.Fonts.Render(screen, 1, int(x)+5, int(y)+13, text, 7.2, 150, color.RGBA{R: 255, G: 228, B: 174, A: 235})
	}
}

// drawSparkle 在 (cx,cy) 绘制一个闪烁的小亮点，用来代替过大的物品图标：
// 中心亮核 + 十字星芒 + 柔和光晕，随时间脉动；悬停时更亮更大。
func (t *TownE1) drawSparkle(screen *ebiten.Image, cx, cy, alpha float64, hovered bool) {
	if alpha <= 0 {
		return
	}
	// 每帧固定 60TPS：用 tick 做脉动，同时按坐标错开相位，避免所有掉落点同步闪烁
	phase := float64(t.tick)*0.16 + (cx+cy)*0.03
	pulse := 0.5 + 0.5*math.Sin(phase)
	if hovered {
		pulse = 1
	}
	// 外圈光晕
	glow := 9.0 + 5.0*pulse
	if hovered {
		glow += 5
	}
	t.drawRectSimple(screen, cx-glow/2, cy-glow/2, glow, glow, 1.0, 0.86, 0.45, 0.16*alpha*(0.4+0.6*pulse))
	// 细一层高亮光晕，让亮点在暗/亮地砖上都显眼
	mid := 4.0 + 2.5*pulse
	if hovered {
		mid += 2
	}
	t.drawRectSimple(screen, cx-mid/2, cy-mid/2, mid, mid, 1.0, 0.92, 0.6, 0.38*alpha)
	// 十字星芒
	ray := 3.0 + 4.0*pulse
	if hovered {
		ray += 3
	}
	ray *= 0.55 + 0.45*math.Abs(math.Sin(float64(t.tick)*0.13))
	t.drawRectSimple(screen, cx-ray, cy-0.5, ray*2, 1.0, 1.0, 0.94, 0.68, 0.80*alpha)
	t.drawRectSimple(screen, cx-0.5, cy-ray, 1.0, ray*2, 1.0, 0.94, 0.68, 0.80*alpha)
	// 中心亮核
	core := 2.0 + pulse
	if hovered {
		core += 1
	}
	t.drawRectSimple(screen, cx-core/2, cy-core/2, core, core, 1.0, 0.99, 0.9, alpha)
}

// 渲染掉落物品：地面只画一个闪烁的小亮点 + 物品名称（不再绘制过大的物品图标），
// 并叠加战斗飘字与提示消息。
func (t *TownE1) RenderDropItems(screen *ebiten.Image, offsetX, offsetY float64, playX, playY float64, mx, my int) {
	for _, it := range t.dropItemsList {
		cx := it.pos.x + offsetX
		cy := it.pos.y + offsetY
		// 落地动画进度 0..1
		anim := 1.0
		if it.dropping {
			anim = float64(it.anim) / float64(groundAnimEnd)
			if anim < 0 {
				anim = 0
			} else if anim > 1 {
				anim = 1
			}
		}
		yOff, alpha := 0.0, 1.0
		if it.dropping {
			// 从上方落下到落点，同时淡入
			rem := 1 - anim
			yOff = -rem * rem * 16
			alpha = anim * 2.5
			if alpha > 1 {
				alpha = 1
			}
		}
		hovered := it.id == t.hoverItemID && !status.Config.IsTakeItem
		t.drawSparkle(screen, cx, cy+yOff, alpha, hovered)
		t.drawGroundLabel(screen, it, cx, cy+yOff, hovered)
	}
	// 战斗飘字（伤害数字 / 击杀 / 战吼 / 阵亡提示）
	if t.Fonts != nil {
		for _, ft := range t.floatTexts {
			a := 1.0
			if ft.maxTtl > 0 {
				a = float64(ft.ttl) / float64(ft.maxTtl)
			}
			if a > 1 {
				a = 1
			}
			if a < 0 {
				a = 0
			}
			face := uint8(1)
			if ft.large {
				face = 0
			}
			tw := t.Fonts.Measure(face, ft.text)
			sx := ft.x + offsetX - float64(tw)/2
			sy := ft.y + offsetY
			if sx < 2 {
				sx = 2
			}
			if sx+float64(tw) > float64(tools.LAYOUTX)-2 {
				sx = float64(tools.LAYOUTX) - float64(tw) - 2
			}
			if sy < 12 {
				sy = 12
			}
			// 先画黑色描边阴影再画彩色文字，保证在亮色地砖上也清晰可读
			col := color.RGBA{R: uint8(ft.r * 255), G: uint8(ft.g * 255), B: uint8(ft.b * 255), A: uint8(a * 255)}
			sh := color.RGBA{R: 0, G: 0, B: 0, A: uint8(a * 200)}
			t.Fonts.Render(screen, face, int(sx)+1, int(sy)+1, ft.text, 7.2, 150, sh)
			t.Fonts.Render(screen, face, int(sx), int(sy), ft.text, 7.2, 150, col)
		}
	}
	// 提示消息（如背包已满）
	if t.toastTicks > 0 && t.toastMsg != "" && t.Fonts != nil {
		tw := t.Fonts.Measure(1, t.toastMsg)
		w := float64(tw + 16)
		x := float64(tools.LAYOUTX/2) - w/2
		y := 12.0
		t.drawRectSimple(screen, x-1, y-1, w+2, 21, 0.42, 0.35, 0.22, 0.9)
		t.drawRectSimple(screen, x, y, w, 19, 0.04, 0.04, 0.05, 0.88)
		t.Fonts.Render(screen, 1, int(x)+8, int(y)+14, t.toastMsg, 7.2, 150, color.RGBA{R: 255, G: 220, B: 150, A: 255})
	}
}

// 切换渲染顺序
func (t *TownE1) SortLayer(mapX, mapY int) {
	if mapY >= 26 || mapY == 16 && mapX >= 47 || mapX == 46 || mapX == 47 || mapY == 8 && mapX == 30 || mapY == 7 && mapX == 30 || mapY == 6 && mapX == 30 {
		status.Config.DisplaySort = true
	} else {
		status.Config.DisplaySort = false
	}
}

// 渲染地图上物体
func (t *TownE1) Render(screen *ebiten.Image, frameIndexFor20, frameIndexFor12 int, offsetX, offsetY float64) {

	//普通火台
	shadowOp := &ebiten.DrawImageOptions{}
	for i, k := range t.op {
		if i <= 14 {
			//shadow
			*shadowOp = ebiten.DrawImageOptions{}
			shadowOp.GeoM.Rotate(-0.5)
			shadowOp.GeoM.Scale(1, 0.5)
			shadowOp.ColorM.Scale(0, 0, 0, 1)
			shadowOp.GeoM.Translate(float64(t.xyPos[i].x)+offsetX-50, float64(t.xyPos[i].y)+offsetY+50)
			screen.DrawImage(t.anmiList[frameIndexFor20], shadowOp)
			//
			k.GeoM.Reset()
			k.GeoM.Translate(float64(t.xyPos[i].x)+offsetX, float64(t.xyPos[i].y)+offsetY)
			k.Filter = ebiten.FilterLinear
			k.GeoM.Scale(Scale, Scale)
			screen.DrawImage(t.anmiList[frameIndexFor20], k)
		}
	}
	//传送点火焰
	t.op[15].GeoM.Reset()
	t.op[15].GeoM.Translate(float64(t.xyPos[15].x)+100+offsetX, float64(t.xyPos[15].y)+offsetY)
	t.op[15].Filter = ebiten.FilterLinear
	t.op[15].CompositeMode = ebiten.CompositeModeLighter
	t.op[15].GeoM.Scale(Scale, Scale)
	if frameIndexFor20 > 14 {
		screen.DrawImage(t.wayList[frameIndexFor20-15], t.op[15])
	} else {
		screen.DrawImage(t.wayList[frameIndexFor20], t.op[15])
	}
	//火堆
	t.op[16].GeoM.Reset()
	t.op[16].GeoM.Translate(float64(t.xyPos[16].x)+20+offsetX, float64(t.xyPos[16].y)-30+offsetY)
	t.op[16].Filter = ebiten.FilterLinear
	t.op[16].GeoM.Scale(Scale, Scale)
	screen.DrawImage(t.huodui[frameIndexFor20], t.op[16])

	//AI NPC
	for _, v := range t.NPCAI {
		if v != nil {
			v.Render(screen)
		}

	}

	//AI Monster
	for _, v := range t.MonsterAI {
		if v != nil {
			v.Render(screen)
		}
	}
}

// 暗黑新手村专用 根据逻辑坐标 求具体坐标
func (t *TownE1) GetCellXY(x, y int) (float64, float64, error) {
	if x < 0 || x > 57 || y < 0 || y > 41 {
		str := "坐标范围不正确"
		return 0, 0, errors.New(str)
	}
	startY := 0
	sumX := 0
	for i := 0; i < status.Config.ReadMapSizeHeight; i++ {
		if i > 0 {
			startY += 40
		}
		sumX = 0
		for j := 0; j < status.Config.ReadMapSizeWidth; j++ {
			if j > 0 {
				sumX += 80
			}
			if j == x && y == i {
				return float64(3280 + i*(-80) + sumX), float64(startY + j*40), nil
			}

		}
	}
	str := "没有找到匹配的位置"
	return 0, 0, errors.New(str)
}

// 加载地图图片
func (t *TownE1) LoadMap() {
	//写入缓存
	var pa strings.Builder
	//加载动态地图
	//加载调色板
	pa.WriteString(tools.ObjectPath)
	pa.WriteString("/mapSucai/pal.dat")
	r, _ := t.Image.ReadFile(pa.String())
	ww, _ := dat.Load(r)
	//加载地块dt1素材
	pa.Reset()
	pa.WriteString(tools.ObjectPath)
	pa.WriteString("/mapSucai/floor.dt1")
	re, _ := t.Image.ReadFile(pa.String())
	ss, _ := dt1.LoadDT1(re)
	pa.Reset()
	pa.WriteString(tools.ObjectPath)
	pa.WriteString("/mapSucai/objects.dt1")
	re, _ = t.Image.ReadFile(pa.String())
	ss1, _ := dt1.LoadDT1(re)
	pa.Reset()
	pa.WriteString(tools.ObjectPath)
	pa.WriteString("/mapSucai/outdoor/objects.dt1")
	re, _ = t.Image.ReadFile(pa.String())
	ss2, _ := dt1.LoadDT1(re)
	pa.Reset()
	pa.WriteString(tools.ObjectPath)
	pa.WriteString("/mapSucai/outdoor/treegroups.dt1")
	re, _ = t.Image.ReadFile(pa.String())
	ss3, _ := dt1.LoadDT1(re)
	pa.Reset()
	pa.WriteString(tools.ObjectPath)
	pa.WriteString("/mapSucai/fence.dt1")
	re, _ = t.Image.ReadFile(pa.String())
	ss4, _ := dt1.LoadDT1(re)
	pa.Reset()
	pa.WriteString(tools.ObjectPath)
	pa.WriteString("/mapSucai/outdoor/bridge.dt1")
	re, _ = t.Image.ReadFile(pa.String())
	ss5, _ := dt1.LoadDT1(re)
	pa.Reset()
	pa.WriteString(tools.ObjectPath)
	pa.WriteString("/mapSucai/outdoor/stonewall.dt1")
	re, _ = t.Image.ReadFile(pa.String())
	ss6, _ := dt1.LoadDT1(re)
	pa.Reset()
	pa.WriteString(tools.ObjectPath)
	pa.WriteString("/mapSucai/outdoor/river.dt1")
	re, _ = t.Image.ReadFile(pa.String())
	ss7, err := dt1.LoadDT1(re)

	ss2.Tiles = append(ss2.Tiles, ss1.Tiles...)
	ss2.Tiles = append(ss2.Tiles, ss3.Tiles...)
	ss2.Tiles = append(ss2.Tiles, ss4.Tiles...)
	ss2.Tiles = append(ss2.Tiles, ss5.Tiles...)
	ss2.Tiles = append(ss2.Tiles, ss6.Tiles...)
	ss2.Tiles = append(ss2.Tiles, ss7.Tiles...)
	ss.Tiles = append(ss.Tiles, ss2.Tiles...)

	if err != nil {
		fmt.Println(err)
	}
	//读取DS1文件
	pa.Reset()
	pa.WriteString(tools.ObjectPath)
	pa.WriteString("/mapSucai/townE1.ds1")
	dd, _ := t.Image.ReadFile(pa.String())
	d, _ := ds1.Unmarshal(dd)

	//存储数据
	t.DS1 = d
	t.DT1LIST = ss.Tiles
	t.PA = ww

	w, h := d.Floors[0].Size()
	//保存地图大小
	status.Config.ReadMapSizeWidth = w
	status.Config.ReadMapSizeHeight = h

	//floor
	t.Img_Floor = make([][]*ebiten.Image, h)
	for i := 0; i < h; i++ {
		t.Img_Floor[i] = make([]*ebiten.Image, w)
		for j := 0; j < w; j++ {
			//限定初始化加载素材范围
			if i >= 6 && i <= 15 && j >= 32 && j <= 40 {
				ds1Tile := d.Floors[0].Tile(j, i)
				if !ds1Tile.Hidden() && ds1Tile.Prop1 != 0 {
					ds := maps.GetTiles(int(ds1Tile.Style), int(ds1Tile.Sequence), 0, ss.Tiles)
					if ds != nil {
						t.Img_Floor[i][j] = maps.GetTitleImage(ds[ds1Tile.RandomIndex], ww)
					}
				}
			} else {
				t.Img_Floor[i][j] = nil
			}
		}
	}
	//wall
	t.Img_Wall = make([][]baseClass.ImgWall, h)
	for i := 0; i < h; i++ {
		t.Img_Wall[i] = make([]baseClass.ImgWall, w)
		for j := 0; j < w; j++ {
			//限定初始化加载素材范围
			if i >= 6 && i <= 15 && j >= 32 && j <= 40 {
				ds1Tile := d.Walls[0].Tile(j, i)
				if !ds1Tile.Hidden() && ds1Tile.Prop1 != 0 {
					ds := maps.GetTiles(int(ds1Tile.Style), int(ds1Tile.Sequence), ds1Tile.Type, ss.Tiles)
					if ds != nil {
						if ds1Tile.Type == d2enum.TileRightPartOfNorthCornerWall {
							dss := maps.GetTiles(int(ds1Tile.Style), int(ds1Tile.Sequence), d2enum.TileLeftPartOfNorthCornerWall, ss.Tiles)
							if dss != nil && dss[ds1Tile.RandomIndex].Height < ds[ds1Tile.RandomIndex].Height {
								m, h := maps.GetWallTitleImage(dss[ds1Tile.RandomIndex], ds1Tile, ww)
								t.Img_Wall[i][j].Img = m
								t.Img_Wall[i][j].H = h
							} else {
								m, h := maps.GetWallTitleImage(ds[ds1Tile.RandomIndex], ds1Tile, ww)
								t.Img_Wall[i][j].Img = m
								t.Img_Wall[i][j].H = h
							}
						} else {
							m, h := maps.GetWallTitleImage(ds[ds1Tile.RandomIndex], ds1Tile, ww)
							t.Img_Wall[i][j].Img = m
							t.Img_Wall[i][j].H = h
						}
					}
				}
			} else {
				t.Img_Wall[i][j].Img = nil
				t.Img_Wall[i][j].H = 0
			}
		}
	}

	//地图显示补图  hardcode
	t.Img_Wall_Add = make([][]baseClass.ImgWall, h)
	for i := 0; i < h; i++ {
		t.Img_Wall_Add[i] = make([]baseClass.ImgWall, w)
		for j := 0; j < w; j++ {
			if j == 18 && i == 6 {
				t.Img_Wall_Add[i][j].Img = maps.GetTitleImage(ss4.Tiles[7], ww)
				t.Img_Wall_Add[i][j].H = -170
			}
			if j == 30 && i == 11 {
				t.Img_Wall_Add[i][j].Img = maps.GetTitleImage(ss1.Tiles[22], ww)
				t.Img_Wall_Add[i][j].H = -80
			}
			if j == 31 && i == 11 {
				t.Img_Wall_Add[i][j].Img = maps.GetTitleImage(ss1.Tiles[23], ww)
				t.Img_Wall_Add[i][j].H = -110
			}

			if j == 32 && i == 11 {
				t.Img_Wall_Add[i][j].Img = maps.GetTitleImage(ss1.Tiles[24], ww)
				t.Img_Wall_Add[i][j].H = -110
			}
			if j == 22 && i == 22 {
				t.Img_Wall_Add[i][j].Img = maps.GetTitleImage(ss1.Tiles[24], ww)
				t.Img_Wall_Add[i][j].H = -110
			}
			if j == 33 && i == 11 {
				t.Img_Wall_Add[i][j].Img = maps.GetTitleImage(ss1.Tiles[21], ww)
				t.Img_Wall_Add[i][j].H = -20
			}
			if j == 33 && i == 10 {
				t.Img_Wall_Add[i][j].Img = maps.GetTitleImage(ss1.Tiles[25], ww)
				t.Img_Wall_Add[i][j].H = -80
			}
			if j == 33 && i == 9 {
				t.Img_Wall_Add[i][j].Img = maps.GetTitleImage(ss1.Tiles[26], ww)
				t.Img_Wall_Add[i][j].H = -80
			}
			if j == 33 && i == 8 {
				t.Img_Wall_Add[i][j].Img = maps.GetTitleImage(ss1.Tiles[27], ww)
				t.Img_Wall_Add[i][j].H = -40
			}
			if j == 33 && i == 7 {
				t.Img_Wall_Add[i][j].Img = maps.GetTitleImage(ss1.Tiles[28], ww)
				t.Img_Wall_Add[i][j].H = -40
			}
			if j == 22 && i == 22 {
				t.Img_Wall_Add[i][j].Img = maps.GetTitleImage(ss1.Tiles[19], ww)
				t.Img_Wall_Add[i][j].H = -80
			}
			if j == 21 && i == 24 {
				t.Img_Wall_Add[i][j].Img = maps.GetTitleImage(ss1.Tiles[16], ww)
				t.Img_Wall_Add[i][j].H = -80
			}

		}
	}
	//GC
	ss2 = nil
	ss = nil
	d = nil
	ww = nil
	//继承父类方法
	t.MapBase.LoadMap()
}

// 渲染地图的建筑
func (t *TownE1) RenderWall(screen *ebiten.Image, offsetX, offsetY float64) {
	//补图
	op := &ebiten.DrawImageOptions{}
	sumX := 0
	startY := 0
	for i := 0; i < status.Config.ReadMapSizeHeight; i++ {
		if i > 0 {
			startY += 40
		}
		sumX = 0
		for j := 0; j < status.Config.ReadMapSizeWidth; j++ {
			if j > 0 {
				sumX += 80
			}
			//视野剔除
			if j > status.Config.MapTitleX-status.Config.MapZoom && j < status.Config.MapTitleX+status.Config.MapZoom && i > status.Config.MapTitleY-status.Config.MapZoom && i < status.Config.MapTitleY+status.Config.MapZoom {
				s := t.Img_Wall_Add[i][j].Img
				if s != nil {
					*op = ebiten.DrawImageOptions{}
					op.GeoM.Translate(3280+float64(i)*(-80)+float64(sumX)+offsetX, float64(startY)+float64(j)*40+offsetY+float64(t.Img_Wall_Add[i][j].H))
					op.GeoM.Scale(Scale, Scale)
					screen.DrawImage(s, op)
				}
			}
		}
	}
	//父类
	t.MapBase.RenderWall(screen, offsetX, offsetY)
}

// 后期加入自定义的可行走区域
func (t *TownE1) GetBlock1AeraUpdate(x, y int) bool {
	if y == 8 && x == 22 || y == 8 && x == 21 || y == 20 && x == 22 || y == 17 && x == 19 || y == 20 && x == 21 || y == 26 && x == 22 || y == 18 && x == 47 || y == 18 && x == 48 || y == 15 && x == 44 || y == 16 && x == 47 || y == 24 && x == 35 || y == 22 && x == 32 || y == 26 && x == 21 || y == 20 && x == 30 || y == 20 && x == 24 {
		return true
	} else {
		return false
	}
}
