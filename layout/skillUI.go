package layout

import (
	"fmt"
	"game/skills"
	"game/status"
	"game/tools"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/fzipp/texturepacker"
	"github.com/hajimehoshi/ebiten/v2"
)

const (
	leftSkillBtnX  = 204
	leftSkillBtnY  = 441
	rightSkillBtnX = 562
	rightSkillBtnY = 441
	skillBtnPix    = 30

	skillPanelW  = 286
	skillPanelH  = 158
	skillTileW   = 48
	skillTileH   = 54
	skillTileGap = 6
)

// findSheetSprite 在物品图集中查找精灵；像 book-lightning 这种带后缀的技能书
// 没有独立图标，自动回退到基础图标 book.png。
func findSheetSprite(sheet *texturepacker.SpriteSheet, name string) *texturepacker.Sprite {
	if sheet == nil {
		return nil
	}
	if sp, ok := sheet.Sprites[name+".png"]; ok && sp != nil {
		return sp
	}
	if i := strings.IndexByte(name, '-'); i > 0 {
		if sp, ok := sheet.Sprites[name[:i]+".png"]; ok && sp != nil {
			return sp
		}
	}
	return nil
}

// skillShortName 返回技能选择面板里用的短名（避免 48px 格子放不下 5 个字）。
func skillShortName(id string) string {
	switch id {
	case "lightning":
		return "雷电"
	case "chain":
		return "连锁"
	case "fireball":
		return "火球"
	case "frostnova":
		return "冰霜"
	case "meteor":
		return "陨石"
	case "plasma":
		return "等离子"
	case "missiles":
		return "飞弹"
	case "blink":
		return "闪现"
	case "shield":
		return "魔法盾"
	case "holylight":
		return "圣光"
	}
	return id
}

func isMPPotion(name string) bool {
	return name == "MP0"
}

// isUsableItem 判断物品是否支持“双击使用”（红/蓝药水、技能书）。
func isUsableItem(name string) bool {
	return isHPPotion(name) || isMPPotion(name) || skills.IsBook(name)
}

// skillPanelX/Y 返回技能选择面板左上角屏幕坐标（贴着右下角技能按钮上方）。
func (u *UI) skillPanelX() int { return tools.LAYOUTX - skillPanelW - 6 }
func (u *UI) skillPanelY() int { return 480 - 104 - skillPanelH - 4 }

func (u *UI) overSkillPanel(mx, my int) bool {
	px, py := u.skillPanelX(), u.skillPanelY()
	return mx >= px-2 && mx <= px+skillPanelW+2 && my >= py-2 && my <= py+skillPanelH+2
}

// skillTileRect 返回第 i 个技能格在屏幕上的左上角坐标与宽高。
func (u *UI) skillTileRect(i int) (x, y, w, h int) {
	px, py := u.skillPanelX(), u.skillPanelY()
	col := i % 5
	row := i / 5
	x = px + 10 + col*(skillTileW+skillTileGap)
	y = py + 26 + row*(skillTileH+skillTileGap)
	return x, y, skillTileW, skillTileH
}

// skillTileAt 返回鼠标所在的技能格下标。
func (u *UI) skillTileAt(mx, my int) (int, bool) {
	for i := range skills.List {
		x, y, w, h := u.skillTileRect(i)
		if mx >= x && mx < x+w && my >= y && my < y+h {
			return i, true
		}
	}
	return -1, false
}

