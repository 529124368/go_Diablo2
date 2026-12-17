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
	"game/status"
	"game/storage"
	"game/tools"
	"image/color"
	"math"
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
	pos      postion // 物品图标左上角世界坐标（绘制时加相机偏移）
	anim     int     // 掉落动画帧 0..16
	dropping bool    // 是否仍在播放掉落动画
}

const (
	groundAnimEnd       = 16
	groundPickupRange   = 90.0
	groundLabelToastTtl = 60
)

type TownE1 struct {
	baseClass.MapBase                 //继承
	anmiList          []*ebiten.Image //火把动画图集
	wayList           []*ebiten.Image //瞬间移动动画图集
	huodui            []*ebiten.Image //火堆动画图集
	dropAnm           []*ebiten.Image //掉落动画图集
	dropItemsList     []*groundItem   //掉落物品一览
	nextDropID        int
	op                []*ebiten.DrawImageOptions
	xyPos             [17]postion
	bag               *storage.Bag
	NPCAI             [4]*npc.NpcAI         //AI NPC
	MonsterAI         [4]*monster.MonsterAI //AI Monster

	playerX, playerY float64 // 玩家锚点世界坐标（由引擎 Update 传入）
	mouseX, mouseY   int
	hoverItemID      int
	toastMsg         string
	toastTicks       int
	tick             int
	hudWhite         *ebiten.Image
	rectOp           ebiten.DrawImageOptions
}

