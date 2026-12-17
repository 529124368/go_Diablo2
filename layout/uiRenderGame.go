package layout

import (
	"game/interfaces"
	"game/status"
	"game/tools"

	"github.com/hajimehoshi/ebiten/v2"
)

// 加载进入游戏UI
func (u *UI) LoadGameImages() {
	u.ClearSlice(10)
	//UI
	plist, _ := u.image.ReadFile("resource/UI/UI.png")
	plist_json, _ := u.image.ReadFile("resource/UI/UI.json")
	pli, pic := tools.GetImageFromPlistPaletted(plist, plist_json)
	plist_sheet = pli
	plist_png = ebiten.NewImageFromImage(pic)
	//itemns
	plist, _ = u.image.ReadFile("resource/items/items.png")
	plist_json, _ = u.image.ReadFile("resource/items/items.json")
	pli1, pic1 := tools.GetImageFromPlist(plist, plist_json)
	plist_R_sheet = pli1
	plist_R_png = ebiten.NewImageFromImage(pic1)
	//
	var len float64 = 0
	name := "0000"
	_, Y, _ := u.GetImagesSize(tools.PlistN, name)
	u.AddComponent(QuickCreate(len, 480-float64(Y), name, plist_sheet, 0, nil), tools.ISNORCOM)

	name = "HP"
	_, Y, _ = u.GetImagesSize(tools.PlistN, name)
	u.AddComponent(QuickCreate(28, 480-float64(Y+13), name, plist_sheet, 0, nil), tools.ISNORCOM)

	len += 115

	name = "chisha"
	X, Y, _ := u.GetImagesSize(tools.PlistN, name)
	u.AddComponent(QuickCreate(len, 480-float64(Y), name, plist_sheet, 0, nil), tools.ISNORCOM)

	len += float64(X)

	name = "0001"
	X, Y, _ = u.GetImagesSize(tools.PlistN, name)
	u.AddComponent(QuickCreate(len, 480-float64(Y), name, plist_sheet, 0, nil), tools.ISNORCOM)

	len += float64(X)

	name = "0002"
	X, Y, _ = u.GetImagesSize(tools.PlistN, name)
	u.AddComponent(QuickCreate(len, 480-float64(Y), name, plist_sheet, 0, nil), tools.ISNORCOM)

	len += float64(X)

	name = "0003"
	X, Y, _ = u.GetImagesSize(tools.PlistN, name)
	u.AddComponent(QuickCreate(len, 480-float64(Y), name, plist_sheet, 0, nil), tools.ISNORCOM)

	len += float64(X)

	name = "0004"
	X, Y, _ = u.GetImagesSize(tools.PlistN, name)
	u.AddComponent(QuickCreate(len, 480-float64(Y), name, plist_sheet, 0, nil), tools.ISNORCOM)
	len += float64(X)

	name = "liehuo"
	_, Y, _ = u.GetImagesSize(tools.PlistN, name)
	u.AddComponent(QuickCreate(629, 480-float64(Y), name, plist_sheet, 0, nil), tools.ISNORCOM)

	name = "0005"
	_, Y, _ = u.GetImagesSize(tools.PlistN, name)
	u.AddComponent(QuickCreate(len, 480-float64(Y), name, plist_sheet, 0, nil), tools.ISNORCOM)

	name = "MP"
	_, Y, _ = u.GetImagesSize(tools.PlistN, name)
	u.AddComponent(QuickCreate(684, 480-float64(Y+13), name, plist_sheet, 1, nil), tools.ISNORCOM)

	// 底部左侧按钮：普通攻击（右键点怪），图标由 drawSkillButtons 叠加绘制
	name = "skill_btn"
	u.AddComponent(QuickCreate(204, 441, name, plist_sheet, 0, func(i interfaces.SpriteInterface) {
		if isClick.CompareAndSwap(false, true) {
			u.pressButton(i.(*Sprite), "skill_btn_down", func() { isClick.Store(false) })
			if u.mapManage != nil {
				u.mapManage.ShowToast("右键点击怪物：普通攻击；左键/F1：释放魔法技能")
			}
		}
	}, true), tools.ISNORCOM)
	// 底部右侧按钮：当前魔法技能图标，点击展开/收起技能选择面板
	u.AddComponent(QuickCreate(562, 441, name, plist_sheet, 0, func(i interfaces.SpriteInterface) {
		if isClick.CompareAndSwap(false, true) {
			u.pressButton(i.(*Sprite), "skill_btn_down", func() { isClick.Store(false) })
			u.ToggleSkillPanel()
		}
	}, true), tools.ISNORCOM)

	//注册跑步走路动作切换
	name = "walk_button"
	u.AddComponent(QuickCreate(254, 451, name, plist_sheet, 0, func(i interfaces.SpriteInterface) {
		if isClick.CompareAndSwap(false, true) {
			sp := i.(*Sprite)
			wasWalk := status.Config.IsWalk
			downImg, finalImg := "walk_button_down", "run_button"
			if !wasWalk {
				downImg, finalImg = "run_button_down", "walk_button"
			}
			u.pressButton(sp, downImg, func() {
				sp.imagesName = finalImg
				status.Config.IsWalk = !wasWalk
				isClick.Store(false)
			})
		}
	}, true), tools.ISNORCOM)

	//描画装备栏和包裹UI
	name = "eq_0"
	X, _, _ = u.GetImagesSize(tools.PlistN, name)
	u.AddComponent(QuickCreate(395, 0, name, plist_sheet, 0, nil), tools.ISHIDDEN)

	len += float64(X)

	name = "eq_1"
	u.AddComponent(QuickCreate(395+256, 0, name, plist_sheet, 0, nil), tools.ISHIDDEN)

	len = 395
	name = "bag_0"
	X, _, _ = u.GetImagesSize(tools.PlistN, name)
	u.AddComponent(QuickCreate(395, 176, name, plist_sheet, 0, nil), tools.ISHIDDEN)

	len += float64(X)
	name = "bag_1"
	u.AddComponent(QuickCreate(395+256, 176, name, plist_sheet, 0, nil), tools.ISHIDDEN)

	//关闭装备栏按钮
	name = "close_btn_on"
	u.AddComponent(QuickCreate(414, 384, name, plist_sheet, 0, func(i interfaces.SpriteInterface) {
		if isClick.CompareAndSwap(false, true) {
			u.pressButton(i.(*Sprite), "close_btn_down", func() {
				u.setHidden(tools.ISHIDDEN)
				for _, v := range u.MiniPanelCompents {
					v.SetPosition(100, 0)
					if v.clickMaxX != 0 {
						v.clickMinX += 100
						v.clickMaxX += 100
					}
				}
				//恢复因打开包裹导致的人物偏移
				status.Config.UIOFFSETX = 0
				//恢复影子偏移
				status.Config.ShadowOffsetX = -60
				//恢复玩家中心位置
				status.Config.PLAYERCENTERX = 395
				//恢复地图偏移
				if u.mapManage != nil {
					u.mapManage.ChangeMapTranslate(200, 0)
				}
				isClick.Store(false)
			})
		}
	}, true), tools.ISHIDDEN)

	// 按结构化背包数据统一生成背包与装备栏物品精灵
	for _, it := range u.bag.Items() {
		u.addItemSprite(it)
	}

	//注册mini板打开按钮
	name = "open_minipanel_btn"
	u.AddComponent(QuickCreate(390, 443, name, plist_sheet, 0, func(i interfaces.SpriteInterface) {
		if isClick.CompareAndSwap(false, true) {
			sp := i.(*Sprite)
			if status.Config.OpenMiniPanel {
				u.setHidden(tools.ISMINICOM)
				u.pressButton(sp, "open_minipanel_down", func() {
					sp.imagesName = "close_minipanel_btn"
					isClick.Store(false)
				})
			} else {
				u.SetDisplay(tools.ISMINICOM)
				u.pressButton(sp, "close_minipanel_down", func() {
					sp.imagesName = "open_minipanel_btn"
					isClick.Store(false)
				})
			}
		}
	}, true), tools.ISNORCOM)
	//注册mini板
	name = "miniPanel"
	X, _, _ = u.GetImagesSize(tools.PlistN, name)
	baseX := float64(tools.LAYOUTX/2 - X/2)
	u.AddComponent(QuickCreate(baseX, 406, name, plist_sheet, 0, nil), tools.ISMINICOM)
	baseX += 4
	//
	name = "mini_menu_man"
	X, _, _ = u.GetImagesSize(tools.PlistN, name)
	u.AddComponent(QuickCreate(baseX, 410, name, plist_sheet, 0, nil), tools.ISMINICOM)
	//
	baseX += float64(X) + 4
	name = "mini_menu_eq"
	u.AddComponent(QuickCreate(baseX, 410, name, plist_sheet, 0, func(i interfaces.SpriteInterface) {
		if isClick.CompareAndSwap(false, true) {
			sp := i.(*Sprite)
			u.pressButton(sp, "mini_menu_eq_down", func() {
				if !status.Config.OpenBag {
					//判断MINI板子的最左端坐标是否超过最大极限
					if x, _ := u.MiniPanelCompents[0].GetPosition(); x > 209 {
						//设置因打开包裹导致的人物偏移
						status.Config.UIOFFSETX = -200
						//修改地图偏移
						if u.mapManage != nil {
							u.mapManage.ChangeMapTranslate(-200, 0)
						}
						//修改玩家中心位置
						status.Config.PLAYERCENTERX -= 200
						//修改人物影子偏移
						status.Config.ShadowOffsetX = status.Config.ShadowOffsetX - 5
						for _, v := range u.MiniPanelCompents {
							v.SetPosition(-100, 0)
							if v.clickMinX != 0 || v.clickMaxX != 0 {
								v.clickMinX -= 100
								v.clickMaxX -= 100
							}
						}
					}
				}
				u.SetDisplay(tools.ISHIDDEN)
				isClick.Store(false)
			})
		}
	}, true), tools.ISMINICOM)
	X, _, _ = u.GetImagesSize(tools.PlistN, name)
	baseX += float64(X) + 4
	name = "mini_menu_j"
	X, _, _ = u.GetImagesSize(tools.PlistN, name)
	u.AddComponent(QuickCreate(baseX, 410, name, plist_sheet, 0, nil), tools.ISMINICOM)
	baseX += float64(X) + 4
	name = "mini_menu_m"
	X, _, _ = u.GetImagesSize(tools.PlistN, name)
	u.AddComponent(QuickCreate(baseX, 410, name, plist_sheet, 0, nil), tools.ISMINICOM)
	baseX += float64(X) + 4
	name = "mini_menu_mess"
	X, _, _ = u.GetImagesSize(tools.PlistN, name)
	u.AddComponent(QuickCreate(baseX, 410, name, plist_sheet, 0, nil), tools.ISMINICOM)
	baseX += float64(X) + 4
	name = "mini_menu_s"
	X, _, _ = u.GetImagesSize(tools.PlistN, name)
	u.AddComponent(QuickCreate(baseX, 410, name, plist_sheet, 0, nil), tools.ISMINICOM)
	baseX += float64(X) + 4
	name = "mini_menu_st"
	u.AddComponent(QuickCreate(baseX, 410, name, plist_sheet, 0, nil), tools.ISMINICOM)

	u.setHidden(tools.ISHIDDEN)
	u.setHidden(tools.ISMINICOM)

}
