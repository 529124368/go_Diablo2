package status

var Config *StatusManage

type StatusManage struct {
	ChangeScenceFlg, DoorCountFlg, LoadingFlg bool
	MusicIsPlay                               bool
	OpenBag, OpenMiniPanel                    bool
	IsWalk, IsRun, IsAttack                   bool
	PlayerMaxHP, PlayerHP                     int  // 玩家生命值 / 最大生命值
	PlayerMaxMP, PlayerMP                     int  // 玩家法力值 / 最大法力值
	PlayerDead                                bool // 玩家是否阵亡
	ReviveTicks                               int  // 阵亡后剩余复活倒计时（tick）
	PlayerHurtFlash                           int  // 受击闪烁剩余 tick
	CalculateEnd                              bool
	UIOFFSETX                                 int
	ShadowOffsetX, ShadowOffsetY              int
	PLAYERCENTERX, PLAYERCENTERY              int64
	IsTakeItem, IsTakeJoyStick                bool //是否拿起物品/是否使用摇杆
	ClickHandled                              bool //本帧鼠标点击是否已被 UI 或地面物品拾取消耗
	PointerOverUI                             bool //鼠标当前是否位于 UI 控件/面板上
	CamerOffsetX, CamerOffsetY                float64
	ReadMapSizeWidth, ReadMapSizeHeight       int
	MapTitleX, MapTitleY                      int
	MapZoom                                   int
	CurrentGameScence                         int
	DisPlayDebugInfo                          bool        //是否显示Debug信息
	DisplaySort                               bool        //人物和物体渲染顺序
	Queue                                     chan []byte //消息队列
	IsNetPlay                                 bool        //是否联网游玩
	IsMobile                                  bool        //是否手机端
}

func NewStatusManage() *StatusManage {
	n := &StatusManage{
		PlayerMaxHP:   100,
		PlayerHP:      100,
		PlayerMaxMP:   100,
		PlayerMP:      100,
		IsWalk:        true,
		UIOFFSETX:     0,
		ShadowOffsetX: -60,
		ShadowOffsetY: -10,
		PLAYERCENTERX: 790 / 2, //LAYOUTX/2
		PLAYERCENTERY: 480 / 2, //LAYOUTY/2
		//玩家初始位置偏移设置
		CamerOffsetX: -5280 + 790/2,
		CamerOffsetY: -1880 + 480/2,
		//读取地图的尺寸
		ReadMapSizeWidth:  0,
		ReadMapSizeHeight: 0,
		//玩家初始逻辑地图坐标
		MapTitleX: 36,
		MapTitleY: 11,
		//
		MapZoom:           8,
		CurrentGameScence: 1,
		Queue:             make(chan []byte),
		//IsNetPlay:         true, //是否联网
		IsMobile: false,
	}
	return n
}

// 初始化
func init() {
	Config = NewStatusManage()
}
