# OpenWrt / ImmortalWrt 按线路守护 · 1226版

使用 opkg 的固件推荐阅读 [IPK 安装与升级](IPK.md)。新装可用一个整合包，已有原插件可用同名分包升级。本页的配置示例适用于两种方式。

下面的 `.tar.gz` 仅供已安装 `bitsrunlogin-go` 和 `luci-app-bitsrunlogin-go` 且三个路径均匹配的旧版用户手工覆盖。该方式沿用原有菜单、权限、日志页和 UCI 账号配置。不要把 `.tar.gz` 作为 IPK 安装，也不要与本分支的 IPK 混用。

[验证记录](验证记录.md) 包含 IPK 实装结果、双线路的实测时间、LuCI 操作与覆盖包回退结果。

| 设备架构 | 试用包 |
| --- | --- |
| x86_64 | `bitsrunlogin-go-x86_64.tar.gz` |
| aarch64 / arm64 | `bitsrunlogin-go-aarch64.tar.gz` |
| MIPS 32 位小端，软浮点 | `bitsrunlogin-go-mipsel.tar.gz` |
| MIPS 32 位大端，软浮点 | `bitsrunlogin-go-mips.tar.gz` |

可用 `uname -m` 和 `ubus call system board` 查看平台。MIPS 请另核对软件包架构的字节序，例如 `mipsel_24kc` 是小端、`mips_24kc` 是大端。如果插件使用旧 Lua 页面、不同路径、不同的 UCI 结构或设备架构不匹配，先保留原装版本。

## 配置示例

LuCI 中进入「服务 → 深澜登录器 → 设置」。建议先测一张网卡。把在线间隔设为 60 秒，离线间隔设为 5 秒，连续失败和连续成功各设 2 次。探测地址填一个认证后能 Ping 通的公网 IPv4。如果未登录时也能 Ping 通，请换成认证后才返回 204 的 HTTP(S) 检测网址。保留原来的深澜登录地址和账号密码。Ping 使用系统的 `ping` 命令，HTTPS 需要可用的 CA 证书。

多网卡时，用 `ip link show` 核对系统设备名。在「网卡名称」中填写正则表达式，在「按网卡覆盖探测设置」中填写设备全名，留空的选项继承全局值。保存网卡设置后，再点页面底部的「保存并应用」。这里使用 Linux 设备名，例如 `eth0.2` 或 `pppoe-wan`。OpenWrt 逻辑接口名 `wan` 可能对应另一个设备名。

也可以编辑 `/etc/config/bitsrunlogin-go`。以下内容仅展示相关字段。将第一段的选项并入已有的 `config` 节，新建的 `line` 节放在末尾，保留原有其他字段。

```uci
config bitsrunlogin-go 'config'
    option interfaces '^eth0[.][23]$'
    option interfaces_interval '0'
    option timeout '3'
    option duration '60'
    option offline_duration '5'
    option probe_address '223.5.5.5'
    option probe_status '204'
    option down '2'
    option up '2'

config line
    option device 'eth0.3'
    option duration '120'
    option offline_duration '10'
    option probe_address '119.29.29.29'
```

- `eth0.2` 每 60 秒检查，首次失败后 5 秒复查。`eth0.3` 分别使用 120 秒和 10 秒。各条线路的次数、时间和登录退避独立。只有深澜状态显示未登录时才提交认证。已认证但目标仍不可达时，继续按离线间隔探测。
- 首次发现掉线可能需要一个在线周期。网络请求耗时另计。`interfaces_interval` 大于 0 时会错开不同网卡的检查开始时间。
- 单网卡可以清空 `interfaces` 使用默认出口，或用 `^eth0[.]2$` 只匹配一张卡。缺失的指定网卡不会回退到默认路由。
- 不设 `probe_address` 则直接查深澜，此时连续成功和失败次数不参与判断。全局 `offline_duration` 留空或为 0 时沿用该线路的在线间隔。网卡覆盖项里的 0 表示继承。不要在两个 `line` 节中填相同网卡。受 jshn 的键名转换影响，点号和连字符替换成下划线后也要保持唯一。
- 查看「日志」中的 `interface`、上线和离线记录。临时打开调试模式可核对下次检查间隔。调试日志可能包含认证信息，使用后请关闭并避免公开分享。

