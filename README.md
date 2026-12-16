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





    


