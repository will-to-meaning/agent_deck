# 工作区

## ADDED Requirements

### Requirement: 对话气泡与工具可见性

工作区 SHALL 将用户消息显示在右侧、Agent 消息显示在左侧，并允许用户按窗格控制工具显示。

#### Scenario: 区分发言方

- **WHEN** 会话包含用户和 Agent 的消息
- **THEN** 用户和 Agent 的多行消息分别在各自一侧显示，HTML 链接仍可点击

#### Scenario: 查看工具调用

- **WHEN** 用户为当前窗格打开 F1 的「显示细节」
- **THEN** 会话显示工具调用摘要，F2 展开或收起工具输出

#### Scenario: 返回对话

- **WHEN** 用户关闭当前窗格的「显示细节」
- **THEN** 工具调用从对话中隐藏
