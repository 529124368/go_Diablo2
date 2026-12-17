package human

import (
	"container/heap"
	"game/engine/ws/pb"
	"game/status"
	"game/tools"
	"math"
)

const (
	// 角色逻辑脚点相对锚点的偏移：与角色精灵实际画出来的脚底位置对齐
	//（站立帧脚底约在锚点下方 30px、略偏左 3px），
	// 这样碰撞、寻路、拾取范围、战斗距离都和玩家看到的角色位置一致。
	footOffsetX = -3.0
	footOffsetY = 30.0

	diagCost   = 1.4142135623730951
	maxStepLen = 64.0 // 单次寻路最大搜索半径（格）
)

// 脚底碰撞采样点：中心 + 前后左右，形成很小的碰撞体积。
// 相比旧版只取一个点，可以避免贴墙时一半身体插进障碍或门框过不去。
var footSamples = [...]struct{ x, y float64 }{
	{0, 0}, {7, 0}, {-7, 0}, {0, 4}, {0, -4},
}

type gridPoint struct{ x, y int }

type waypoint struct{ x, y float64 }

type astarNode struct {
	idx int
	f   float64
}

type astarHeap []astarNode

func (h astarHeap) Len() int            { return len(h) }
func (h astarHeap) Less(i, j int) bool  { return h[i].f < h[j].f }
func (h astarHeap) Swap(i, j int)       { h[i], h[j] = h[j], h[i] }
func (h *astarHeap) Push(x interface{}) { *h = append(*h, x.(astarNode)) }
func (h *astarHeap) Pop() interface{} {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}

// tileWalkable 判断逻辑格是否可通行（越界视为不可通行）。
func (p *Player) tileWalkable(x, y int) bool {
	w := status.Config.ReadMapSizeWidth
	h := status.Config.ReadMapSizeHeight
	if x < 0 || y < 0 || x >= w || y >= h {
		return false
	}
	if p.map_c == nil {
		return true
	}
	return p.map_c.GetBlock1Aera(x, y) || p.map_c.GetBlock1AeraUpdate(x, y)
}

// canStandAt 判断锚点位于 (ax,ay) 时脚底是否与障碍重叠。
func (p *Player) canStandAt(ax, ay float64) bool {
	fx := ax + footOffsetX
	fy := ay + footOffsetY
	for _, s := range footSamples {
		tx, ty := tools.GetFloorPositionAt(fx+s.x, fy+s.y)
		if !p.tileWalkable(tx, ty) {
			return false
		}
	}
	return true
}

// footCellOfAnchor 求锚点对应的脚底逻辑格。
func footCellOfAnchor(ax, ay float64) (int, int) {
	return tools.GetFloorPositionAt(ax+footOffsetX, ay+footOffsetY)
}

// nearestWalkableCell 在目标格被障碍占用时，向四周找到最近的可通行格。
func (p *Player) nearestWalkableCell(gx, gy int) (int, int, bool) {
	w := status.Config.ReadMapSizeWidth
	h := status.Config.ReadMapSizeHeight
	if gx >= 0 && gy >= 0 && gx < w && gy < h && p.tileWalkable(gx, gy) {
		return gx, gy, true
	}
	const maxRadius = 10
	for r := 1; r <= maxRadius; r++ {
		best := math.MaxFloat64
		bx, by := -1, -1
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if absInt(dx) != r && absInt(dy) != r {
					continue
				}
				x, y := gx+dx, gy+dy
				if x < 0 || y < 0 || x >= w || y >= h || !p.tileWalkable(x, y) {
					continue
				}
				d := float64(dx*dx + dy*dy)
				if d < best {
					best = d
					bx, by = x, y
				}
			}
		}
		if bx >= 0 {
			return bx, by, true
		}
	}
	return 0, 0, false
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func octile(ax, ay, bx, by int) float64 {
	dx := math.Abs(float64(ax - bx))
	dy := math.Abs(float64(ay - by))
	if dx < dy {
		return dy + (diagCost-1)*dx
	}
	return dx + (diagCost-1)*dy
}

var dirs8 = [8][2]int{
	{1, 0}, {-1, 0}, {0, 1}, {0, -1},
	{1, 1}, {1, -1}, {-1, 1}, {-1, -1},
}