## 手工覆盖和回退

**请从能直连路由器的局域网操作。** 重启登录服务会短暂停止自动认证。下面以 x86_64 为例，操作前确认目录、包名和可用空间。升级原软件包可能覆盖这三个文件。

1. 对照同目录的 `SHA256SUMS` 校验对应压缩包，将它传到路由器的 `/tmp`。检查压缩包只有表中三个文件。解压后主程序约 9 至 11 MB，注意系统可写分区的空间。

   | 路径 | 用途 |
   | --- | --- |
   | `/usr/bin/bitsrunlogin-go` | 本分支 Go 程序 |
   | `/etc/init.d/bitsrunlogin-go` | 把 UCI 选项转换为运行期 JSON |
   | `/www/luci-static/resources/view/bitsrunlogin-go/config.js` | LuCI 设置页 |

   ```sh
   df -h / /tmp
   sha256sum /tmp/bitsrunlogin-go-x86_64.tar.gz
   tar -tzf /tmp/bitsrunlogin-go-x86_64.tar.gz
   ```

2. 将原程序、脚本、设置页和原配置一起备份。备份含账号信息，请妥善保存，并在重启前把备份复制到设备之外的安全位置。记下命令输出的文件名。

   ```sh
   umask 077
   backup="/tmp/bitsrun-backup-$(date +%Y%m%d-%H%M%S).tar.gz"
   tar -czf "$backup" -C / usr/bin/bitsrunlogin-go etc/init.d/bitsrunlogin-go \
     www/luci-static/resources/view/bitsrunlogin-go/config.js etc/config/bitsrunlogin-go &&
     tar -tzf "$backup" && echo "$backup"
   ```

3. 确认备份成功后，在原插件已启用的情况下替换文件并启动服务。无需重启路由器。原插件未启用时仅替换文件，再根据需要通过 LuCI 启用。

   ```sh
   /etc/init.d/bitsrunlogin-go stop &&
     tar -xzf /tmp/bitsrunlogin-go-x86_64.tar.gz -C / &&
     /etc/init.d/bitsrunlogin-go start
   ```

   强制刷新 LuCI 页面，保存并应用上方设置。不要手动修改 `/var/run/bitsrunlogin-go/bitsrunlogin-go.json`，服务重启会从 UCI 重新生成它。

4. 需要恢复时，确认 `backup` 仍指向第 2 步的原始备份。若已重新登录，请先把备份传回并重新设置这个变量。恢复会将账号配置一并还原到备份时的状态。

   ```sh
   test -s "$backup" && tar -tzf "$backup" &&
     /etc/init.d/bitsrunlogin-go stop &&
     tar -xzf "$backup" -C / &&
     /etc/init.d/bitsrunlogin-go start
   ```

## 从本地源码生成覆盖包

在本仓库根目录安装好 Go 1.25.5 或更新版本、Python 3.8 或更新版本后运行以下命令。可只保留需要的架构。脚本使用 Python 标准库，编译时禁用 CGO，并检查包内路径、内容和权限。

```sh
go test ./...
python openwrt/build.py x86_64 aarch64 mipsel mips --out build/openwrt
```

## 来源

Go 主程序基于 [Mmx233/BitSrunLoginGo v1.6.8](https://github.com/Mmx233/BitSrunLoginGo/tree/v1.6.8)，沿用仓库根目录的 AGPL-3.0 许可。启动脚本和 UCI 模板来自 ImmortalWrt 的 [bitsrunlogin-go](https://github.com/immortalwrt/packages/tree/master/net/bitsrunlogin-go/files)。菜单、权限、设置页和日志页基于 [luci-app-bitsrunlogin-go](https://github.com/immortalwrt/luci/tree/master/applications/luci-app-bitsrunlogin-go)，沿用 GPL-3.0-only 许可，见同目录 `COPYING`。
