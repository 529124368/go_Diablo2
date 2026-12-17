package interfaces

type UIInterface interface {
	// AddItemToBagByHand 在背包格 (row,col) 创建对应物品的 UI 精灵
	AddItemToBagByHand(row, col int, itemName string, id int)
}
