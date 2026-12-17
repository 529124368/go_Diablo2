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
	// TargetMonsterAt 返回世界坐标 (wx,wy) 点击到的存活怪物 ID，未点中返回 0
	TargetMonsterAt(wx, wy float64) int
	// MonsterPos 返回指定怪物当前的锚点 (x,y) 与脚底 (footX,footY) 世界坐标；怪物不存在或已死亡时 ok=false
	MonsterPos(id int) (x, y, footX, footY float64, ok bool)
	// CastSkill 在玩家锚点 (px,py) 处释放技能，瞄准/落点世界坐标 (aimX,aimY)，targetID 为锁定怪物 ID（可为 0）
	CastSkill(skillID string, px, py, aimX, aimY float64, targetID int)
	// ShowToast 在屏幕顶部显示一条短提示（如“法力不足”“学会了新技能”）
	ShowToast(msg string)
	// RenderEffects 绘制技能特效（等离子、雷电、火球、护盾、陨石等），offsetX/Y 为相机偏移
	RenderEffects(screen *ebiten.Image, offsetX, offsetY float64)
}
