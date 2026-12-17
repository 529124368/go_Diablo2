package layout

import (
	"embed"
	"errors"
	"fmt"
	"game/controller"
	"game/fonts"
	"game/interfaces"
	joystick "game/layout/joyStick"
	"game/skills"
	"game/status"
	"game/storage"
	"game/tools"
	"image"
	"image/color"
	"math"
	"sync/atomic"

	"github.com/fzipp/texturepacker"
	"github.com/hajimehoshi/ebiten/v2"
)

var (
	//count                      int  = 0
	change                     bool = false
	selectSenceBg              *ebiten.Image
	plist_png, plist_R_png     *ebiten.Image
	plist_sheet, plist_R_sheet *texturepacker.SpriteSheet
	isClick                    atomic.Bool
	MouseIcon, MouseIconTake   *ebiten.Image
	PHp                        *ebiten.Image //玩家HP
	SkillIcon                  *ebiten.Image //技能显示
	opMouse                    *ebiten.DrawImageOptions
	whitePixel                 *ebiten.Image //1x1 白色像素，用于复用绘制半透明矩形（高亮/提示框背景）
	rectOp                     ebiten.DrawImageOptions
)

const (
	bagOriginX     = 413 // 背包第一格左上角屏幕坐标
	bagOriginY     = 254
	cellPix        = 29 // 单格像素
	bagPanelMinX   = 408
	bagPanelMaxX   = 703
	bagPanelMinY   = 248
	bagPanelMaxY   = 375
	equipPanelMinX = 395
	equipPanelMaxX = 708
	equipPanelMinY = 0
	equipPanelMaxY = 240
)

type equipSlotRect struct {
	x, y, w, h int
}

// 装备槽位可点击/高亮区域（与 UI 装备面板美术对齐）。
// 槽位：0 头盔 1 左手 2 右手 3 项链 4 铠甲 5 手套 6 左戒指 7 腰带 8 右戒指 9 靴子
var equipSlotRects = [storage.EquipSlots]equipSlotRect{
	{522, 2, 60, 58},
	{410, 42, 66, 120},
	{642, 42, 66, 120},
	{596, 28, 34, 34},
	{526, 70, 64, 88},
	{410, 172, 62, 62},
	{484, 172, 30, 30},
	{524, 174, 60, 32},
	{596, 172, 30, 30},
	{642, 172, 62, 62},
}

// UI类
type UI struct {
	image                       *embed.FS
	Compents                    []*Sprite      //普通UI存放集合
	HiddenCompents              []*Sprite      //可以被隐藏的UI组件集合
	MiniPanelCompents           []*Sprite      //MINI板的UI集合
	ItemsCompents               []*SpriteItems //Items的UI集合
	fCont                       *fonts.FontBase
	mapManage                   interfaces.MapInterface
	bag                         *storage.Bag
	music                       interfaces.MusicInterface
	JoyStickleft, JoyStickright *joystick.JoyStickBase //摇杆

	heldName    string // 当前鼠标拿起的物品名
	hoverItemID int    // 当前鼠标悬停的物品 ID（0 表示无）

	tick       int         // UI 固定帧计数（60TPS）
	pressAnims []pressAnim // 按钮按下动画队列（在主线程推进，避免协程读写 UI 状态）

	lastHpClickTick int    // 上一次点击血瓶的 tick（用于双击判定）
	hpHealText      string // 飘字提示文字（回血/回蓝/学习技能）
	hpHealUntil     int    // 浮动提示消失的 tick
	hpHealX         int    // 飘字的中心 X（0 表示画在血瓶上方）
	hpHealY         int    // 飘字的基准 Y
	hpHealColored   bool
	hpHealColor     color.RGBA

	// 双击使用物品（药水/技能书）的第一次点击记录
	lastUseTick int
	lastUseX    int
	lastUseY    int

	// 技能选择面板
	skillPanelOpen bool
	skillHover     int
}

const (
	hpGlobeDoubleClickTicks = 26   // 血瓶双击判定间隔（tick，约 0.43 秒）
	hpGlobeHealRatio        = 0.08 // 双击血瓶恢复最大生命的比例（小幅回血）
	hpPotionHealRatio       = 0.08 // 饮用背包里的红色血瓶恢复最大生命的比例（小幅回血）
	hpPotionDoubleClickDist = 26   // 背包血瓶双击允许的鼠标偏移（像素）
)

// isHPPotion 判断物品是否为可饮用的红色回血药水。
func isHPPotion(name string) bool {
	return name == "HP0"
}

// pressAnim 按钮按下动画：显示按下图 12 帧（约 200ms）后恢复并执行回调。
type pressAnim struct {
	sp      *Sprite
	upImg   string
	endTick int
	after   func()
}

// pressButton 在当前帧按下按钮：设置按下图片，并在之后的主线程帧中恢复与执行后续逻辑。
func (u *UI) pressButton(sp *Sprite, downImg string, after func()) {
	if sp == nil {
		if after != nil {
			after()
		}
		return
	}
	up := sp.imagesName
	sp.imagesName = downImg
	u.pressAnims = append(u.pressAnims, pressAnim{
		sp:      sp,
		upImg:   up,
		endTick: u.tick + 12,
		after:   after,
	})
}