// drawSkillTile 绘制一个带渐变光效与单字图标的技能格。
func (u *UI) drawSkillTile(screen *ebiten.Image, x, y, size int, glyph string, r, g, b, alpha float64, selected bool) {
	// 外框（选中时金色高亮）
	if selected {
		u.drawRect(screen, float64(x-1), float64(y-1), float64(size+2), float64(size+2), 1.0, 0.84, 0.42, 0.95*alpha)
	} else {
		u.drawRect(screen, float64(x-1), float64(y-1), float64(size+2), float64(size+2), 0.08, 0.07, 0.06, 0.95*alpha)
	}
	// 深色底
	u.drawRect(screen, float64(x), float64(y), float64(size), float64(size), 0.05, 0.05, 0.08, 0.96*alpha)
	// 渐变光晕：下部亮、上部深
	u.drawRect(screen, float64(x+1), float64(y+1), float64(size-2), float64(size-2), r*0.42, g*0.42, b*0.42, 0.95*alpha)
	u.drawRect(screen, float64(x+1), float64(y+1), float64(size-2), float64(size-2)/2, r*0.55, g*0.55, b*0.55, 0.42*alpha)
	u.drawRect(screen, float64(x+2), float64(y+size/2), float64(size-4), float64(size-size/2-2), r*0.95, g*0.95, b*0.95, 0.28*alpha)
	// 四角高光
	u.drawRect(screen, float64(x+2), float64(y+2), 3, 3, 1, 1, 1, 0.55*alpha)
	u.drawRect(screen, float64(x+size-5), float64(y+size-5), 3, 3, r, g, b, 0.75*alpha)
	// 单字
	if u.fCont != nil && glyph != "" {
		face := uint8(4)
		baseline := y + size/2 + 7
		if size >= 34 {
			face = 3
			baseline = y + size/2 + 11
		}
		tw := u.fCont.Measure(face, glyph)
		tx := x + (size-tw)/2
		u.fCont.Render(screen, face, tx+1, baseline+1, glyph, 7.2, 150, color.RGBA{R: 0, G: 0, B: 0, A: uint8(200 * alpha)})
		u.fCont.Render(screen, face, tx, baseline, glyph, 7.2, 150, color.RGBA{R: 255, G: 250, B: 235, A: uint8(255 * alpha)})
	}
}

// drawLockedSkillTile 绘制尚未学习的技能格。
func (u *UI) drawLockedSkillTile(screen *ebiten.Image, x, y, size int) {
	u.drawRect(screen, float64(x-1), float64(y-1), float64(size+2), float64(size+2), 0.10, 0.10, 0.12, 0.9)
	u.drawRect(screen, float64(x), float64(y), float64(size), float64(size), 0.07, 0.07, 0.09, 0.96)
	u.drawRect(screen, float64(x+2), float64(y+2), float64(size-4), float64(size-4), 0.12, 0.12, 0.15, 0.5)
	if u.fCont != nil {
		tw := u.fCont.Measure(4, "?")
		u.fCont.Render(screen, 4, x+(size-tw)/2, y+size/2+7, "?", 7.2, 150, color.RGBA{R: 120, G: 124, B: 136, A: 220})
	}
}

// drawCooldownOverlay 在技能格上绘制冷却遮罩与剩余秒数。
func (u *UI) drawCooldownOverlay(screen *ebiten.Image, x, y, size int, cd, cdMax int) {
	if cd <= 0 {
		return
	}
	ratio := 1.0
	if cdMax > 0 {
		ratio = float64(cd) / float64(cdMax)
	}
	if ratio > 1 {
		ratio = 1
	}
	if ratio < 0 {
		ratio = 0
	}
	u.drawRect(screen, float64(x), float64(y), float64(size), float64(size)*ratio, 0.02, 0.02, 0.03, 0.68)
	if u.fCont != nil {
		txt := fmt.Sprintf("%.1f", float64(cd)/60.0)
		tw := u.fCont.Measure(1, txt)
		u.fCont.Render(screen, 1, x+(size-tw)/2+1, y+size/2+4, txt, 7.2, 150, color.RGBA{R: 0, G: 0, B: 0, A: 220})
		u.fCont.Render(screen, 1, x+(size-tw)/2, y+size/2+3, txt, 7.2, 150, color.RGBA{R: 255, G: 244, B: 200, A: 255})
	}
}

