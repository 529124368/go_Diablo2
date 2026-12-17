package interfaces

import (
	"github.com/hajimehoshi/ebiten/v2"
)

type MapInterface interface {
	LoadMap()
	ChangeMapTranslate(x, y float64)
	RenderFloor(screen *ebiten.Image, offsetX, offsetY float64)
	RenderWall(screen *ebiten.Image, offsetX, offsetY float64)
	GetBlock1Aera(x, y int) bool
	GetBlock1AeraUpdate(x, y int) bool
	SortLayer(mapX, mapY int)
	RenderDropItems(screen *ebiten.Image, offsetX, offsetY float64, playX, playY float64, mx, my int)
	Render(screen *ebiten.Image, frameIndexFor20, frameIndexFor12 int, offsetX, offsetY float64)
	LoadAnm()
	// Update 固定 60TPS 更新地图上的 NPC/怪物动画、地面物品与掉落逻辑
	Update(mx, my int, playerX, playerY float64)
	// StartDropItem 在玩家脚边开始一次物品掉落（带动画与落点避障）
	StartDropItem(name string)
	// PlayerAttack 结算一次玩家近战攻击（px,py 为玩家锚点，aimX,aimY 为瞄准的世界坐标，skill 为范围技能）
	PlayerAttack(px, py, aimX, aimY float64, skill bool)
}