func NewUI(images *embed.FS, f *fonts.FontBase, m interfaces.MapInterface, b *storage.Bag, ms interfaces.MusicInterface) *UI {
	//初始化摇杆坐标和移动半径
	ui := &UI{
		image:             images,
		Compents:          make([]*Sprite, 0, 12),
		HiddenCompents:    make([]*Sprite, 0, 6),
		MiniPanelCompents: make([]*Sprite, 0, 6),
		ItemsCompents:     make([]*SpriteItems, 0, 32),
		fCont:             f,
		mapManage:         m,
		bag:               b,
		music:             ms,
		JoyStickleft:      joystick.NewJoyStick(images, 58, 270, 76, 288, 50),
		JoyStickright:     joystick.NewJoyStick(images, 658, 270, 676, 288, 50),
	}
	//鼠标Icon设置
	opMouse = &ebiten.DrawImageOptions{}
	ss, _ := ui.image.ReadFile("resource/UI/mouse.png")
	MouseIcon = tools.GetEbitenImage(ss)
	ss, _ = ui.image.ReadFile("resource/UI/mouse_take.png")
	MouseIconTake = tools.GetEbitenImage(ss)
	//
	ss, _ = ui.image.ReadFile("resource/UI/hp_bar.png")
	PHp = tools.GetEbitenImage(ss)
	//
	ss, _ = ui.image.ReadFile("resource/UI/skillIcon.png")
	SkillIcon = tools.GetEbitenImage(ss)
	// 复用白色像素
	whitePixel = ebiten.NewImage(1, 1)
	whitePixel.Fill(color.White)
	return ui
}

// 获取选择角色的背景图片
func (u *UI) GetSelectBGImage() *ebiten.Image {
	return selectSenceBg
}

// 清除选择角色的背景图片
func (u *UI) GCSelectBGImage() {
	selectSenceBg = nil
}

// 获取plist的图片大小信息
func (u *UI) GetImagesSize(types uint8, name string) (int, int, error) {
	if types == tools.PlistR {
		if sp, ok := plist_R_sheet.Sprites[name+".png"]; ok && sp != nil {
			return sp.SourceSize.X, sp.SourceSize.Y, nil
		}
	} else if types == tools.PlistN {
		if sp, ok := plist_sheet.Sprites[name+".png"]; ok && sp != nil {
			return sp.SourceSize.X, sp.SourceSize.Y, nil
		}
	}
	return 0, 0, errors.New("has error")
}

// 减血：直接扣玩家生命值，与战斗扣血共用同一份状态，左侧血瓶会实时同步显示。
func (u *UI) DeleHP(num int) {
	if num <= 0 || status.Config.PlayerDead {
		return
	}
	status.Config.PlayerHP -= num
	if status.Config.PlayerHP < 0 {
		status.Config.PlayerHP = 0
	}
	status.Config.PlayerHurtFlash = 10
	if status.Config.PlayerHP == 0 {
		status.Config.PlayerDead = true
		status.Config.ReviveTicks = 180
	}
}

// 减蓝：与技能消耗共用同一份法力状态，右侧蓝瓶会实时同步显示。
func (u *UI) DeleMP(num int) {
	if num <= 0 {
		return
	}
	status.Config.PlayerMP -= num
	if status.Config.PlayerMP < 0 {
		status.Config.PlayerMP = 0
	}
}

// 图集获取图片
func (u *UI) GetAnimator(flg uint8, name string) (*ebiten.Image, int, int) {
	var sheet *texturepacker.SpriteSheet
	var png *ebiten.Image
	if flg == tools.PlistR {
		sheet, png = plist_R_sheet, plist_R_png
	} else if flg == tools.PlistN {
		sheet, png = plist_sheet, plist_png
	}
	if sheet == nil || png == nil {
		return nil, 0, 0
	}
	sp := findSheetSprite(sheet, name)
	if sp == nil {
		return nil, 0, 0
	}
	return png.SubImage(sp.Frame).(*ebiten.Image), sp.SpriteSourceSize.Min.X, sp.SpriteSourceSize.Min.Y
}

// 组件注册
func (u *UI) AddComponent(s interfaces.SpriteInterface, ImageType uint8) {
	if ImageType == tools.ISHIDDEN {
		//将UI压入通用集合
		u.Compents = append(u.Compents, s.(*Sprite))
		//将UI压入可隐藏集合
		u.HiddenCompents = append(u.HiddenCompents, s.(*Sprite))
	} else if ImageType == tools.ISMINICOM {
		//将UI压入通用集合
		u.Compents = append(u.Compents, s.(*Sprite))
		//将UI压入MINI板集合
		u.MiniPanelCompents = append(u.MiniPanelCompents, s.(*Sprite))
	} else if ImageType == tools.ISITEMS {
		//将UI压入Items集合
		u.ItemsCompents = append(u.ItemsCompents, s.(*SpriteItems))
	} else {
		//将UI压入通用集合
		u.Compents = append(u.Compents, s.(*Sprite))
	}
}

// 显示UI
func (u *UI) SetDisplay(ImageType uint8) {
	if ImageType == tools.ISHIDDEN {
		status.Config.OpenBag = true
		for _, v := range u.HiddenCompents {
			v.isDisplay = true
		}
	} else {
		status.Config.OpenMiniPanel = true
		for _, v := range u.MiniPanelCompents {
			v.isDisplay = true
		}
	}
}

// 隐藏UI
func (u *UI) setHidden(ImageType uint8) {
	if ImageType == tools.ISHIDDEN {
		// 关闭包裹时如果还拿着物品，自动放回背包，避免物品卡在鼠标上
		if u.heldName != "" {
			if it, ok := u.bag.PlaceAuto(u.heldName); ok {
				u.addItemSprite(it)
			} else if u.mapManage != nil {
				u.mapManage.StartDropItem(u.heldName)
			}
			u.clearHeld()
		}
		status.Config.OpenBag = false
		u.hoverItemID = 0
		for _, v := range u.HiddenCompents {
			v.isDisplay = false
		}
	} else {
		status.Config.OpenMiniPanel = false
		for _, v := range u.MiniPanelCompents {
			v.isDisplay = false
		}
	}
}

