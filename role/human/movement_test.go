package human

import (
	"game/interfaces"
	"game/status"
	"game/tools"
	"testing"
)

type walkFakeMap struct {
	interfaces.MapInterface
	blocked map[[2]int]bool
}

func (m *walkFakeMap) GetBlock1Aera(x, y int) bool {
	if x < 0 || y < 0 || x >= 20 || y >= 20 {
		return false
	}
	return !m.blocked[[2]int{x, y}]
}

func (m *walkFakeMap) GetBlock1AeraUpdate(x, y int) bool { return m.GetBlock1Aera(x, y) }

// TestWalkAroundWall 验证脚底偏移与网格对齐后，A* 能绕过障碍走到目标格且不会踩进障碍格。
func TestWalkAroundWall(t *testing.T) {
	status.Config.ReadMapSizeWidth = 20
	status.Config.ReadMapSizeHeight = 20
	fm := &walkFakeMap{blocked: map[[2]int]bool{}}
	// 第 10 列的第 0..15 行是墙，底部留 4 格通道
	for y := 0; y < 16; y++ {
		fm.blocked[[2]int{10, y}] = true
	}
	p := NewPlayer(0, 0, tools.IDLE, 0, 0, 0, nil, fm, nil, nil, nil)
	sx, sy := cellAnchor(3, 8)
	p.X, p.Y = sx, sy
	if !p.canStandAt(p.X, p.Y) {
		t.Fatalf("spawn anchor (%.1f,%.1f) should be walkable", p.X, p.Y)
	}
	tx, ty := cellAnchor(14, 8)
	p.setDestination(tx, ty, false)
	if !p.hasTarget {
		t.Fatalf("expected a path around the wall")
	}
	cnt := 0
	steps := 0
	for i := 0; i < 4000 && p.hasTarget; i++ {
		p.PlayerMove(&cnt)
		steps++
		fx, fy := p.X+footOffsetX, p.Y+footOffsetY
		cx, cy := tools.GetFloorPositionAt(fx, fy)
		if fm.blocked[[2]int{cx, cy}] {
			t.Fatalf("player walked into blocked cell (%d,%d) at anchor (%.1f,%.1f)", cx, cy, p.X, p.Y)
		}
		// 运动中不能瞬移
		if p.State == tools.Walk || p.State == tools.RUN {
			if i > 0 && p.X == sx && p.Y == sy && steps > 1 {
				t.Fatalf("player never moved")
			}
		}
	}
	if p.hasTarget {
		fx, fy := p.X+footOffsetX, p.Y+footOffsetY
		cx, cy := tools.GetFloorPositionAt(fx, fy)
		t.Fatalf("player did not reach destination after %d ticks, at cell (%d,%d)", steps, cx, cy)
	}
	fx, fy := p.X+footOffsetX, p.Y+footOffsetY
	cx, cy := tools.GetFloorPositionAt(fx, fy)
	if cx != 14 || cy != 8 {
		t.Fatalf("ended at cell (%d,%d), want (14,8) (anchor %.1f,%.1f)", cx, cy, p.X, p.Y)
	}
	t.Logf("reached target in %d ticks, anchor=(%.1f,%.1f) foot=(%.1f,%.1f)", steps, p.X, p.Y, fx, fy)
}
