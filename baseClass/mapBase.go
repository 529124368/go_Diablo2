package baseClass

import (
	"embed"
	"game/fonts"
	"game/interfaces"
	"game/mapCreator/ds1"
	"game/mapCreator/dt1"
	"game/maps"
	"game/status"

	"github.com/OpenDiablo2/OpenDiablo2/d2common/d2enum"
	"github.com/hajimehoshi/ebiten/v2"
)

var (
	Scale float64 = 1
)

type ImgWall struct {
	Img *ebiten.Image
	H   int
}

type MapBase struct {
	Image        *embed.FS
	BgImage      *ebiten.Image
	Img_Floor    [][]*ebiten.Image
	Img_Wall     [][]ImgWall
	Img_Wall_Add [][]ImgWall
	Blocked      [][]bool // 静态碰撞网格：Blocked[row][col] == true 表示该格不可通行
	DS1          *ds1.DS1
	DT1LIST      []dt1.Tile
	PA           interfaces.Palette
	Fonts        *fonts.FontBase
}

// 加载地图图片
func (m *MapBase) LoadMap() {
	// 旧实现用后台 goroutine 定时清理渲染缓存，既与渲染存在数据竞争，
	// 又因为碰撞直接判断缓存图片是否为空，导致墙图被清掉后可以穿墙。
	// 现在由地图 Update 在固定帧循环中按帧计数调用 ClearMap。
	m.BuildCollision()
}

// BuildCollision 根据 DS1 墙体数据预生成静态可行走网格，与渲染缓存解耦。
func (m *MapBase) BuildCollision() {
	w := status.Config.ReadMapSizeWidth
	h := status.Config.ReadMapSizeHeight
	if w <= 0 || h <= 0 {
		return
	}
	blocked := make([][]bool, h)
	for i := 0; i < h; i++ {
		blocked[i] = make([]bool, w)
	}
	if m.DS1 != nil && len(m.DS1.Walls) > 0 && len(m.DT1LIST) > 0 {
		layer := m.DS1.Walls[0]
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				tile := layer.Tile(x, y)
				if tile == nil || tile.Hidden() || tile.Prop1 == 0 {
					continue
				}
				if maps.GetTiles(int(tile.Style), int(tile.Sequence), tile.Type, m.DT1LIST) != nil {
					blocked[y][x] = true
				}
			}
		}
	}
	m.Blocked = blocked
}

// 改变地图坐标
func (m *MapBase) ChangeMapTranslate(x, y float64) {
	status.Config.CamerOffsetX += x
	status.Config.CamerOffsetY += y
}

// 渲染地图的地砖
func (m *MapBase) RenderFloor(screen *ebiten.Image, offsetX, offsetY float64) {
	//floor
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
				s := m.Img_Floor[i][j]
				if s == nil {
					s = m.GetFloor(i, j)
					m.Img_Floor[i][j] = s
				}
				if s != nil {
					*op = ebiten.DrawImageOptions{}
					op.GeoM.Translate(3280+float64(i)*(-80)+float64(sumX)+offsetX, float64(startY)+float64(j)*40+offsetY)
					op.GeoM.Scale(Scale, Scale)
					screen.DrawImage(s, op)
				}
			}
		}
	}
}

// 渲染地图的建筑
func (m *MapBase) RenderWall(screen *ebiten.Image, offsetX, offsetY float64) {
	//wall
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
				s := m.Img_Wall[i][j].Img
				if s == nil {
					s, h := m.GetWall(i, j)
					m.Img_Wall[i][j].Img = s
					m.Img_Wall[i][j].H = h
				}
				if s != nil {
					*op = ebiten.DrawImageOptions{}
					op.GeoM.Translate(3280+float64(i)*(-80)+float64(sumX)+offsetX, float64(startY)+float64(j)*40+offsetY+float64(m.Img_Wall[i][j].H))
					op.GeoM.Scale(Scale, Scale)
					screen.DrawImage(s, op)
				}
			}
		}
	}
}

// 获取墙体区域（true 表示可行走）
func (m *MapBase) GetBlock1Aera(x, y int) bool {
	if x < 0 || y < 0 || y >= len(m.Blocked) || x >= len(m.Blocked[y]) {
		return false
	}
	return !m.Blocked[y][x]
}

// 动态生成墙体素材
func (m *MapBase) GetWall(i, j int) (*ebiten.Image, int) {
	ds1Tile := m.DS1.Walls[0].Tile(j, i)
	if !ds1Tile.Hidden() && ds1Tile.Prop1 != 0 {
		ds := maps.GetTiles(int(ds1Tile.Style), int(ds1Tile.Sequence), ds1Tile.Type, m.DT1LIST)
		if ds != nil {
			if ds1Tile.Type == d2enum.TileRightPartOfNorthCornerWall {
				dss := maps.GetTiles(int(ds1Tile.Style), int(ds1Tile.Sequence), d2enum.TileLeftPartOfNorthCornerWall, m.DT1LIST)
				if dss != nil && dss[ds1Tile.RandomIndex].Height < ds[ds1Tile.RandomIndex].Height {
					m, h := maps.GetWallTitleImage(dss[ds1Tile.RandomIndex], ds1Tile, m.PA)
					return m, h
				} else {
					m, h := maps.GetWallTitleImage(ds[ds1Tile.RandomIndex], ds1Tile, m.PA)
					return m, h
				}
			} else {
				m, h := maps.GetWallTitleImage(ds[ds1Tile.RandomIndex], ds1Tile, m.PA)
				return m, h
			}
		}
	}
	return nil, 0
}

// 动态生成地面素材
func (m *MapBase) GetFloor(i, j int) *ebiten.Image {
	ds1Tile := m.DS1.Floors[0].Tile(j, i)
	if !ds1Tile.Hidden() && ds1Tile.Prop1 != 0 {
		ds := maps.GetTiles(int(ds1Tile.Style), int(ds1Tile.Sequence), 0, m.DT1LIST)
		if ds != nil {
			return maps.GetTitleImage(ds[ds1Tile.RandomIndex], m.PA)
		}
	}
	return nil
}

// 清理不需要的地图数据
func (m *MapBase) ClearMap() {
	for i := 0; i < status.Config.ReadMapSizeHeight; i++ {
		for j := 0; j < status.Config.ReadMapSizeWidth; j++ {
			if j > status.Config.MapTitleX-status.Config.MapZoom-3 && j < status.Config.MapTitleX+status.Config.MapZoom+3 &&
				i > status.Config.MapTitleY-status.Config.MapZoom-3 && i < status.Config.MapTitleY+status.Config.MapZoom+3 {
				continue
			} else {
				m.Img_Wall[i][j].Img = nil
				m.Img_Wall[i][j].H = 0
				m.Img_Floor[i][j] = nil
			}
		}
	}
}
