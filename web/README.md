# AI Hub 前端界面

本仓库只维护一个前端主题：`berry`（基于 [MartialBE](https://github.com/MartialBE) 的 berry 主题）。

## 构建

```bash
cd web/berry
npm install
npm run build   # 产物自动移动到 web/build/berry，供 Go 的 //go:embed 内嵌
```

`web/THEMES` 仅包含 `berry`，`./build.sh` 会按该文件逐个构建主题。

## 目录

- `web/berry/` — 前端源码（React 18 + MUI 5 + CRA）
- `web/build/` — 构建产物（`web/build/berry/` 由 Go 二进制内嵌，不提交到 git）

## 说明

- 后端默认主题为 `berry`（`common/config/config.go` 的 `Theme`），`THEME` 环境变量可覆盖
- 页面底部的 One API / 作者署名链接为上游 MIT 许可要求，请勿移除