// 清除切片
func (u *UI) ClearSlice(cap int) {
	u.Compents = make([]*Sprite, 0, cap)
	u.HiddenCompents = make([]*Sprite, 0, cap/2)
	u.MiniPanelCompents = make([]*Sprite, 0, cap/2)
	u.ItemsCompents = make([]*SpriteItems, 0, 32)
	u.heldName = ""
	u.hoverItemID = 0
	u.pressAnims = u.pressAnims[:0]
	u.lastHpClickTick = 0
	u.hpHealText = ""
	u.hpHealUntil = 0
	u.hpHealX, u.hpHealY = 0, 0
	u.hpHealColored = false
	u.lastUseTick = 0
	u.skillPanelOpen = false
	u.skillHover = -1
	status.Config.IsTakeItem = false
}

// hpGlobeRect 返回左侧血瓶在屏幕上的点击矩形（复用组件 1 的绘制位置与尺寸）。
func (u *UI) hpGlobeRect() (x, y, w, h float64) {
	if len(u.Compents) > 1 && u.Compents[1] != nil {
		sp := u.Compents[1]
		return sp.imagex, sp.imagey, float64(sp.size.width), float64(sp.size.height)
	}
	return 28, 387, 80, 80
}

// pointOverHPGlobe 判断屏幕坐标是否落在左侧血瓶上。
func (u *UI) pointOverHPGlobe(mx, my int) bool {
	x, y, w, h := u.hpGlobeRect()
	return float64(mx) >= x && float64(mx) <= x+w && float64(my) >= y && float64(my) <= y+h
}

// doubleClickHPGlobe 处理左键点击血瓶：短时间内连点两次即回复少量生命。
// 返回 true 表示本次点击已被血瓶消费（不应再触发走位 / 拾取等操作）。
func (u *UI) doubleClickHPGlobe() bool {
	if u.tick-u.lastHpClickTick <= hpGlobeDoubleClickTicks && u.lastHpClickTick > 0 {
		u.lastHpClickTick = -hpGlobeDoubleClickTicks // 重置，避免连点三次重复触发
		u.healFromHPGlobe()
	} else {
		u.lastHpClickTick = u.tick
	}
	return true
}

// healPlayerPct 按最大生命的固定小比例回血，并弹出 "+N" 浮动提示。
// ok 为 true 表示确实回复了生命；满血/阵亡时返回 false 并给出提示。
func (u *UI) healPlayerPct(ratio float64, tx, ty int) bool {
	if status.Config.PlayerDead || status.Config.PlayerMaxHP <= 0 {
		return false
	}
	if status.Config.PlayerHP >= status.Config.PlayerMaxHP {
		u.showHealText("生命已满", tx, ty, 40)
		return false
	}
	heal := int(math.Ceil(float64(status.Config.PlayerMaxHP) * ratio))
	if heal < 1 {
		heal = 1
	}
	if status.Config.PlayerHP+heal > status.Config.PlayerMaxHP {
		heal = status.Config.PlayerMaxHP - status.Config.PlayerHP
	}
	status.Config.PlayerHP += heal
	status.Config.PlayerHurtFlash = 0
	u.showHealText(fmt.Sprintf("+%d", heal), tx, ty, 45)
	return true
}

// showHealText 在 (tx,ty) 上方显示回血浮动文字；tx/ty 为 0 时画在左侧血瓶上方。
func (u *UI) showHealText(text string, tx, ty, ttl int) {
	u.hpHealText = text
	u.hpHealUntil = u.tick + ttl
	if tx == 0 && ty == 0 {
		gx, gy, gw, _ := u.hpGlobeRect()
		tx, ty = int(gx+gw/2), int(gy-8)
	}
	u.hpHealX, u.hpHealY = tx, ty
	u.hpHealColored = true
	if text == "生命已满" {
		u.hpHealColor = color.RGBA{R: 230, G: 226, B: 190, A: 255}
	} else {
		u.hpHealColor = color.RGBA{R: 128, G: 255, B: 138, A: 255}
	}
}

// healFromHPGlobe 双击左侧血瓶：按最大生命的小比例回血。
func (u *UI) healFromHPGlobe() {
	u.healPlayerPct(hpGlobeHealRatio, 0, 0)
}

// consumeHPPotion 饮用背包里的红色血瓶：回少量生命，返回 true 表示已消耗。
func (u *UI) consumeHPPotion(mx, my int) bool {
	return u.healPlayerPct(hpPotionHealRatio, mx, my-18)
}

// drawHPGlobeHint 在血瓶旁绘制双击回血提示与回血飘字。
func (u *UI) drawHPGlobeHint(screen *ebiten.Image) {
	if u.fCont == nil || status.Config.CurrentGameScence != tools.GAMESCENESTART {
		return
	}
	gx, gy, gw, _ := u.hpGlobeRect()
	if u.tick < u.hpHealUntil && u.hpHealText != "" {
		// 回血飘字：从触发位置缓缓上浮并淡出
		left := u.hpHealUntil - u.tick
		rise := float64(45-left) * 0.35
		alpha := 110.0
		if left < 12 {
			alpha = 60 + float64(left)*5
			if alpha < 30 {
				alpha = 30
			}
		}
		tw := u.fCont.Measure(1, u.hpHealText)
		col := color.RGBA{R: 128, G: 255, B: 138, A: 255}
		if u.hpHealText == "生命已满" {
			col = color.RGBA{R: 230, G: 226, B: 190, A: 255}
		}
		if u.hpHealColored {
			col = u.hpHealColor
		}
		tx, ty := u.hpHealX, u.hpHealY
		if tx == 0 && ty == 0 {
			tx, ty = int(gx+gw/2), int(gy-8)
		}
		u.fCont.Render(screen, 1, tx-tw/2, int(float64(ty)-rise), u.hpHealText, 8, alpha, col)
		return
	}
	if status.Config.IsTakeItem || status.Config.OpenBag {
		return
	}
	mx, my := ebiten.CursorPosition()
	if u.pointOverHPGlobe(mx, my) {
		txt := "双击回血"
		tw := u.fCont.Measure(1, txt)
		u.fCont.Render(screen, 1, int(gx+gw/2)-tw/2, int(gy-6), txt, 7, 170, color.RGBA{R: 244, G: 232, B: 200, A: 255})
	}
}