// findTilePath 在静态网格上做 8 向 A* 寻路，返回不含起点、包含终点的格子序列。
func (p *Player) findTilePath(sx, sy, gx, gy int) ([]gridPoint, bool) {
	w := status.Config.ReadMapSizeWidth
	h := status.Config.ReadMapSizeHeight
	if w <= 0 || h <= 0 {
		return nil, false
	}
	if sx == gx && sy == gy {
		return nil, true
	}
	n := w * h
	gScore := make([]float64, n)
	came := make([]int, n)
	closed := make([]bool, n)
	for i := 0; i < n; i++ {
		gScore[i] = math.Inf(1)
		came[i] = -1
	}
	start := sy*w + sx
	goal := gy*w + gx
	gScore[start] = 0

	open := &astarHeap{}
	heap.Init(open)
	heap.Push(open, astarNode{idx: start, f: octile(sx, sy, gx, gy)})

	found := false
	for open.Len() > 0 {
		cur := heap.Pop(open).(astarNode)
		if closed[cur.idx] {
			continue
		}
		closed[cur.idx] = true
		if cur.idx == goal {
			found = true
			break
		}
		cx, cy := cur.idx%w, cur.idx/w
		for _, d := range dirs8 {
			nx, ny := cx+d[0], cy+d[1]
			if nx < 0 || ny < 0 || nx >= w || ny >= h || !p.tileWalkable(nx, ny) {
				continue
			}
			if d[0] != 0 && d[1] != 0 {
				// 禁止贴着墙角斜穿
				if !p.tileWalkable(cx+d[0], cy) || !p.tileWalkable(cx, cy+d[1]) {
					continue
				}
			}
			ni := ny*w + nx
			if closed[ni] {
				continue
			}
			step := 1.0
			if d[0] != 0 && d[1] != 0 {
				step = diagCost
			}
			tentative := gScore[cur.idx] + step
			if tentative < gScore[ni] {
				gScore[ni] = tentative
				came[ni] = cur.idx
				heap.Push(open, astarNode{idx: ni, f: tentative + octile(nx, ny, gx, gy)})
			}
		}
	}
	if !found {
		return nil, false
	}
	rev := make([]gridPoint, 0, 16)
	for cur := goal; cur != start; cur = came[cur] {
		if cur < 0 || came[cur] < 0 {
			return nil, false
		}
		rev = append(rev, gridPoint{cur % w, cur / w})
	}
	path := make([]gridPoint, len(rev))
	for i := range rev {
		path[i] = rev[len(rev)-1-i]
	}
	return path, true
}

// cellAnchor 把一个脚底格子换算成对应的角色锚点坐标。
// 落点取在逻辑格菱形的中心（瓦片原点正下方 40px），避免站在格角时脚底采样点蹭到相邻障碍格。
func cellAnchor(cx, cy int) (float64, float64) {
	wx, wy := tools.TileToWorld(cx, cy)
	return wx - footOffsetX, wy + 40 - footOffsetY
}

// setDestination 为点选移动规划路径（A*）。
func (p *Player) setDestination(ax, ay float64, direct bool) {
	p.directMode = direct
	p.path = p.path[:0]
	p.pathIdx = 0
	p.stuckTicks = 0
	p.replanTries = 0
	if direct {
		p.destX, p.destY = ax, ay
		p.hasTarget = true
		p.FlagCanAction = true
		return
	}

	gx, gy := footCellOfAnchor(ax, ay)
	tx, ty, ok := p.nearestWalkableCell(gx, gy)
	if !ok {
		p.clearTarget()
		return
	}
	sx, sy := footCellOfAnchor(p.X, p.Y)
	if !p.tileWalkable(sx, sy) {
		tx0, ty0, ok0 := p.nearestWalkableCell(sx, sy)
		if !ok0 {
			p.clearTarget()
			return
		}
		sx, sy = tx0, ty0
	}
	cells, ok := p.findTilePath(sx, sy, tx, ty)
	if !ok {
		p.clearTarget()
		return
	}
	for i, c := range cells {
		cax, cay := cellAnchor(c.x, c.y)
		// 最后一格若正是点击的格子且点击点本身可以站立，则使用精确点击点作为终点，操作更跟手
		if i == len(cells)-1 && c.x == gx && c.y == gy && p.canStandAt(ax, ay) {
			cax, cay = ax, ay
		}
		p.path = append(p.path, waypoint{cax, cay})
	}
	if len(cells) == 0 {
		if p.canStandAt(ax, ay) {
			p.path = append(p.path, waypoint{ax, ay})
		} else {
			cax, cay := cellAnchor(tx, ty)
			p.path = append(p.path, waypoint{cax, cay})
		}
	}
	p.destX, p.destY = ax, ay
	p.hasTarget = len(p.path) > 0
	p.FlagCanAction = p.hasTarget
}

// setDirectTarget 设置直接转向目标（手机摇杆 / 已规划路径外的连续移动）。
func (p *Player) setDirectTarget(ax, ay float64) {
	p.directMode = true
	p.path = p.path[:0]
	p.pathIdx = 0
	p.stuckTicks = 0
	p.replanTries = 0
	p.destX, p.destY = ax, ay
	p.hasTarget = true
	p.FlagCanAction = true
}

// clearTarget 清空当前移动目标与路径。
func (p *Player) clearTarget() {
	p.path = p.path[:0]
	p.pathIdx = 0
	p.hasTarget = false
	p.directMode = false
	p.FlagCanAction = false
	p.stuckTicks = 0
	p.replanTries = 0
}

