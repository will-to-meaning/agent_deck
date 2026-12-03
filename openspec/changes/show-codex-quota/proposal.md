# 工作区 Codex 额度条

## Why

用户希望直接在工作区看到 Codex 剩余额度和消耗变化。

## What Changes

- 在工作区底部显示剩余额度百分比和八点额度条，每十秒查询一次。
- 额度下降时让减少的点依次飞离。

## Capabilities

### Modified Capabilities

- `workspace` 新增当前 Codex 账户的额度显示。

## Impact

涉及 Codex app-server 查询与工作区底栏。

## Version

小提案。现有工作区增加账户额度显示，版本从 `1.9.1` 升至 `1.10.0`。
