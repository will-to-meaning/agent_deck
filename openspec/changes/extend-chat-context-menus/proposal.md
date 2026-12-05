# Proposal

## Why

中断命令后，恢复的草稿有时需要直接清空。聊天记录里已有的文字也可以直接复用到当前草稿。

## What Changes

- 发送框右键提供拷贝、剪切、粘贴和清空，按选区或整份草稿操作。
- 消息右键菜单新增「复制并粘贴到发送框」，支持所选文字和整条消息。

## Capabilities

### Modified Capabilities

- `workspace` 的聊天发送框和对话文本菜单。

## Impact

涉及 Codex 与 Claude 共用的工作区、发送框及剪贴板操作。

## Version

升次版本至 `1.15.0`，因为现有聊天菜单增加了可见操作并扩展了粘贴行为。
