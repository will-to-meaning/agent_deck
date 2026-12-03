# 工作区

## ADDED Requirements

### Requirement: Codex 账户额度条

工作区 SHALL 显示可用 Codex 账户最长额度窗口的剩余百分比，并每十秒刷新。

#### Scenario: 显示额度

- **WHEN** 工作区收到 Codex 账户额度
- **THEN** 在底栏显示剩余百分比，右侧以八点字符绘制额度条

#### Scenario: 额度减少

- **WHEN** 同一额度窗口的剩余量下降且动效开启
- **THEN** 减少的可见点逐个飞离