// drawSkillButtons 绘制底部左右两个技能按钮上的图标：
// 左侧为普通攻击（右键点怪），右侧为当前选中的魔法技能（点击打开技能选择面板）。
func (u *UI) drawSkillButtons(screen *ebiten.Image, mx, my int) {
	// 左：普通攻击
	u.drawSkillTile(screen, leftSkillBtnX+1, leftSkillBtnY+1, skillBtnPix-2, "斩", 1.0, 0.45, 0.25, 1.0, false)
	// 右：当前魔法技能
	sk := skills.Player.Selected()
	if sk == nil {
		u.drawSkillTile(screen, rightSkillBtnX+1, rightSkillBtnY+1, skillBtnPix-2, "?", 0.45, 0.45, 0.55, 0.85, false)
	} else {
		u.drawSkillTile(screen, rightSkillBtnX+1, rightSkillBtnY+1, skillBtnPix-2, sk.Glyph, sk.R, sk.G, sk.B, 1.0, true)
		if cd := skills.Player.Cooldown(sk.ID); cd > 0 {
			u.drawCooldownOverlay(screen, rightSkillBtnX+1, rightSkillBtnY+1, skillBtnPix-2, cd, sk.Cooldown)
		} else if status.Config.PlayerMP < sk.ManaCost {
			// 法力不足：蓝色暗罩提示
			u.drawRect(screen, float64(rightSkillBtnX+1), float64(rightSkillBtnY+1), skillBtnPix-2, skillBtnPix-2, 0.04, 0.10, 0.30, 0.55)
		}
	}

	// 悬停说明
	hint := ""
	if mx >= leftSkillBtnX && mx <= leftSkillBtnX+skillBtnPix && my >= leftSkillBtnY && my <= leftSkillBtnY+skillBtnPix {
		hint = "右键点击怪物：普通攻击"
	} else if mx >= rightSkillBtnX && mx <= rightSkillBtnX+skillBtnPix && my >= rightSkillBtnY && my <= rightSkillBtnY+skillBtnPix {
		if sk != nil {
			hint = fmt.Sprintf("左键施放：%s（消耗%d法力）· 点击切换技能", sk.Name, sk.ManaCost)
		} else {
			hint = "尚未学习魔法 · 点击查看技能"
		}
	}
	if hint != "" && u.fCont != nil {
		tw := u.fCont.Measure(1, hint)
		w := float64(tw + 14)
		bx := float64(rightSkillBtnX+skillBtnPix/2) - w/2
		if strings.HasPrefix(hint, "右键") {
			bx = float64(leftSkillBtnX+skillBtnPix/2) - w/2
		}
		if bx < 4 {
			bx = 4
		}
		if bx+w > float64(tools.LAYOUTX)-4 {
			bx = float64(tools.LAYOUTX) - w - 4
		}
		by := float64(leftSkillBtnY - 24)
		u.drawRect(screen, bx-1, by-1, w+2, 19, 0.35, 0.28, 0.16, 0.92)
		u.drawRect(screen, bx, by, w, 17, 0.04, 0.04, 0.05, 0.92)
		u.fCont.Render(screen, 1, int(bx)+7, int(by)+13, hint, 7.2, 150, color.RGBA{R: 255, G: 232, B: 170, A: 255})
	}
}