func NewE1(images *embed.FS, b *storage.Bag, f *fonts.FontBase) *TownE1 {
	a := &TownE1{
		anmiList:      make([]*ebiten.Image, 0, 20),
		wayList:       make([]*ebiten.Image, 0, 15),
		huodui:        make([]*ebiten.Image, 0, 20),
		dropAnm:       make([]*ebiten.Image, 0, 17),
		dropItemsList: make([]*groundItem, 0, 8),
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
	for i := 0; i < 17; i++ {
		pa.Reset()
		pa.WriteString("resource/itemsdrop/box_")
		pa.WriteString(strconv.Itoa(i))
		pa.WriteString(".png")
		o, _ := t.Image.ReadFile(pa.String())
		t.dropAnm = append(t.dropAnm, tools.GetEbitenImage(o))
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

	//########################加载Monster
	t.MonsterAI[0] = monster.NewMonsterAI(5138, 2052, 0, 4, t.Image)
	t.MonsterAI[0].LoadImages("FC", "/monster/", 1)
	aiMPath := make([]monster.AIEndPoint, 0, 2)
	aiMPath = append(aiMPath, monster.AIEndPoint{X: 5288, Y: 2052, Dir: 7})
	aiMPath = append(aiMPath, monster.AIEndPoint{X: 5138, Y: 2052, Dir: 5})
	t.MonsterAI[0].SetAIPath(aiMPath, 100)

	t.MonsterAI[1] = monster.NewMonsterAI(5070, 2052, 0, 2, t.Image)
	t.MonsterAI[1].RepeatedImages(t.MonsterAI[0].Plist_sheet, t.MonsterAI[0].Plist_png)
	aiMPath = make([]monster.AIEndPoint, 0, 2)
	aiMPath = append(aiMPath, monster.AIEndPoint{X: 5188, Y: 2052, Dir: 7})
	aiMPath = append(aiMPath, monster.AIEndPoint{X: 5070, Y: 2052, Dir: 5})
	t.MonsterAI[1].SetAIPath(aiMPath, 100)

	t.MonsterAI[2] = monster.NewMonsterAI(5088, 2015, 0, 3, t.Image)
	t.MonsterAI[2].RepeatedImages(t.MonsterAI[0].Plist_sheet, t.MonsterAI[0].Plist_png)
	aiMPath = make([]monster.AIEndPoint, 0, 2)
	aiMPath = append(aiMPath, monster.AIEndPoint{X: 5188, Y: 2015, Dir: 7})
	aiMPath = append(aiMPath, monster.AIEndPoint{X: 5088, Y: 2015, Dir: 5})
	t.MonsterAI[2].SetAIPath(aiMPath, 100)

	t.MonsterAI[3] = monster.NewMonsterAI(5130, 2015, 0, 4, t.Image)
	t.MonsterAI[3].RepeatedImages(t.MonsterAI[0].Plist_sheet, t.MonsterAI[0].Plist_png)
	aiMPath = make([]monster.AIEndPoint, 0, 2)
	aiMPath = append(aiMPath, monster.AIEndPoint{X: 5198, Y: 2015, Dir: 7})
	aiMPath = append(aiMPath, monster.AIEndPoint{X: 5130, Y: 2015, Dir: 5})
	t.MonsterAI[3].SetAIPath(aiMPath, 100)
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

// dropIconSize 获取地面物品图标的显示尺寸。
func (t *TownE1) dropIconSize() (int, int) {
	if len(t.dropAnm) > groundAnimEnd && t.dropAnm[groundAnimEnd] != nil {
		b := t.dropAnm[groundAnimEnd].Bounds()
		return b.Dx(), b.Dy()
	}
	return 24, 24
}

// Update 固定 60TPS 更新地图对象：NPC/怪物动画、地面掉落动画、拾取交互与地图缓存清理。
func (t *TownE1) Update(mx, my int, playerX, playerY float64) {
	t.mouseX, t.mouseY = mx, my
	t.playerX, t.playerY = playerX, playerY
	t.tick++
	if t.toastTicks > 0 {
		t.toastTicks--
	}
	// 定期清理视野外的地图图片缓存（主线程执行，避免并发读写）
	if t.tick%900 == 0 {
		t.ClearMap()
	}

	// NPC / 怪物固定帧更新
	for _, v := range t.NPCAI {
		if v != nil {
			v.Update()
		}
	}
	for _, v := range t.MonsterAI {
		if v != nil {
			v.Update()
		}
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

	// 地面物品悬停与拾取
	footX := playerX - 110
	footY := playerY + 70
	mwx := float64(mx) - status.Config.CamerOffsetX
	mwy := float64(my) - status.Config.CamerOffsetY

	var hover *groundItem
	t.hoverItemID = 0
	if !status.Config.IsTakeItem && !status.Config.PointerOverUI {
		bestDist := math.MaxFloat64
		iw, ih := t.dropIconSize()
		for _, it := range t.dropItemsList {
			if it.dropping {
				continue
			}
			cx := it.pos.x + float64(iw)/2
			cy := it.pos.y + float64(ih)/2
			// 鼠标需在图标附近，且角色脚底在拾取范围内，取离鼠标最近的一个
			if mwx < it.pos.x-6 || mwx > it.pos.x+float64(iw)+6 || mwy < it.pos.y-6 || mwy > it.pos.y+float64(ih)+6 {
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
				if t.bag.InsertBag(hover.name) {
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

func (t *TownE1) showToast(msg string) {
	t.toastMsg = msg
	t.toastTicks = groundLabelToastTtl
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
	if len(t.dropAnm) == 0 {
		return
	}
	iw, ih := t.dropIconSize()
	fw, fh := float64(iw), float64(ih)
	px, py := t.playerX, t.playerY

	// 优先在脚边前方的几个偏移点落点
	offsets := [][2]float64{
		{0, 26}, {26, 18}, {-26, 18}, {38, 6}, {-38, 6},
		{0, 52}, {52, 34}, {-52, 34}, {18, 44}, {-18, 44},
	}
	var chosenX, chosenY float64
	found := false
	walkableAt := func(cx, cy float64) bool {
		tx, ty := tools.GetFloorPositionAt(cx+fw/2, cy+fh/2)
		if tx < 0 || ty < 0 || tx >= status.Config.ReadMapSizeWidth || ty >= status.Config.ReadMapSizeHeight {
			return false
		}
		return t.GetBlock1Aera(tx, ty) || t.GetBlock1AeraUpdate(tx, ty)
	}
	overlaps := func(cx, cy float64) bool {
		for _, it := range t.dropItemsList {
			if math.Hypot(it.pos.x-cx, it.pos.y-cy) < 26 {
				return true
			}
		}
		return false
	}
	for _, off := range offsets {
		cx, cy := px+off[0], py+off[1]
		if walkableAt(cx, cy) && !overlaps(cx, cy) {
			chosenX, chosenY = cx, cy
			found = true
			break
		}
	}
	if !found {
		// 兜底：以玩家所在格为中心向外逐圈找可通行且不重叠的格子
		ptx, pty := tools.GetFloorPositionAt(px+fw/2, py+fh/2)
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
					wx, wy := tools.TileToWorld(tx, ty)
					cx, cy := wx-fw/2, wy-fh/2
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
		chosenX, chosenY = px, py+26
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

// drawGroundLabel 在物品上方绘制紧凑的名称标签（仅悬停时显示，保持画面整洁）。
func (t *TownE1) drawGroundLabel(screen *ebiten.Image, it *groundItem, screenX, screenY float64, iw, ih int) {
	if t.Fonts == nil {
		return
	}
	text := tools.ItemDisplayName(it.name)
	tw := t.Fonts.Measure(1, text)
	padX, padY := 5, 3
	w := float64(tw + padX*2)
	h := float64(15)
	x := screenX + float64(iw)/2 - w/2
	y := screenY - h - 3
	if y < 2 {
		y = screenY + float64(ih) + 3
	}
	if x < 2 {
		x = 2
	}
	if x+w > float64(tools.LAYOUTX)-2 {
		x = float64(tools.LAYOUTX) - w - 2
	}
	t.drawRectSimple(screen, x-1, y-1, w+2, h+2, 0.42, 0.35, 0.22, 0.95)
	t.drawRectSimple(screen, x, y, w, h, 0.04, 0.04, 0.05, 0.88)
	t.Fonts.Render(screen, 1, int(x)+padX, int(y)+padY+10, text, 7.2, 150, color.RGBA{R: 255, G: 232, B: 168, A: 255})
}

// 渲染掉落物品
func (t *TownE1) RenderDropItems(screen *ebiten.Image, offsetX, offsetY float64, playX, playY float64, mx, my int) {
	if len(t.dropAnm) == 0 {
		return
	}
	iw, ih := t.dropIconSize()
	var op ebiten.DrawImageOptions
	for _, it := range t.dropItemsList {
		frame := groundAnimEnd
		if it.dropping {
			frame = it.anim
			if frame < 0 {
				frame = 0
			}
			if frame > groundAnimEnd {
				frame = groundAnimEnd
			}
		}
		if frame >= len(t.dropAnm) || t.dropAnm[frame] == nil {
			continue
		}
		sx := it.pos.x + offsetX
		sy := it.pos.y + offsetY
		if it.id == t.hoverItemID {
			t.drawRectSimple(screen, sx-3, sy-3, float64(iw)+6, float64(ih)+6, 0.95, 0.82, 0.4, 0.3)
		}
		op = ebiten.DrawImageOptions{}
		op.Filter = ebiten.FilterLinear
		op.GeoM.Translate(sx, sy)
		screen.DrawImage(t.dropAnm[frame], &op)
		if it.id == t.hoverItemID && !status.Config.IsTakeItem {
			t.drawGroundLabel(screen, it, sx, sy, iw, ih)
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
		v.Render(screen)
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
