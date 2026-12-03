# 从工作区重启 Deck

## Why

用户需要在所有 Agent 窗格空闲时直接重启 Deck。

## What Changes

- 工作区 F1 增加「重启 Deck」。
- 有运行中任务或待填写表单时禁用该选项。
- 重启前按现有退出流程保存工作区并关闭 Agent 进程。

## Capabilities

### Modified Capabilities

- `workspace` 增加安全重启整个应用的入口。

## Impact

涉及工作区选项、终端清理和应用启动。

## Version

小提案。工作区增加重启入口，版本从 `1.6.0` 升至 `1.7.0`。
