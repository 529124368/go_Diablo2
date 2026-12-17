package storage

import (
	"game/interfaces"
	"game/tools"
	"strings"
)

const (
	BagRows    = 4  // 背包行数（纵向格）
	BagCols    = 10 // 背包列数（横向格）
	EquipSlots = 10 // 装备栏格子数
)

// Item 表示背包/装备栏中的一件物品。
// 多格物品在网格中只保存一份，占用区域由 Row/Col/W/H 描述，
// 避免旧版用 "name_i,j" 字符串标记导致占格错乱和删除不干净。
type Item struct {
	ID       int
	Name     string
	W, H     int // 占用的列数、行数
	Row, Col int // 背包内左上角格坐标（Equipped 时无效）
	Equipped bool
	Slot     int // 装备槽位 0..9
}

type Bag struct {
	UI     interfaces.UIInterface
	grid   [BagRows][BagCols]int
	equip  [EquipSlots]int
	items  map[int]*Item
	order  []int
	nextID int
}

func New() *Bag {
	b := &Bag{
		items: make(map[int]*Item),
	}
	b.seed()
	return b
}

func (b *Bag) seed() {
	// 初始背包布局（沿用原版 4x10 网格）
	initial := []struct {
		name     string
		row, col int
	}{
		{"dun-2", 0, 0},
		{"book-lightning", 0, 2},
		{"MP0", 0, 3},
		{"MP0", 0, 4},
		{"box", 1, 3},
		{"dun-4", 1, 6},
		{"HP0", 3, 2},
		{"HP0", 3, 3},
		{"HP0", 3, 4},
		{"HP0", 3, 5},
	}
	for _, s := range initial {
		b.PlaceAt(s.name, s.row, s.col)
	}
	// 初始装备
	equipNames := [...]string{"head-5", "sword-1", "dun-6", "neck", "body-4", "hand", "ring", "blet", "ring", "shose"}
	for slot, name := range equipNames {
		it := b.newItem(name, 0, 0, true, slot)
		b.equip[slot] = it.ID
	}
}

func (b *Bag) newItem(name string, row, col int, equipped bool, slot int) *Item {
	w, h := tools.GetItemsCellSize(name)
	b.nextID++
	it := &Item{
		ID:       b.nextID,
		Name:     name,
		W:        w,
		H:        h,
		Row:      row,
		Col:      col,
		Equipped: equipped,
		Slot:     slot,
	}
	b.items[it.ID] = it
	b.order = append(b.order, it.ID)
	return it
}

func (b *Bag) fill(it *Item) {
	for r := 0; r < it.H; r++ {
		for c := 0; c < it.W; c++ {
			rr, cc := it.Row+r, it.Col+c
			if rr >= 0 && rr < BagRows && cc >= 0 && cc < BagCols {
				b.grid[rr][cc] = it.ID
			}
		}
	}
}

func (b *Bag) clearItemCells(id int) {
	for r := 0; r < BagRows; r++ {
		for c := 0; c < BagCols; c++ {
			if b.grid[r][c] == id {
				b.grid[r][c] = 0
			}
		}
	}
}

func (b *Bag) removeOrder(id int) {
	for i, v := range b.order {
		if v == id {
			b.order = append(b.order[:i], b.order[i+1:]...)
			return
		}
	}
}

// Items 返回所有物品（按加入顺序），用于 UI 初始化。
func (b *Bag) Items() []*Item {
	res := make([]*Item, 0, len(b.order))
	for _, id := range b.order {
		if it := b.items[id]; it != nil {
			res = append(res, it)
		}
	}
	return res
}

func (b *Bag) ItemByID(id int) *Item {
	return b.items[id]
}

func (b *Bag) ItemAt(row, col int) *Item {
	if row < 0 || row >= BagRows || col < 0 || col >= BagCols {
		return nil
	}
	id := b.grid[row][col]
	if id == 0 {
		return nil
	}
	return b.items[id]
}

func (b *Bag) EquippedAtSlot(slot int) *Item {
	if slot < 0 || slot >= EquipSlots {
		return nil
	}
	id := b.equip[slot]
	if id == 0 {
		return nil
	}
	return b.items[id]
}

// CanPlace 判断 w x h 的物品能否放在左上角 (row,col)。
func (b *Bag) CanPlace(w, h, row, col int) bool {
	if w <= 0 || h <= 0 || row < 0 || col < 0 || row+h > BagRows || col+w > BagCols {
		return false
	}
	for r := 0; r < h; r++ {
		for c := 0; c < w; c++ {
			if b.grid[row+r][col+c] != 0 {
				return false
			}
		}
	}
	return true
}

// FindPlacement 寻找放置位置：preferRow < 0 时按行优先取第一个空位；
// 否则在所有可行位置中取离光标最近的一个，实现"拖到哪附近就放哪"。
func (b *Bag) FindPlacement(name string, preferRow, preferCol int) (int, int, bool) {
	w, h := tools.GetItemsCellSize(name)
	hasPref := preferRow >= 0 && preferCol >= 0
	bestR, bestC := -1, -1
	bestScore := 1 << 30
	for r := 0; r+h <= BagRows; r++ {
		for c := 0; c+w <= BagCols; c++ {
			if !b.CanPlace(w, h, r, c) {
				continue
			}
			if !hasPref {
				return r, c, true
			}
			dr := r - preferRow
			dc := c - preferCol
			score := dr*dr + dc*dc
			if score < bestScore {
				bestScore = score
				bestR, bestC = r, c
			}
		}
	}
	if bestR < 0 {
		return 0, 0, false
	}
	return bestR, bestC, true
}