// drawHPGlobe 根据玩家当前生命值绘制左侧血瓶：
// 损失的部分用暗色球体打底，剩余生命按比例从球底向上填充；战斗掉血、主动减血、复活满血都会实时同步。
func (u *UI) drawHPGlobe(screen *ebiten.Image, sp *Sprite) {
	if sp == nil {
		return
	}
	img, _, _ := u.GetAnimator(tools.PlistN, sp.imagesName)
	if img == nil {
		return
	}
	b := img.Bounds()
	fh := float64(b.Dy())
	if fh <= 0 {
		return
	}
	// 空瓶底图：把整颗血球压暗表示已损失的生命
	emptyOp := *sp.op
	emptyOp.ColorM.Scale(0.18, 0.08, 0.08, 1)
	screen.DrawImage(img, &emptyOp)

	ratio := 0.0
	if status.Config.PlayerMaxHP > 0 {
		ratio = float64(status.Config.PlayerHP) / float64(status.Config.PlayerMaxHP)
	}
	if ratio <= 0 {
		return
	}
	if ratio > 1 {
		ratio = 1
	}
	fill := int(fh*ratio + 0.5)
	if fill <= 0 {
		return
	}
	if fill >= int(fh) {
		op := *sp.op
		if status.Config.PlayerHurtFlash > 0 {
			op.ColorM.Scale(1.3, 1.15, 1.15, 1)
		}
		screen.DrawImage(img, &op)
		return
	}
	// 只画底部 fill 像素高度的那段血球，并移动到球体底部对齐，形成“液面下降”的效果
	sub := img.SubImage(image.Rect(b.Min.X, b.Max.Y-fill, b.Max.X, b.Max.Y)).(*ebiten.Image)
	op := *sp.op
	op.GeoM.Translate(0, fh-float64(fill))
	if status.Config.PlayerHurtFlash > 0 {
		op.ColorM.Scale(1.35, 1.2, 1.2, 1)
	}
	screen.DrawImage(sub, &op)
}

// 渲染UI
func (u *UI) DrawUI(screen *ebiten.Image, mouseX, mouseY int) {
	//渲染UI
	for k, v := range u.Compents {
		if v.layer == 0 && v.isDisplay {
			if k == 1 {
				// 左侧血瓶：按当前生命值实时裁剪显示
				u.drawHPGlobe(screen, v)
			} else {
				img, _, _ := u.GetAnimator(tools.PlistN, v.imagesName)
				if img != nil {
					screen.DrawImage(img, v.op)
				}
			}
		}
	}

	//渲染层级为1的UI
	for k, v := range u.Compents {
		if v.layer == 1 && v.isDisplay {
			if k == 9 {
				// 右侧蓝瓶：按当前法力值实时裁剪显示
				u.drawMPGlobe(screen, v)
			} else {
				img, _, _ := u.GetAnimator(tools.PlistN, v.imagesName)
				if img != nil {
					screen.DrawImage(img, v.op)
				}
			}
		}
	}
	//当包裹打开的时候，渲染包裹内物品和装备
	if status.Config.OpenBag {
		// 鼠标悬停高亮 / 拖拽时的目标格提示
		if !status.Config.IsTakeItem && u.hoverItemID != 0 {
			if it := u.bag.ItemByID(u.hoverItemID); it != nil {
				u.drawItemHighlight(screen, it, 1, 1, 1, 0.12)
			}
		}
		if status.Config.IsTakeItem && u.heldName != "" {
			u.drawHoldTargetHint(screen, mouseX, mouseY)
		}
		// 先渲染物品
		for _, v := range u.ItemsCompents {
			if !v.isDisplay {
				continue
			}
			img, _, _ := u.GetAnimator(tools.PlistR, v.imagesName)
			if img != nil {
				screen.DrawImage(img, v.op)
			}
		}
		// 悬停提示框最后渲染，保证在最上层
		if !status.Config.IsTakeItem && u.hoverItemID != 0 {
			if it := u.bag.ItemByID(u.hoverItemID); it != nil {
				u.drawTooltip(screen, it, mouseX, mouseY)
			}
		}
	}
	// 玩家血条与阵亡提示
	if status.Config.CurrentGameScence == tools.GAMESCENESTART {
		u.drawPlayerHUD(screen)
		u.drawHPGlobeHint(screen)
		// 技能按钮图标、技能选择面板、法力数值与操作提示
		u.drawSkillUI(screen, mouseX, mouseY)
	}

	//显示技能Icon
	if status.Config.IsMobile && (status.Config.CurrentGameScence == tools.GAMESCENESTART) {
		if u.JoyStickright.Dir != -1 {
			hop := ebiten.DrawImageOptions{}
			hop.GeoM.Scale(0.15, 0.15)
			w, h := SkillIcon.Size()
			hop.GeoM.Translate(-float64(w)*0.15/2, -float64(h)*0.15)
			hop.GeoM.Rotate(u.JoyStickright.Dir * math.Pi / 180)
			hop.GeoM.Translate(float64(tools.LAYOUTX/2), float64(tools.LAYOUTY/2))
			screen.DrawImage(SkillIcon, &hop)
		}
		//摇杆
		u.JoyStickleft.Draw(screen)
		u.JoyStickright.Draw(screen)
	}
}

