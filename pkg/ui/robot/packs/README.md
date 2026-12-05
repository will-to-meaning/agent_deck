# 角色包
在本目录中按角色维护配置，构建时把角色和动画一起嵌入 deck.exe。目录名与 robot.json 的 id 相同，order 决定展台顺序。增删角色或调整动画后重新编译，发布时只分发 exe。
 
entrance.json 和 exit.json 可省略。duration 是首页时长（毫秒），展台按外侧先行的节奏压缩播放。layers 按绘制顺序叠加。每个关键帧依次填写时间比例、横坐标、纵坐标、范围。坐标以机器人左上角为原点，一个单位等于一个身体宽度或高度。相邻关键帧平滑插值，只在首尾关键帧之间绘制。
 
figure 以角色中心为锚点等比缩放，第四个数值是相对原尺寸的比例。body 移动角色，wipe 按范围水平显形，stamp 放置 glyph 字符串，ring 按范围扩张回声，curtain 按范围垂下棋盘幕布。color 可填写角色调色板键（如 M）或十六进制 RGB。蜘蛛侠使用 web-swing，entrance 可以通过 reverse 字段填写 exit 倒放离场。
