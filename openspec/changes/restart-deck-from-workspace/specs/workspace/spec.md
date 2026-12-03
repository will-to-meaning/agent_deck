# 工作区

## ADDED Requirements

### Requirement: 重启 Deck

工作区 SHALL 在 F1 菜单末尾依次提供「关闭 Deck」和「重启 Deck」选项。

#### Scenario: 工作区空闲

- **WHEN** 用户确认「重启 Deck」，且没有运行中任务或待填写的表单
- **THEN** 保存当前工作区，清理终端和 Agent 进程，并重新启动 Deck
- **AND** 启动后直接进入工作区，有会话时自动恢复它们和窗口布局

#### Scenario: 工作区有活动任务

- **WHEN** 任一窗格正在运行或等待填写表单
- **THEN** 禁用「重启 Deck」，并在尝试确认时说明原因
