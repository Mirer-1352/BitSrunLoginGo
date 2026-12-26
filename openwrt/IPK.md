# BitSrunLogin-Go · OpenWrt IPK 1226版

主程序基于 v1.6.8。整合包和分包均支持按线路探测、独立重连、LuCI 设置和日志。适用于带 `opkg` 和 JavaScript 版 LuCI 的固件。仅提供 `apk` 的固件不能直接安装 IPK。请勿改扩展名、强制指定架构或强制覆盖文件。

## 选包

在路由器上查看可用架构、当前安装和剩余空间。通过 LuCI 上传前也建议核对一次。

```sh
opkg print-architecture
opkg list-installed | grep bitsrunlogin-go
df -h / /tmp /overlay
```

文件名末尾应与设备输出的具体架构名一致。例如 `aarch64_cortex-a53` 和 `aarch64_generic` 分别有各自的包。`all` 仅用于独立的 LuCI 界面包。主程序解压后约 9 至 11 MB，请为软件包、临时解压和配置预留空间。

| 设备现状 | 从哪选 | 安装内容 |
| --- | --- | --- |
| 没装过，或已安装本分支的整合包 | `full/` | 只选一个架构匹配的 `luci-app-bitsrunlogin-go-full_*.ipk`，含主程序、配置、服务、设置页和日志页 |
| 已安装 `bitsrunlogin-go` 或 `luci-app-bitsrunlogin-go` | `split/` | 同架构的 `bitsrunlogin-go_*.ipk` 和通用的 `luci-app-bitsrunlogin-go_*_all.ipk` |
| 只需命令行和服务 | `split/` | 只安装对应架构的 `bitsrunlogin-go_*.ipk` |

整合包和同名分包互斥。已经有原版插件时请直接用分包升级。以前用过手工覆盖包的设备也按照 `opkg list-installed` 中的包名选择。若曾手工更改启动脚本或页面，请另外备份，升级会更新这些程序文件。

## 安装

1. 从能够直连路由器的局域网操作。已有账号配置时，先备份 `/etc/config/bitsrunlogin-go`，记录旧版本并保留原安装包。备份包含登录信息，请保存在安全位置。升级可能短暂重启自动认证服务。

   ```sh
   if [ -f /etc/config/bitsrunlogin-go ]; then
       umask 077
       backup="/tmp/bitsrun-$(date +%Y%m%d-%H%M%S).uci"
       cp /etc/config/bitsrunlogin-go "$backup" && echo "$backup"
   fi
   ```

   `/tmp` 在重启后会清空，请另存一份备份到自己的电脑。

2. 对照 `SHA256SUMS` 核实文件。可以在 LuCI 的「系统 → 软件包 → 上传软件包」安装。新装选择一个整合包即可。升级分包时依次安装主程序和界面。也可把选好的文件上传到 `/tmp` 通过 SSH 安装。下方以 x86_64 为例，按实际架构替换文件名，两组命令选一组执行。

   **新装整合包**

   ```sh
   opkg install /tmp/luci-app-bitsrunlogin-go-full_1.6.8-r20261226_x86_64.ipk
   ```

   **升级原插件或安装分包**

   ```sh
   opkg install /tmp/bitsrunlogin-go_1.6.8-r20261226_x86_64.ipk \
     /tmp/luci-app-bitsrunlogin-go_26.360.1-r1_all.ipk
   ```

   若出现 `resolve_conffiles` 并提示生成 `bitsrunlogin-go-opkg`，原配置通常已保留，新模板在这个带后缀的文件中。先核对版本和设置，不要直接覆盖旧账号。若提示缺失依赖，需在与当前固件匹配的软件源中补齐，避免强制跳过。主程序依赖 `ca-bundle`、`jshn`、`uci` 和 `procd`，界面还需 `luci-base` 和 `rpcd-mod-file`。

3. 刷新 LuCI，必要时退出再登录。打开「服务 → BitSrunLogin-Go（深澜登录器）→ 设置」。新装默认不发起认证。填写校园网登录地址、账号和密码。账号已经带运营商后缀时，选择「不添加后缀」。
4. 新装模板使用在线 60 秒、离线 5 秒、连续失败和成功各 2 次。外部探测地址初始为空，此时直接查询深澜。要启用外网探测，填写一个仅认证后能访问的 IPv4 地址或 HTTP(S) 网址。若未登录也能 Ping 通，优先选用稳定返回 204 的网址。首次发现断网可能需等待一个在线周期。
5. 多网卡使用系统设备名，例如正则 `^eth0[.][23]$` 会选中 `eth0.2` 和 `eth0.3`。在下方网卡列表里可以单独设置地址、间隔和阈值。先保存网卡项，再勾选启用并点「保存并应用」。详见[配置示例](README.md#配置示例)。

## 检查与回退

在「日志」页面查看每条线路的状态。可通过以下命令确认版本和服务状态。还未启用时显示未运行是正常的。

```sh
opkg list-installed | grep bitsrunlogin-go
/etc/init.d/bitsrunlogin-go status
```

- 暂停认证可在设置页取消启用并保存应用。实时日志位于 `/var/run/bitsrunlogin-go/bitsrunlogin-go.log`，服务停止时会清理。调试日志可能包含认证信息。
- 卸载整合包可用 `opkg remove luci-app-bitsrunlogin-go-full`。卸载分包先用 `opkg remove luci-app-bitsrunlogin-go`，再用 `opkg remove bitsrunlogin-go`。若有额外的语言包依赖旧插件，请先核对依赖提示。
- 回退时保留修改过的配置备份，停用服务，卸载对应包，安装原版本并恢复升级前的配置。核对登录参数后再启用。不要使用强制删除依赖选项。

## 从源码构建

在源码根目录使用 Go 1.25.5 或更新版本和 Python 3.8 或更新版本。首次构建需能获取 `go.mod` 里的依赖。以下命令生成两套可选安装方式及 SHA-256 校验清单。

```sh
go test ./...
python -B openwrt/ipk.py --out build/ipk
python -B openwrt/check_ipk.py build/ipk
```

只构建某个设备时，把命令中的架构换成 `opkg print-architecture` 列出的名字。只生成整合包可选 `--layout full`，只生成分包可选 `--layout split`。指定单种打包方式时会直接写入输出目录。

```sh
python -B openwrt/ipk.py aarch64_cortex-a53 --layout full --out build/a53
python -B openwrt/check_ipk.py build/a53
```

目录中的 `SHA256SUMS` 只列出本次生成的文件。打包格式参照 [OpenWrt 24.10 的 ipkg-build](https://github.com/openwrt/openwrt/blob/openwrt-24.10/scripts/ipkg-build)。启动与卸载使用 OpenWrt 的默认软件包钩子。测试范围见[验证记录](验证记录.md)。