// stepToward 朝目标点移动一步（按轴分离检测，可沿墙滑动），返回是否产生了位移。
func (p *Player) stepToward(tx, ty, step float64) (bool, bool) {
	dx := tx - p.X
	dy := ty - p.Y
	dist := math.Hypot(dx, dy)
	if dist <= 1e-6 {
		return false, true
	}
	if dist <= step {
		// 剩余距离很小：分轴贴近终点，尽量精确落位
		moved := false
		if dx != 0 && p.canStandAt(tx, p.Y) {
			p.X = tx
			moved = true
		}
		if dy != 0 && p.canStandAt(p.X, ty) {
			p.Y = ty
			moved = true
		}
		return moved, dist <= 1.0
	}
	vx := dx / dist * step
	vy := dy / dist * step
	moved := false
	// 轴分离：X 被挡仍可沿 Y 滑动，反之亦然
	if vx != 0 {
		if p.canStandAt(p.X+vx, p.Y) {
			p.X += vx
			moved = true
		}
	}
	if vy != 0 {
		if p.canStandAt(p.X, p.Y+vy) {
			p.Y += vy
			moved = true
		}
	}
	return moved, false
}

// replan 在路径被阻挡/卡住时，从当前位置重新寻路到原目标。
func (p *Player) replan() {
	if p.directMode {
		p.clearTarget()
		return
	}
	destX, destY := p.destX, p.destY
	tries := p.replanTries
	p.setDestination(destX, destY, false)
	p.replanTries = tries + 1
}

// PlayerMove 更新本机玩家移动：沿路径点或直接目标移动，轴分离滑动碰撞。
func (p *Player) PlayerMove(count *int) {
	// 攻击/技能动作进行中不移动
	if p.State == tools.ATTACK || p.State == tools.SkILL {
		return
	}
	speed := tools.SPEED
	if !status.Config.IsWalk {
		speed = tools.SPEED_RUN
	}
	step := speed / 60.0
	oldX, oldY := p.X, p.Y
	moved := false

	if p.hasTarget {
		if p.directMode {
			m, _ := p.stepToward(p.destX, p.destY, step)
			moved = m
			if !m && math.Hypot(p.destX-p.X, p.destY-p.Y) > step+0.5 {
				// 直接被障碍挡住（摇杆顶墙）：停下即可，摇杆继续推会再给新目标
				p.stuckTicks++
			}
		} else {
			for p.pathIdx < len(p.path) {
				wp := p.path[p.pathIdx]
				dist := math.Hypot(wp.x-p.X, wp.y-p.Y)
				if dist <= step {
					beforeX, beforeY := p.X, p.Y
					p.stepToward(wp.x, wp.y, step)
					if p.X != beforeX || p.Y != beforeY {
						moved = true
					}
					if math.Hypot(wp.x-p.X, wp.y-p.Y) <= 0.8 {
						p.pathIdx++
						p.stuckTicks = 0
						continue
					}
					p.stuckTicks++
				} else {
					m, _ := p.stepToward(wp.x, wp.y, step)
					if m {
						moved = true
						p.stuckTicks = 0
					} else {
						p.stuckTicks++
					}
				}
				break
			}
			if p.pathIdx >= len(p.path) {
				p.clearTarget()
			} else if p.stuckTicks > 20 {
				// 卡住超过约 0.3 秒：重新规划，重试两次仍失败就停下，避免反复寻路
				if p.replanTries >= 2 {
					p.clearTarget()
				} else {
					p.replan()
				}
			}
		}
	}

	dx := p.X - oldX
	dy := p.Y - oldY
	stillMoving := p.hasTarget && moved

	if moved && (dx != 0 || dy != 0) {
		// 相机跟随（按实际位移，滑动时也自然跟手）
		status.Config.CamerOffsetX -= dx
		status.Config.CamerOffsetY -= dy
		// 朝向由实际位移向量计算（16 向）
		p.Direction = tools.Dir16FromVector(dx, dy)
		p.OldDirection = p.Direction
		wantState := tools.Walk
		if !status.Config.IsWalk {
			wantState = tools.RUN
		}
		if p.State != wantState {
			p.State = wantState
			p.Counts = 0
		}
		status.Config.IsRun = true
		p.FlagCanAction = true
		// 网络同步（%2 降频）
		if status.Config.IsNetPlay && p.WsCon != nil && *count%2 == 0 {
			act := "w"
			if !status.Config.IsWalk {
				act = "r"
			}
			ps := &pb.Player{
				Name:  p.PlayerName,
				X:     p.X,
				Y:     p.Y,
				Dir:   uint32(p.Direction),
				State: act,
			}
			p.WsCon.SendMessage(true, "@@Move", "", "", ps)
		}
	} else if !stillMoving && p.State != tools.ATTACK && p.State != tools.SkILL {
		if p.State == tools.Walk || p.State == tools.RUN {
			p.State = tools.IDLE
			p.Counts = 0
		}
		p.FlagCanAction = false
	}

	// 玩家停止（保留一次网络 MoveEnd）
	if !stillMoving {
		if p.State == tools.IDLE && status.Config.IsRun {
			status.Config.IsRun = false
			if status.Config.IsNetPlay && p.WsCon != nil {
				ps := &pb.Player{
					Name: p.PlayerName,
					X:    p.X,
					Y:    p.Y,
				}
				p.WsCon.SendMessage(true, "@@MoveEnd", "", "", ps)
			}
		}
	}
}
