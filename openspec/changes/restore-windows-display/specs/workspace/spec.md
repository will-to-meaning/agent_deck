# 工作区

## ADDED Requirements

### Requirement: 恢复宿主终端显示器

Windows 上的工作区 SHALL 记录可识别的宿主终端所在的显示器，并在下次启动时尝试恢复。

#### Scenario: 原显示器可用

- **WHEN** Deck 启动或由工作区重启，且上次保存的显示器仍连接
- **THEN** 将宿主终端放回该显示器，再恢复保存的全屏状态

#### Scenario: 原显示器不可用

- **WHEN** 上次使用的显示器已断开
- **THEN** 沿用 Windows 当前选择的显示器并继续启动