// drawPlayerHUD 绘制角色头顶血条、生命数值与阵亡遮罩。
func (u *UI) drawPlayerHUD(screen *ebiten.Image) {
	cx := float64(status.Config.PLAYERCENTERX)
	cy := float64(status.Config.PLAYERCENTERY)
	bw, bh := 54.0, 7.0
	bx, by := cx-bw/2, cy-76
	// 外框 + 底槽
	u.drawRect(screen, bx-1, by-1, bw+2, bh+2, 0.06, 0.05, 0.04, 0.85)
	u.drawRect(screen, bx, by, bw, bh, 0.2, 0.05, 0.05, 0.9)
	ratio := 0.0
	if status.Config.PlayerMaxHP > 0 {
		ratio = float64(status.Config.PlayerHP) / float64(status.Config.PlayerMaxHP)
	}
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	if ratio > 0 {
		// 受击时血条变亮，给玩家明确的掉血反馈
		r, g, b := 0.82, 0.13, 0.11
		if status.Config.PlayerHurtFlash > 0 {
			r, g, b = 1.0, 0.42, 0.3
		}
		u.drawRect(screen, bx, by, bw*ratio, bh, r, g, b, 0.95)
	}
	if u.fCont != nil {
		hpText := fmt.Sprintf("HP %d/%d", status.Config.PlayerHP, status.Config.PlayerMaxHP)
		tw := u.fCont.Measure(1, hpText)
		u.fCont.Render(screen, 1, int(bx+bw/2)-tw/2, int(by)-4, hpText, 7.2, 150, color.RGBA{R: 255, G: 238, B: 214, A: 255})
	}
	if !status.Config.PlayerDead {
		return
	}
	// 阵亡遮罩
	u.drawRect(screen, 0, 0, float64(tools.LAYOUTX), float64(tools.LAYOUTY), 0.22, 0.0, 0.0, 0.5)
	u.drawRect(screen, 0, float64(tools.LAYOUTY/2)-42, float64(tools.LAYOUTX), 84, 0.03, 0.0, 0.0, 0.78)
	if u.fCont == nil {
		return
	}
	title := "你已阵亡"
	tw := u.fCont.Measure(0, title)
	u.fCont.Render(screen, 0, tools.LAYOUTX/2-tw/2, tools.LAYOUTY/2-6, title, 8, 130, color.RGBA{R: 255, G: 86, B: 64, A: 255})
	sec := float64(status.Config.ReviveTicks) / 60.0
	if sec < 0 {
		sec = 0
	}
	sub := fmt.Sprintf("%.1f 秒后在城镇复活", sec)
	sw := u.fCont.Measure(1, sub)
	u.fCont.Render(screen, 1, tools.LAYOUTX/2-sw/2, tools.LAYOUTY/2+18, sub, 7.2, 150, color.RGBA{R: 255, G: 226, B: 200, A: 255})
}

// drawRect 复用 1x1 白色像素绘制半透明矩形，不产生每帧纹理分配。
func (u *UI) drawRect(screen *ebiten.Image, x, y, w, h float64, r, g, b, a float64) {
	if whitePixel == nil || w <= 0 || h <= 0 {
		return
	}
	rectOp = ebiten.DrawImageOptions{}
	rectOp.ColorM.Scale(r, g, b, a)
	rectOp.GeoM.Scale(w, h)
	rectOp.GeoM.Translate(x, y)
	screen.DrawImage(whitePixel, &rectOp)
}

// drawItemHighlight 绘制物品占用的全部格子/装备槽高亮（支持多格物品）。
func (u *UI) drawItemHighlight(screen *ebiten.Image, it *storage.Item, r, g, b, a float64) {
	if it.Equipped {
		if it.Slot < 0 || it.Slot >= storage.EquipSlots {
			return
		}
		rect := equipSlotRects[it.Slot]
		u.drawRect(screen, float64(rect.x), float64(rect.y), float64(rect.w), float64(rect.h), r, g, b, a)
		return
	}
	u.drawRect(screen,
		float64(bagOriginX+it.Col*cellPix),
		float64(bagOriginY+it.Row*cellPix),
		float64(it.W*cellPix),
		float64(it.H*cellPix), r, g, b, a)
}

// drawHoldTargetHint 拿着物品时提示当前鼠标位置能否放下。
func (u *UI) drawHoldTargetHint(screen *ebiten.Image, mx, my int) {
	if row, col, ok := u.mouseBagCell(mx, my); ok {
		if r, c, found := u.bag.FindPlacement(u.heldName, row, col); found {
			w, h := tools.GetItemsCellSize(u.heldName)
			u.drawRect(screen,
				float64(bagOriginX+c*cellPix),
				float64(bagOriginY+r*cellPix),
				float64(w*cellPix), float64(h*cellPix), 0.2, 0.9, 0.3, 0.22)
		}
		return
	}
	if slot, ok := u.equipSlotAt(mx, my); ok && storage.CanEquipInSlot(u.heldName, slot) {
		rect := equipSlotRects[slot]
		u.drawRect(screen, float64(rect.x), float64(rect.y), float64(rect.w), float64(rect.h), 0.2, 0.9, 0.3, 0.22)
	}
}

