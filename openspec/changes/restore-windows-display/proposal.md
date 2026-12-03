# 恢复 Windows 显示器

## Why

Deck 在副显示器使用时，重启后应回到原显示器。

## What Changes

- 记录宿主终端最后所在的 Windows 显示器。
- 启动时先恢复显示器位置，再执行现有全屏恢复。

## Capabilities

### Modified Capabilities

- `workspace` 增加 Windows 宿主显示器恢复。

## Impact

涉及 Windows 窗口定位与本地显示设置。

## Version

小提案。为工作区增加恢复宿主显示器的要求，版本从 `1.8.0` 升至 `1.9.0`。