// drawSkillPanel 绘制技能选择面板：已学会的技能显示彩色图标与短名，未学会显示锁定格。
func (u *UI) drawSkillPanel(screen *ebiten.Image, mx, my int) {
	if !u.skillPanelOpen || u.fCont == nil {
		return
	}
	px, py := u.skillPanelX(), u.skillPanelY()
	// 悬停格：以当前鼠标位置为准（EventLoop 中也会同步），保证渲染与输入一致
	hoverIdx := u.skillHover
	if idx, ok := u.skillTileAt(mx, my); ok {
		hoverIdx = idx
	}
	// 外框与底
	u.drawRect(screen, float64(px-2), float64(py-2), skillPanelW+4, skillPanelH+4, 0.42, 0.35, 0.22, 0.95)
	u.drawRect(screen, float64(px), float64(py), skillPanelW, skillPanelH, 0.055, 0.055, 0.075, 0.95)
	u.drawRect(screen, float64(px), float64(py), skillPanelW, 20, 0.14, 0.12, 0.10, 0.96)
	u.drawRect(screen, float64(px), float64(py+19), skillPanelW, 1, 0.55, 0.46, 0.26, 0.85)
	title := fmt.Sprintf("选择魔法技能  %d/%d", skills.Player.LearnedCount(), len(skills.List))
	u.fCont.Render(screen, 1, px+8, py+14, title, 7.2, 150, color.RGBA{R: 255, G: 232, B: 168, A: 255})
	// 右侧小提示
	u.fCont.Render(screen, 1, px+skillPanelW-60, py+14, "左键选择", 7.0, 150, color.RGBA{R: 150, G: 150, B: 158, A: 230})

	for i := range skills.List {
		sk := &skills.List[i]
		tx, ty, _, _ := u.skillTileRect(i)
		learned := skills.Player.Has(sk.ID)
		hovered := hoverIdx == i
		if hovered {
			u.drawRect(screen, float64(tx-2), float64(ty-2), skillTileW+4, skillTileH+4, 0.95, 0.82, 0.42, 0.45)
		}
		if !learned {
			u.drawLockedSkillTile(screen, tx+5, ty+2, 38)
			name := "未学习"
			tw := u.fCont.Measure(1, name)
			u.fCont.Render(screen, 1, tx+(skillTileW-tw)/2, ty+50, name, 7.0, 150, color.RGBA{R: 120, G: 124, B: 136, A: 230})
			continue
		}
		selected := skills.Player.SelectedID() == sk.ID
		u.drawSkillTile(screen, tx+5, ty+2, 38, sk.Glyph, sk.R, sk.G, sk.B, 1.0, selected)
		if cd := skills.Player.Cooldown(sk.ID); cd > 0 {
			u.drawCooldownOverlay(screen, tx+5, ty+2, 38, cd, sk.Cooldown)
		}
		name := skillShortName(sk.ID)
		tw := u.fCont.Measure(1, name)
		col := color.RGBA{R: 236, G: 232, B: 220, A: 255}
		if selected {
			col = color.RGBA{R: 255, G: 230, B: 150, A: 255}
		}
		u.fCont.Render(screen, 1, tx+(skillTileW-tw)/2, ty+50, name, 7.0, 150, col)
	}

	// 悬停详情
	if hoverIdx >= 0 && hoverIdx < len(skills.List) {
		sk := &skills.List[hoverIdx]
		learned := skills.Player.Has(sk.ID)
		lines := []string{sk.Name, fmt.Sprintf("消耗 %d 法力 · 冷却 %.1f 秒", sk.ManaCost, float64(sk.Cooldown)/60.0), sk.Desc}
		if !learned {
			lines[1] = "尚未学习 · 击杀小鬼有几率掉落技能书"
		}
		maxW := 0
		for _, s := range lines {
			if w := u.fCont.Measure(1, s); w > maxW {
				maxW = w
			}
		}
		w := float64(maxW + 14)
		h := float64(len(lines)*14 + 10)
		x := float64(mx + 16)
		y := float64(my - 10)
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
		u.drawRect(screen, x-1, y-1, w+2, h+2, 0.42, 0.35, 0.22, 0.95)
		u.drawRect(screen, x, y, w, h, 0.04, 0.04, 0.05, 0.92)
		cols := []color.RGBA{
			{R: 255, G: 232, B: 168, A: 255},
			{R: 190, G: 214, B: 240, A: 255},
			{R: 215, G: 215, B: 215, A: 255},
		}
		for i, s := range lines {
			u.fCont.Render(screen, 1, int(x)+7, int(y)+5+12+i*14, s, 7.2, 150, cols[i])
		}
	}
	// 面板底部操作提示
	if hoverIdx < 0 {
		u.fCont.Render(screen, 1, px+8, py+skillPanelH-5, "击杀红色小鬼有几率掉落技能书", 7.0, 150, color.RGBA{R: 132, G: 136, B: 148, A: 220})
	}
}

// drawSkillUI 绘制技能按钮图标、技能选择面板、法力数值、操作提示与读条飘字等。
func (u *UI) drawSkillUI(screen *ebiten.Image, mx, my int) {
	if status.Config.CurrentGameScence != tools.GAMESCENESTART {
		return
	}
	u.drawSkillButtons(screen, mx, my)
	u.drawMPText(screen)
	u.drawSkillPanel(screen, mx, my)
	// 开局操作提示（前 15 秒淡出）
	if u.fCont != nil && !status.Config.OpenBag && !status.Config.IsTakeItem && u.tick < 900 {
		guide := "右键点怪：普通攻击    右键点地：移动    左键/F1：释放魔法    点击右侧图标切换技能"
		tw := u.fCont.Measure(1, guide)
		alpha := 0.75
		if u.tick > 780 {
			alpha = 0.75 * float64(900-u.tick) / 120.0
		}
		w := float64(tw + 16)
		u.drawRect(screen, 6, 4, w, 18, 0.04, 0.04, 0.05, 0.55*alpha)
		u.fCont.Render(screen, 1, 14, 17, guide, 7.2, 150, color.RGBA{R: 230, G: 224, B: 206, A: uint8(230 * alpha)})
	}
}

// drawMPText 在右侧蓝瓶上方显示法力数值（缺蓝时变红提醒）。
func (u *UI) drawMPText(screen *ebiten.Image) {
	if u.fCont == nil {
		return
	}
	gx, gy, gw, _ := u.mpGlobeRect()
	text := fmt.Sprintf("MP %d/%d", status.Config.PlayerMP, status.Config.PlayerMaxMP)
	col := color.RGBA{R: 150, G: 210, B: 255, A: 255}
	if sk := skills.Player.Selected(); sk != nil && status.Config.PlayerMP < sk.ManaCost {
		col = color.RGBA{R: 255, G: 120, B: 100, A: 255}
	}
	tw := u.fCont.Measure(1, text)
	x := int(gx+gw/2) - tw/2
	y := int(gy) - 4
	u.fCont.Render(screen, 1, x+1, y+1, text, 7.2, 150, color.RGBA{R: 0, G: 0, B: 0, A: 220})
	u.fCont.Render(screen, 1, x, y, text, 7.2, 150, col)
}

