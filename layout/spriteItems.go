package layout

import (
	"game/storage"

	"github.com/fzipp/texturepacker"
	"github.com/hajimehoshi/ebiten/v2"
)

// SpriteItems 背包/装备栏物品的渲染精灵。
// 点击、悬停、拖拽、多格占位判定都通过 storage.Bag 的网格完成，
// 精灵只负责按物品位置绘制图标。
type SpriteItems struct {
	Sprite
	itemID int
}

func newSpriteItems() *SpriteItems {
	s := &SpriteItems{}
	s.op = new(ebiten.DrawImageOptions)
	s.op.Filter = ebiten.FilterLinear
	s.hasEvent = 0
	s.layer = 1
	s.isDisplay = true
	return s
}

// NewItemSprite 根据物品与图集创建物品精灵，坐标为图标左上角屏幕坐标。
func NewItemSprite(item *storage.Item, sheet *texturepacker.SpriteSheet, x, y float64) *SpriteItems {
	s := newSpriteItems()
	s.itemID = item.ID
	s.SetPosition(x, y)
	if sp, ok := sheet.Sprites[item.Name+".png"]; ok && sp != nil {
		s.size.width = sp.SourceSize.X
		s.size.height = sp.SourceSize.Y
	}
	s.AddImage(item.Name)
	return s
}
