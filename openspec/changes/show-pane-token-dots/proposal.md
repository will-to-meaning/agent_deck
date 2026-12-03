# 窗格 Token 点阵

## Why

用户希望一眼看出每个窗格的输入和输出 Token 用量。

## What Changes

- 在各会话窗格的 Token 累计下方居中显示双色盲文点阵。
- 输入向左延伸，输出向右延伸，新增点逐个飞入。

## Capabilities

### Modified Capabilities

- `workspace` 增加会话窗格的输入和输出点阵。

## Impact

涉及会话 Token 渲染与逐点动效。

## Version

小提案。现有工作区新增窗格用量显示，版本从 `1.10.0` 升至 `1.11.0`。
