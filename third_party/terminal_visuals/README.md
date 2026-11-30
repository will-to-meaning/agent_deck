# Terminal Visuals

一个零第三方依赖的 Go 模块，提供终端主题、扇形菜单、对话框、边缘渐隐、双线开合、坐标插值、短闪、渐变、扫光、缓动和星点。调用方设置选项文案和行为，并用自己的渲染器绘制。

```go
import visual "github.com/will-to-meaning/terminal_visuals"

palette := visual.Ink()
sweep := visual.Sweep{Duration: 600 * time.Millisecond, Radius: 8}
band := sweep.At(elapsed, width)
color := visual.Mix(palette.Accent, palette.Highlight, band.Strength(x))
```

`PaneFan` 根据屏幕和窗格的矩形坐标计算菜单起点、出线方向和选项位置。`ChildFan` 从上一级的选中项出发，为子菜单重新计算布局。`FanDirection.Action` 将方向键映射为切换选项、进入或返回。`FanAt` 控制连接线和选项的展开顺序，`ShadeRegions` 提供背景淡化范围；调用方负责绘制和执行业务操作。

`visual.Dialog` 提供居中圆角面板、带焦点扫光的三行描边按钮，以及双线展开动画。把标题、正文、按钮文案和当前选项传给 `Dialog.Draw`，通过回调接收坐标、文本与颜色。传入当前渲染器的文字宽度和裁切函数，可正确对齐中文。应用负责按键、按钮行为和帧调度。将 `OpenAge` 或 `FocusAge` 设为负值即可关闭对应动效。

`CrossingBands` 提供周期性的双向光带，`MergingBands` 将两束光收至指定位置并短暂闪光。用 `Band.Strength` 计算每格强度，应用自行定义状态、色彩和触发时机。

独立仓库发布版本标签后，各项目可以更新模块版本并重新构建。本地联调可用 Go workspace 指向正在编辑的模块。首次发布前，AgentDeck 使用仓库里附带的 `v0.5.0` 源码快照，单独检出 AgentDeck 也能构建。

运行 `go test ./...` 验证这个模块。