// ---------- 蓝瓶 / 技能书使用 ----------

// showColoredText 与 showHealText 类似，但可指定飘字颜色（用于蓝量/学习提示）。
func (u *UI) showColoredText(text string, tx, ty, ttl int, col color.RGBA) {
	u.hpHealText = text
	u.hpHealUntil = u.tick + ttl
	u.hpHealX, u.hpHealY = tx, ty
	u.hpHealColored = true
	u.hpHealColor = col
}

// consumeMPPotion 双击蓝瓶：按最大法力的小比例回蓝，返回 true 表示已消耗。
func (u *UI) consumeMPPotion(mx, my int) bool {
	if status.Config.PlayerDead || status.Config.PlayerMaxMP <= 0 {
		return false
	}
	if status.Config.PlayerMP >= status.Config.PlayerMaxMP {
		u.showColoredText("法力已满", mx, my-18, 40, color.RGBA{R: 190, G: 210, B: 235, A: 255})
		return false
	}
	restore := int(math.Ceil(float64(status.Config.PlayerMaxMP) * skills.ManaPotionRatio))
	if restore < 1 {
		restore = 1
	}
	if status.Config.PlayerMP+restore > status.Config.PlayerMaxMP {
		restore = status.Config.PlayerMaxMP - status.Config.PlayerMP
	}
	status.Config.PlayerMP += restore
	u.showColoredText(fmt.Sprintf("+%d 法力", restore), mx, my-18, 45, color.RGBA{R: 110, G: 185, B: 255, A: 255})
	return true
}

// learnSkillBook 双击技能书学习对应技能；返回 true 表示技能书被消耗。
func (u *UI) learnSkillBook(bookName string, mx, my int) bool {
	id := skills.IDFromBook(bookName)
	sk := skills.Get(id)
	if sk == nil {
		return false
	}
	if skills.Player.Has(id) {
		u.showColoredText("已学会·"+sk.Name, mx, my-18, 40, color.RGBA{R: 200, G: 200, B: 205, A: 255})
		return false
	}
	if !skills.Player.Learn(id) {
		return false
	}
	u.showColoredText("学会 "+sk.Name, mx, my-18, 60, color.RGBA{R: 255, G: 232, B: 150, A: 255})
	if u.mapManage != nil {
		u.mapManage.ShowToast("学会新技能「" + sk.Name + "」！点击右侧技能图标可切换")
	}
	return true
}

// mpGlobeRect 返回右侧蓝瓶的屏幕矩形。
func (u *UI) mpGlobeRect() (x, y, w, h float64) {
	if len(u.Compents) > 9 && u.Compents[9] != nil {
		sp := u.Compents[9]
		return sp.imagex, sp.imagey, float64(sp.size.width), float64(sp.size.height)
	}
	return 684, 387, 80, 80
}

// drawMPGlobe 根据玩家当前法力值绘制右侧蓝瓶：
// 已损失的法力用暗色球体打底，剩余法力按比例从瓶底向上填充。
func (u *UI) drawMPGlobe(screen *ebiten.Image, sp *Sprite) {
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
	// 空瓶底图：压暗表示已消耗的法力
	emptyOp := *sp.op
	emptyOp.ColorM.Scale(0.08, 0.12, 0.24, 1)
	screen.DrawImage(img, &emptyOp)

	ratio := 0.0
	if status.Config.PlayerMaxMP > 0 {
		ratio = float64(status.Config.PlayerMP) / float64(status.Config.PlayerMaxMP)
	}
	if ratio <= 0 {
		return
	}
	if ratio >= 1 {
		op := *sp.op
		screen.DrawImage(img, &op)
		return
	}
	fill := int(fh*ratio + 0.5)
	if fill <= 0 {
		return
	}
	sub := img.SubImage(image.Rect(b.Min.X, b.Max.Y-fill, b.Max.X, b.Max.Y)).(*ebiten.Image)
	op := *sp.op
	op.GeoM.Translate(0, fh-float64(fill))
	screen.DrawImage(sub, &op)
}