// drawTooltip 在鼠标附近绘制紧凑的物品提示框（名称/占格/操作提示）。
func (u *UI) drawTooltip(screen *ebiten.Image, it *storage.Item, mx, my int) {
	title := tools.ItemDisplayName(it.Name)
	info := fmt.Sprintf("占用 %d x %d 格", it.W, it.H)
	hint := "左键：拿起"
	extra := ""
	if it.Equipped {
		hint = "左键：拿起  右键：脱下"
	} else if isHPPotion(it.Name) {
		hint = "左键：拿起  双击：饮用回血"
	} else if isMPPotion(it.Name) {
		hint = "左键：拿起  双击：饮用回蓝"
	} else if skills.IsBook(it.Name) {
		if sk := skills.Get(skills.IDFromBook(it.Name)); sk != nil {
			if skills.Player.Has(sk.ID) {
				hint = "已学会「" + sk.Name + "」"
			} else {
				hint = "左键：拿起  双击：学习「" + sk.Name + "」"
			}
			extra = sk.Desc
		} else {
			hint = "左键：拿起"
		}
	} else if len(storage.PreferredEquipSlots(it.Name)) > 0 {
		hint = "左键：拿起  右键：装备"
	}
	lines := []string{title, info}
	if extra != "" {
		lines = append(lines, extra)
	}
	lines = append(lines, hint)
	lineH := 14
	padX, padY := 7, 5
	maxW := 0
	for _, s := range lines {
		if w := u.fCont.Measure(1, s); w > maxW {
			maxW = w
		}
	}
	w := float64(maxW + padX*2)
	h := float64(len(lines)*lineH + padY*2)
	x := float64(mx + 18)
	y := float64(my + 14)
	if x+w > float64(tools.LAYOUTX)-2 {
		x = float64(tools.LAYOUTX) - w - 2
	}
	if y+h > float64(tools.LAYOUTY)-2 {
		y = float64(tools.LAYOUTY) - h - 2
	}
	if x < 2 {
		x = 2
	}
	if y < 2 {
		y = 2
	}
	// 边框 + 深色底
	u.drawRect(screen, x-1, y-1, w+2, h+2, 0.42, 0.35, 0.22, 0.95)
	u.drawRect(screen, x, y, w, h, 0.04, 0.04, 0.05, 0.88)
	titleColor := color.RGBA{R: 255, G: 232, B: 168, A: 255}
	infoColor := color.RGBA{R: 232, G: 232, B: 232, A: 255}
	hintColor := color.RGBA{R: 168, G: 168, B: 168, A: 255}
	colors := make([]color.RGBA, len(lines))
	for i := range colors {
		switch {
		case i == 0:
			colors[i] = titleColor
		case i == len(colors)-1:
			colors[i] = hintColor
		default:
			colors[i] = infoColor
		}
	}
	_ = hintColor
	for i, s := range lines {
		u.fCont.Render(screen, 1, int(x)+padX, int(y)+padY+12+i*lineH, s, 7.2, 150, colors[i])
	}
}

// 事件轮询（每固定帧由引擎 Update 调用）
func (u *UI) EventLoop(mouseX, mouseY int) {
	u.tick++
	// 推进按钮按下动画（主线程，避免协程并发修改 UI）
	if len(u.pressAnims) > 0 {
		dst := u.pressAnims[:0]
		for _, a := range u.pressAnims {
			if u.tick >= a.endTick {
				if a.sp != nil {
					a.sp.imagesName = a.upImg
				}
				if a.after != nil {
					a.after()
				}
			} else {
				dst = append(dst, a)
			}
		}
		for i := len(dst); i < len(u.pressAnims); i++ {
			u.pressAnims[i] = pressAnim{}
		}
		u.pressAnims = dst
	}
	u.updateHover(mouseX, mouseY)
	if u.skillPanelOpen {
		if idx, ok := u.skillTileAt(mouseX, mouseY); ok {
			u.skillHover = idx
		} else {
			u.skillHover = -1
		}
	} else {
		u.skillHover = -1
	}

	if controller.MouseOnceLeftPress() {
		// 技能选择面板打开时优先处理面板点击
		if u.skillPanelOpen {
			status.Config.ClickHandled = true
			if idx, ok := u.skillTileAt(mouseX, mouseY); ok {
				sk := &skills.List[idx]
				if skills.Player.Has(sk.ID) {
					skills.Player.Select(sk.ID)
					if u.mapManage != nil {
						u.mapManage.ShowToast("已选择技能：" + sk.Name)
					}
				} else if u.mapManage != nil {
					u.mapManage.ShowToast("尚未学习「" + sk.Name + "」：击杀小鬼有几率掉落技能书")
				}
			}
			u.skillPanelOpen = false
			u.skillHover = -1
			return
		}
		// 左键双击左侧血瓶回血（消耗本次点击，不触发走位）
		if !status.Config.IsTakeItem && u.pointOverHPGlobe(mouseX, mouseY) {
			status.Config.ClickHandled = true
			u.doubleClickHPGlobe()
			return
		}
		if status.Config.IsTakeItem && u.heldName != "" {
			status.Config.ClickHandled = true
			// 0) 双击背包里的红/蓝药水或技能书：拿起后原地再点一次即使用
			if isUsableItem(u.heldName) && u.lastUseTick > 0 &&
				u.tick-u.lastUseTick <= hpGlobeDoubleClickTicks &&
				absInt(mouseX-u.lastUseX) <= hpPotionDoubleClickDist &&
				absInt(mouseY-u.lastUseY) <= hpPotionDoubleClickDist {
				u.lastUseTick = -hpGlobeDoubleClickTicks
				consumed := false
				switch {
				case isHPPotion(u.heldName):
					consumed = u.consumeHPPotion(mouseX, mouseY)
				case isMPPotion(u.heldName):
					consumed = u.consumeMPPotion(mouseX, mouseY)
				case skills.IsBook(u.heldName):
					consumed = u.learnSkillBook(u.heldName, mouseX, mouseY)
				}
				if consumed {
					// 拿起时物品已从背包移除，这里清掉手持状态即可完成消耗
					u.clearHeld()
					u.updateHover(mouseX, mouseY)
				}
				return
			}
			// 1) 放到背包面板内：按鼠标附近找空位
			if u.overBagPanel(mouseX, mouseY) {
				var (
					it *storage.Item
					ok bool
				)
				if row, col, inside := u.mouseBagCell(mouseX, mouseY); inside {
					it, ok = u.bag.PlaceNear(u.heldName, row, col)
				} else {
					it, ok = u.bag.PlaceAuto(u.heldName)
				}
				if ok {
					u.addItemSprite(it)
					u.clearHeld()
					u.updateHover(mouseX, mouseY)
				}
				return
			}
			// 2) 放到装备槽
			if slot, ok := u.equipSlotAt(mouseX, mouseY); ok {
				u.equipHeldToSlot(u.heldName, slot)
				u.updateHover(mouseX, mouseY)
				return
			}
			if u.overEquipPanel(mouseX, mouseY) {
				return
			}
			// 3) 点在其它按钮上不误丢弃
			if u.pointOverButton(mouseX, mouseY) {
				return
			}
			// 4) 丢到世界地面
			if u.mapManage != nil {
				u.mapManage.StartDropItem(u.heldName)
			}
			if u.music != nil {
				u.music.PlayMusic("diaoluo.mp3", tools.MUSICMP3)
			}
			u.clearHeld()
			return
		}

		// 未拿物品：先响应 UI 按钮
		if u.clickButtons(mouseX, mouseY) {
			status.Config.ClickHandled = true
			return
		}
		// 拿起背包/装备栏物品
		if status.Config.OpenBag {
			if it := u.itemAtPoint(mouseX, mouseY); it != nil {
				u.pickupItem(it)
				if isUsableItem(it.Name) {
					// 记录第一次点击的位置与时间，供第二次点击判定“双击使用”
					u.lastUseTick = u.tick
					u.lastUseX, u.lastUseY = mouseX, mouseY
				}
				status.Config.ClickHandled = true
				u.updateHover(mouseX, mouseY)
				return
			}
		}
	}

	// 技能面板打开时右键关闭
	if controller.MouseOnceRightPress() && u.skillPanelOpen {
		u.skillPanelOpen = false
		u.skillHover = -1
		status.Config.ClickHandled = true
		return
	}
	// 右键快捷装备/脱下
	if controller.MouseOnceRightPress() && status.Config.OpenBag && !status.Config.IsTakeItem {
		if it := u.itemAtPoint(mouseX, mouseY); it != nil {
			if it.Equipped {
				u.quickUnequip(it)
			} else {
				u.quickEquip(it)
			}
			status.Config.ClickHandled = true
			u.updateHover(mouseX, mouseY)
		}
	}
}

