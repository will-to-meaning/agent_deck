# 工作区

## ADDED Requirements

### Requirement: 从聊天工作区打开原生 Agent

工作区 SHALL 在 F1 的菜单中提供打开目标窗格对应的原生 Agent 的入口。

#### Scenario: 打开闲置窗格

- **WHEN** 用户在空闲的窗格选择用原生 Agent 打开
- **THEN** 启动器使用该窗格的 Agent、项目目录和用户配置目录，已有会话使用该会话 ID。启动成功后关闭目标 Deck 窗格。

#### Scenario: 原生窗口启动失败

- **WHEN** 原生 Agent 启动失败
- **THEN** 工作区保留目标窗格并显示错误。