// PlaceAt 在指定位置放置物品（不通过 UI 创建精灵）。
func (b *Bag) PlaceAt(name string, row, col int) (*Item, bool) {
	w, h := tools.GetItemsCellSize(name)
	if !b.CanPlace(w, h, row, col) {
		return nil, false
	}
	it := b.newItem(name, row, col, false, -1)
	b.fill(it)
	return it, true
}

// PlaceNear 在光标附近寻找可用位置放置。
func (b *Bag) PlaceNear(name string, preferRow, preferCol int) (*Item, bool) {
	row, col, ok := b.FindPlacement(name, preferRow, preferCol)
	if !ok {
		return nil, false
	}
	return b.PlaceAt(name, row, col)
}

// PlaceAuto 自动寻找背包空位放置（左上优先）。
func (b *Bag) PlaceAuto(name string) (*Item, bool) {
	row, col, ok := b.FindPlacement(name, -1, -1)
	if !ok {
		return nil, false
	}
	return b.PlaceAt(name, row, col)
}

// InsertBag 捡起物品到背包（供地面拾取调用），成功时通知 UI 创建精灵。
func (b *Bag) InsertBag(name string) bool {
	it, ok := b.PlaceAuto(name)
	if !ok {
		return false
	}
	if b.UI != nil {
		b.UI.AddItemToBagByHand(it.Row, it.Col, it.Name, it.ID)
	}
	return true
}

// RemoveByID 从背包/装备栏移除物品并释放占格，返回被移除的物品信息。
func (b *Bag) RemoveByID(id int) *Item {
	it := b.items[id]
	if it == nil {
		return nil
	}
	if it.Equipped {
		if it.Slot >= 0 && it.Slot < EquipSlots && b.equip[it.Slot] == id {
			b.equip[it.Slot] = 0
		}
	} else {
		b.clearItemCells(id)
	}
	delete(b.items, id)
	b.removeOrder(id)
	return it
}

func itemBase(name string) string {
	if i := strings.IndexByte(name, '-'); i > 0 {
		return name[:i]
	}
	return name
}

// CanEquipInSlot 判断物品能否放入指定装备槽位。
// 槽位：0 头盔 1 左手 2 右手 3 项链 4 铠甲 5 手套 6 左戒指 7 腰带 8 右戒指 9 靴子
func CanEquipInSlot(name string, slot int) bool {
	base := itemBase(name)
	switch slot {
	case 0:
		return base == "head"
	case 1, 2:
		return base == "sword" || base == "futou" || base == "chuizi" || base == "dun"
	case 3:
		return base == "neck"
	case 4:
		return base == "body"
	case 5:
		return base == "hand"
	case 6, 8:
		return base == "ring"
	case 7:
		return base == "blet"
	case 9:
		return base == "shose"
	}
	return false
}

var preferredSlots = map[string][]int{
	"head":   {0},
	"sword":  {1, 2},
	"futou":  {1, 2},
	"chuizi": {1, 2},
	"dun":    {2, 1},
	"neck":   {3},
	"body":   {4},
	"hand":   {5},
	"ring":   {6, 8},
	"blet":   {7},
	"shose":  {9},
}

// PreferredEquipSlots 返回物品优先装备的槽位列表（空数组表示不可装备）。
func PreferredEquipSlots(name string) []int {
	return preferredSlots[itemBase(name)]
}

// EquipHeld 将光标上拿着的物品（已不在背包网格中）装备到指定槽位。
// 若槽位已有装备，会尝试将其自动放回背包；放不下则整体失败不做改变。
func (b *Bag) EquipHeld(name string, slot int) (equipped *Item, swapped *Item, ok bool) {
	if slot < 0 || slot >= EquipSlots || !CanEquipInSlot(name, slot) {
		return nil, nil, false
	}
	if existingID := b.equip[slot]; existingID != 0 {
		ex := b.items[existingID]
		if ex == nil {
			b.equip[slot] = 0
		} else {
			row, col, found := b.FindPlacement(ex.Name, -1, -1)
			if !found {
				return nil, nil, false
			}
			// 将旧装备移到背包空位
			b.equip[slot] = 0
			ex.Equipped = false
			ex.Slot = -1
			ex.Row, ex.Col = row, col
			b.fill(ex)
			swapped = ex
		}
	}
	it := b.newItem(name, 0, 0, true, slot)
	b.equip[slot] = it.ID
	return it, swapped, true
}

// UnequipToBag 将装备栏中的物品脱下并自动放入背包空位（保留原物品 ID）。
func (b *Bag) UnequipToBag(id int) (*Item, bool) {
	it := b.items[id]
	if it == nil || !it.Equipped {
		return nil, false
	}
	row, col, found := b.FindPlacement(it.Name, -1, -1)
	if !found {
		return nil, false
	}
	if it.Slot >= 0 && it.Slot < EquipSlots && b.equip[it.Slot] == id {
		b.equip[it.Slot] = 0
	}
	it.Equipped = false
	it.Slot = -1
	it.Row, it.Col = row, col
	b.fill(it)
	return it, true
}
