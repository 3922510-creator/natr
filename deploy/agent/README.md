# NATR Agent 自托管候选包

从本仓库的 `go-agent/` 构建 Linux AMD64 和 ARM64，不需要开启 GitHub Actions，也不需要把私有仓库凭据传给节点。Realm 仍使用原安装脚本固定的上游版本及 SHA-256。

```bash
bash deploy/agent/build.sh 1.0.5-combo.1 https://z.uske.cn/agent-releases /path/to/new-bundle
(cd /path/to/new-bundle && sha256sum -c SHA256SUMS)
```

命令仅生成候选文件，不发布。安装脚本固定在 `<发布根地址>/agent-<版本号>/` 下载 Agent，内嵌两个架构的摘要；不回退到上游 Agent。后续发布只将产物放入对应版本目录，禁止用新二进制覆盖旧版本。不要发布节点配置、密钥或构建工作树。发布前通过可信渠道核对 `install.sh` 的 SHA-256，然后才运行安装脚本。

先在独立测试节点验收安装、连接测试面板、TCP/UDP 转发、保留配置升级和回退，再决定是否切换生产面板的安装入口。深圳节点的 Realm 低端口绑定补丁及 systemd drop-in 必须另行核对，不能用通用包直接覆盖。此打包入口不会改面板或现役节点。

发布到可信 HTTPS 静态目录后，面板可配置 `NATR_AGENT_ARTIFACT_ROOT`（与打包地址相同）、`NATR_AGENT_VERSION=agent-<版本号>` 及 `NATR_INSTALL_SCRIPT_SHA256`（`install.sh.sha256` 的第一列）。只读公开安装产物即可，不需要 GitHub Token。私有容器镜像需要节点单独取得 GHCR 读取权限；自托管地址只影响原生安装脚本，不改变镜像地址。

也可用 `bash deploy/agent/build.sh <版本号> --github-release <新目录>` 构建完整 GitHub Release 对应的安装脚本。私有仓库可先在有权限的机器下载并校验 Agent 压缩包，传到目标机并解压，再用 `sudo env NATR_AGENT_LOCAL_BUNDLE="$PWD" bash ./install.sh` 从当前目录安装 Agent。仍需访问 Realm 的固定版本地址，不是完全离线安装；不要在节点上保存 GitHub Token。
