# NATR 独立维护

本仓库从现役面板源码建立本地维护基线。上游为 [`3922510-creator/natr`](https://github.com/3922510-creator/natr)，源码基线为 `13147e189cddf6896783dd7366e6849afff650a7`；保留 `LICENSE`、`LICENSE-APACHE` 和 `NOTICE`。

- 默认分支 `main`。先在本地提交与测试，部署和发布另行确认；不要将生产环境文件、数据库、密钥、备份、构建产物提交或推送。
- 面板后端：`cd go-backend && CGO_ENABLED=0 go test ./...`；构建用 `CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o paneld ./cmd/paneld`。旧版生产二进制嵌入的是外层工作区的 Git 信息，独立建库后的二进制会嵌入本仓库的 Git 信息。
- 面板前端：`cd vite-frontend && pnpm install --frozen-lockfile && pnpm run build`。构建时按需在仓库外提供 `VITE_APP_VERSION`、`VITE_GITHUB_REPO` 等公开构建变量；生产构建用 `VITE_DEMO=false`，演示构建除外。不要在 Vite 变量中放凭据。
- 独立面板新装见 [deploy/panel/README.md](deploy/panel/README.md)，不使用原版 NATR 镜像或安装入口。
- 组合转发的能力与计量约定见 [COMBO.md](COMBO.md)。节点独有的本地补丁和 systemd 覆盖配置不属于此面板基线，升级 Agent 前单独核对，不能直接用仓库里的通用 Agent 替换现役节点版本。
