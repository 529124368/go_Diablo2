package controller

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

func MouseOnceLeftPress() bool {
	return inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
}

func MouseOnceRightPress() bool {
	return inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight)
}

func MouseRightPress() bool {
	return ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight)
}

func MouseleftPress() bool {
	return ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
}

func MousePressF1() bool {
	return ebiten.IsKeyPressed(ebiten.KeyF1)
}

// PressF1Once 返回 F1 是否在本帧刚被按下（用于单次施法）。
func PressF1Once() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyF1)
}