// ---------- 物品与 UI 辅助方法 ----------

func (u *UI) clearHeld() {
	u.heldName = ""
	status.Config.IsTakeItem = false
}

// ClearTempBag 兼容旧接口：清空鼠标上拿着的物品并返回物品名。
func (u *UI) ClearTempBag() string {
	name := u.heldName
	u.clearHeld()
	return name
}

// AddItemToBagByHand 在背包格创建物品 UI（storage.Bag.InsertBag 回调）。
func (u *UI) AddItemToBagByHand(row, col int, itemName string, id int) {
	if it := u.bag.ItemByID(id); it != nil {
		u.addItemSprite(it)
	}
}

func (u *UI) itemSourceSize(name string) (int, int) {
	if sp := findSheetSprite(plist_R_sheet, name); sp != nil {
		return sp.SourceSize.X, sp.SourceSize.Y
	}
	w, h := tools.GetItemsCellSize(name)
	return w * 28, h * 28
}

func (u *UI) bagItemPos(it *storage.Item) (float64, float64) {
	w, h := u.itemSourceSize(it.Name)
	x := float64(bagOriginX+it.Col*cellPix) + float64(it.W*cellPix-w)/2
	y := float64(bagOriginY+it.Row*cellPix) + float64(it.H*cellPix-h)/2
	return x, y
}

func (u *UI) equipItemPos(it *storage.Item) (float64, float64) {
	if it.Slot < 0 || it.Slot >= storage.EquipSlots {
		return 0, 0
	}
	rect := equipSlotRects[it.Slot]
	w, h := u.itemSourceSize(it.Name)
	x := float64(rect.x + (rect.w-w)/2)
	y := float64(rect.y + (rect.h-h)/2)
	return x, y
}

func (u *UI) addItemSprite(it *storage.Item) {
	if it == nil || plist_R_sheet == nil {
		return
	}
	var x, y float64
	if it.Equipped {
		x, y = u.equipItemPos(it)
	} else {
		x, y = u.bagItemPos(it)
	}
	u.ItemsCompents = append(u.ItemsCompents, NewItemSprite(it, plist_R_sheet, x, y))
}

func (u *UI) removeItemSprite(id int) {
	dst := u.ItemsCompents[:0]
	for _, v := range u.ItemsCompents {
		if v.itemID != id {
			dst = append(dst, v)
		}
	}
	for i := len(dst); i < len(u.ItemsCompents); i++ {
		u.ItemsCompents[i] = nil
	}
	u.ItemsCompents = dst
}

func (u *UI) pointOverButton(mx, my int) bool {
	for _, v := range u.Compents {
		if v.hasEvent == 1 && v.isDisplay &&
			mx >= v.clickMinX && mx <= v.clickMaxX && my >= v.clickMinY && my <= v.clickMaxY {
			return true
		}
	}
	return false
}

func (u *UI) clickButtons(mx, my int) bool {
	handled := false
	for _, v := range u.Compents {
		if v.hasEvent == 1 && v.isDisplay &&
			mx >= v.clickMinX && mx <= v.clickMaxX && my >= v.clickMinY && my <= v.clickMaxY {
			if v.f != nil {
				v.f(v)
				handled = true
			}
		}
	}
	return handled
}

func (u *UI) overBagPanel(mx, my int) bool {
	return mx >= bagPanelMinX && mx <= bagPanelMaxX && my >= bagPanelMinY && my <= bagPanelMaxY
}

func (u *UI) overEquipPanel(mx, my int) bool {
	return mx >= equipPanelMinX && mx <= equipPanelMaxX && my >= equipPanelMinY && my <= equipPanelMaxY
}

// mouseBagCell 把鼠标位置转换成背包格坐标（严格限制在物品格区域内）。
func (u *UI) mouseBagCell(mx, my int) (int, int, bool) {
	if mx < bagOriginX || my < bagOriginY {
		return 0, 0, false
	}
	col := (mx - bagOriginX) / cellPix
	row := (my - bagOriginY) / cellPix
	if row < 0 || row >= storage.BagRows || col < 0 || col >= storage.BagCols {
		return 0, 0, false
	}
	return row, col, true
}

