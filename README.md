# golang开发的《暗黑破怀神2 Demo》  Diablo2_Demo

写着玩 Just For Fun


## 本代码是游戏客户端代码，不是服务器端代码

### 运行方法（已升级到新版 Go）
```bash
# 环境要求：Go >= 1.25（Ebiten v2.10.7 的最低要求）
# 依赖会自动下载，国内建议设置代理：
go env -w GOPROXY=https://goproxy.cn,direct

# 直接运行
go run .

# 或编译为可执行文件（Windows）
go build -o Diablo2.exe .

# 目录内已附带编译好的 Diablo2.exe，双击即可运行
```

### 本次升级与优化记录（2026-12）
- **工具链**：Go 1.20 → 1.25；Ebiten v2.4.16 → v2.10.7（旧版 oto/glfw 与新版 Go 不兼容，无法编译）。
- **性能**：移除全部 16 处手动 `runtime.GC()` 调用。这些强制 STW 的调用原本散布在场景切换和按钮回调中，是游戏卡顿的主因；新版 Go 的 GC 可自动高效管理。
- **内存**：软内存上限由 300MB 调整为 512MB，减少纹理加载期的 GC 抖动。
- **健壮性**：渲染期 panic 由 `log.Fatal`（直接杀进程）改为记录日志并丢弃当前帧；修复 `main.go` 中 `defer` 位置错误导致的连接清理失效。
- **bug 修复**：修复 `mouseIconCopy` 值拷贝 `ebiten.Image`（内含 mutex）的问题，改为指针保存（`go vet` 检出）。
- 已验证：`go build` 通过、`go vet` 无告警、程序可正常启动并持续运行（资源/字体/图集加载正常）。

### 操控手感 / UI / 性能优化（第二轮 2026-12）
- **移动手感**：修复 `GetMouseController` 只在方向变化时赋速度、同向移动速度掉 0 导致的“走两步一停”；移动中不再播原地转体动画，取消转体造成的移动停顿。
- **出招更跟手**：右键攻击 / F1 技能可直接打断移动立刻出招；技能音效只在进入技能状态时播放一次，避免按住 F1 每帧重复触发音频协程。
- **点击 UI 不再误触移动**：新增 `UI.IsPointerOverUI`，点按钮或背包物品时角色不会往点击处走。
- **点击去抖**：UI 事件由“按住每帧触发”改为按下边沿只触发一次；全局 `isClick` 改为 `atomic.Bool`，消除回调协程与主循环的数据竞争。
- **渲染热路径**：地砖/墙体/火台/掉落物等循环里复用 `DrawImageOptions`，去掉每块地砖一次的堆分配；血条与技能指示器同样改为栈上复用。
- **NPC/怪物寻路**：修复 `make([]AIEndPoint, N)` 后再 append 产生的 N 个零值路径点，AI 不再先空等数秒/走向原点。
- **音频并发**：音效池与 BGM 加互斥锁保护，关闭的播放器及时移出池，修复切换音效后可能复用已关闭播放器、并发读写池的问题。
- **UI 整洁**：物品悬停提示由占位文案 `属性:xx…` 改为真实物品名称；鼠标滚轮缩放限制在 4–16，避免缩放到地图不可见。
- 已验证：`go vet` 无告警、Windows `go build` 通过、启动运行 8 秒无异常。

## 控制说明

  1.键盘F键
    全局画面切换
  
  2.键盘Q键
    手机PC操作切换
    
  3.键盘D键
    显示Debug信息
       
  4.F1键
    野蛮人呐喊
    
  5.鼠标左键
    移动
    
  6.鼠标右键
    攻击
  
    
   
## 截图

![image](https://user-images.githubusercontent.com/22612129/206830882-bb40e960-2a99-442c-9d1f-841eca3c1ca5.png)

![image](https://user-images.githubusercontent.com/22612129/206830890-f60843f5-238c-40d7-a2ef-c02a89c825fb.png)

![image](https://user-images.githubusercontent.com/22612129/206830892-ed8c8dd5-fe98-4b18-9141-5848b1d8132f.png)

![image](https://user-images.githubusercontent.com/22612129/206830944-bb33f3c2-b7ee-46c7-a01b-c8dbf35c8c3a.png)

![image](https://user-images.githubusercontent.com/22612129/206830973-0f2e1cbf-cdae-4180-9d77-378a430d5c29.png)





    


