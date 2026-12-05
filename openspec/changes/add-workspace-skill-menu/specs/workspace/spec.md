# 工作区

## ADDED Requirements

### Requirement: Codex 技能快捷菜单

在 Codex 聊天草稿的词首输入 $ SHALL 展开当前会话的已启用技能列表。

#### Scenario: 筛选和使用技能

- **WHEN** 用户输入 $ 后筛选技能并按回车确认
- **THEN** 工作区在光标处插入技能标记并保留原草稿。用户发送后，Codex SHALL 收到对应的技能输入。