func (u *UI) equipSlotAt(mx, my int) (int, bool) {
	for i, r := range equipSlotRects {
		if mx >= r.x && mx < r.x+r.w && my >= r.y && my < r.y+r.h {
			return i, true
		}
	}
	return -1, false
}

// itemAtPoint 返回鼠标位置下的物品（支持多格物品任意格子、装备槽）。
func (u *UI) itemAtPoint(mx, my int) *storage.Item {
	if !status.Config.OpenBag {
		return nil
	}
	if row, col, ok := u.mouseBagCell(mx, my); ok {
		if it := u.bag.ItemAt(row, col); it != nil {
			return it
		}
	}
	if slot, ok := u.equipSlotAt(mx, my); ok {
		if it := u.bag.EquippedAtSlot(slot); it != nil {
			return it
		}
	}
	return nil
}

func (u *UI) updateHover(mx, my int) {
	u.hoverItemID = 0
	if !status.Config.OpenBag || status.Config.IsTakeItem {
		return
	}
	if it := u.itemAtPoint(mx, my); it != nil {
		u.hoverItemID = it.ID
	}
}

func (u *UI) pickupItem(it *storage.Item) {
	if it == nil {
		return
	}
	u.bag.RemoveByID(it.ID)
	u.removeItemSprite(it.ID)
	u.heldName = it.Name
	status.Config.IsTakeItem = true
	u.hoverItemID = 0
}

func (u *UI) equipHeldToSlot(name string, slot int) bool {
	equipped, swapped, ok := u.bag.EquipHeld(name, slot)
	if !ok {
		return false
	}
	if swapped != nil {
		// 被换下的旧装备已在背包中占好位置（保持原 ID），更新其精灵位置
		u.removeItemSprite(swapped.ID)
		u.addItemSprite(swapped)
	}
	u.addItemSprite(equipped)
	if u.heldName == name && status.Config.IsTakeItem {
		u.clearHeld()
	}
	return true
}

func (u *UI) quickEquip(it *storage.Item) {
	slots := storage.PreferredEquipSlots(it.Name)
	if len(slots) == 0 {
		return
	}
	oldRow, oldCol := it.Row, it.Col
	name := it.Name
	// 先从背包拿起
	u.bag.RemoveByID(it.ID)
	u.removeItemSprite(it.ID)
	// 优先放到空的可用槽位，否则交换第一个可用槽位
	slot := slots[0]
	for _, s := range slots {
		if u.bag.EquippedAtSlot(s) == nil {
			slot = s
			break
		}
	}
	if !u.equipHeldToSlot(name, slot) {
		// 失败则放回原格
		if back, ok := u.bag.PlaceAt(name, oldRow, oldCol); ok {
			u.addItemSprite(back)
		}
	}
}

func (u *UI) quickUnequip(it *storage.Item) {
	moved, ok := u.bag.UnequipToBag(it.ID)
	if !ok {
		return
	}
	u.removeItemSprite(it.ID)
	u.addItemSprite(moved)
}

// ToggleSkillPanel 展开/收起技能选择面板（点击右下技能图标或调用此方法）。
func (u *UI) ToggleSkillPanel() {
	u.skillPanelOpen = !u.skillPanelOpen
	if !u.skillPanelOpen {
		u.skillHover = -1
	}
}

// IsPointerOverUI 判断鼠标是否位于可交互 UI 控件/背包面板上。
func (u *UI) IsPointerOverUI(x, y int) bool {
	if u.pointOverButton(x, y) {
		return true
	}
	if status.Config.CurrentGameScence == tools.GAMESCENESTART && u.pointOverHPGlobe(x, y) {
		return true
	}
	if u.skillPanelOpen && u.overSkillPanel(x, y) {
		return true
	}
	if status.Config.OpenBag && (u.overBagPanel(x, y) || u.overEquipPanel(x, y)) {
		return true
	}
	return false
}

// ItemAtlasImage 返回物品图集中该物品的图标及原始像素尺寸（地面掉落物渲染用）。
func ItemAtlasImage(name string) (*ebiten.Image, int, int) {
	if plist_R_sheet == nil || plist_R_png == nil {
		return nil, 0, 0
	}
	sp, ok := plist_R_sheet.Sprites[name+".png"]
	if !ok || sp == nil {
		return nil, 0, 0
	}
	return plist_R_png.SubImage(sp.Frame).(*ebiten.Image), sp.SourceSize.X, sp.SourceSize.Y
}

// 重新绘制鼠标ICON（拿起物品时绘制物品图标跟随鼠标）
func (u *UI) DrawMouseIcon(screen *ebiten.Image, mouseX, mouseY int) {
	if status.Config.IsTakeItem && u.heldName != "" {
		if img, _, _ := u.GetAnimator(tools.PlistR, u.heldName); img != nil {
			b := img.Bounds()
			opMouse.GeoM.Reset()
			opMouse.Filter = ebiten.FilterLinear
			opMouse.GeoM.Translate(float64(mouseX-b.Dx()/2), float64(mouseY-b.Dy()/2))
			screen.DrawImage(img, opMouse)
			return
		}
	}
	opMouse.GeoM.Reset()
	opMouse.Filter = ebiten.FilterLinear
	opMouse.GeoM.Translate(float64(mouseX), float64(mouseY))
	if !change {
		screen.DrawImage(MouseIcon, opMouse)
	} else {
		screen.DrawImage(MouseIconTake, opMouse)
	}
}

func ChangeMouseicon(i uint) {
	switch i {
	case 1:
		change = true
	default:
		change = false
	}
}

// absInt 返回整数绝对值。
func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
