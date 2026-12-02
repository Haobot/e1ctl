# e1ctl

> 其他语言：[English](README.md)

一个用 Go 编写的程序，通过 **USB（adb）** 控制 **搜狗 E1** 录音笔。它既可以作为
CLI 供人在无图形界面的机器上使用，也可以作为本地 HTTP 服务，让 Home Assistant、
同步守护进程或网页界面调用同一套操作；同时提供跨平台的桌面 GUI（`e1gui`），
支持 Linux 和 Windows —— 见第 8 节。

范围仅限 USB/adb。WiFi 邮箱管理（OSS 凭据、心跳）有意不纳入范围；笔端的 WiFi
*上传器*仍可通过 USB 安装。

---

## 1. 设备

### 1.1 支持的设备

| | |
|---|---|
| 型号 | 搜狗 E1 AI 录音笔（`搜狗 E1 录音笔`） |
| SoC | Rockchip **RK3308**（`/proc/device-tree/model` 包含 `RK3308`） |
| 连接方式 | USB 2.0，**adb**（Android debug bridge） |
| USB 厂商 ID | `0x2207`（Rockchip） |
| 数据库 | `/userdata/databases/E1-DATA.db` |
| 录音文件 | `/mnt/sdcard/...`，16 kHz 单声道 16 位 WAV |

不支持：搜狗 C1 Max 和通用 USB 录音笔（它们是 USB 大容量存储设备，不是 adb），
以及仅通过 WiFi 访问邮箱。

### 1.2 USB 标识（已在真实硬件上确认）

同一支笔根据开发者菜单中是否开启 adb，会枚举出**两个不同的产品 ID**：

| 状态 | USB 标识 | 接口 |
|---|---|---|
| 关闭 adb（出厂状态） | `2207:0001` — *Sogou E1 AI Recorder* | 仅 MTP（`Sogou-E1-MTP`） |
| 开启 adb | `2207:0011` — *E1 AI Recorder* | MTP + `ADB Interface` |

只有第二种状态可用。检查你的笔当前暴露的接口：

```sh
lsusb -d 2207:                      # 或读取 /sys/bus/usb/devices/*/idVendor
adb devices -l
```

如果设备显示为 `unauthorized`，需要在笔的屏幕上解锁并接受本机的 RSA 密钥。

### 1.3 准备录音笔

1. 在设备上开启 adb：
   **通用设置 → 关于本机 → 连续点「MAC 地址」→ 开发者模式 → 基本设置 → adb**。
2. 保持笔有电；`e1ctl` 不会因电量低而中断正在进行的录音，但笔自身的 WiFi
   上传器在电量低于 15 % 时会跳过上传。
3. 屏幕熄灭几分钟后，笔会挂起到内存。若同步开始时笔处于睡眠状态，可能读到
   过期数据；请按电源键唤醒。

### 1.4 e1ctl 使用的笔端目录结构

| 路径 | 用途 |
|---|---|
| `/userdata/databases/E1-DATA.db` | 录音数据库（日志模式为 `delete`，不是 WAL） |
| `/mnt/sdcard/<...>.wav` | 原始录音 |
| `/mnt/sdcard/<...>_denoise.mp3` | 降噪副本（笔端生成时才有） |
| `/userdata/e1sync/e1sync.sh` | 时钟辅助脚本（由 `e1ctl programs install clock` 安装） |
| `/userdata/e1sync/state/clock_status` | `rtc_ok` / `synced` / `estimated` |
| `/userdata/cfg/rockchip_test/auto_reboot.sh` | 开机钩子，由厂商的 `S98_lunch_init` 加载 |
| `/userdata/e1wifi/e1wifi` | WiFi 上传器（可选；需要 OSS 凭据） |

写入范围限于 `/userdata`（以及上面的厂商钩子路径）。`e1ctl` 绝不写入录音文件或
数据库。

---

## 2. 系统配置

### 2.1 要求

- Linux，且 `adb` 在 `PATH` 中（或设置 `adb_path`）。
- 仅需 Go 1.26+ 工具链用于**编译**；生成的二进制是静态的，没有运行时依赖。
- 使用可打开 USB 设备的用户账户（见 2.2）。**不要以 root 身份运行。**

安装 adb：

| 发行版 | 命令 |
|---|---|
| Debian / Ubuntu | `sudo apt install android-tools-adb` |
| Fedora | `sudo dnf install android-tools` |
| Arch / Omarchy | `sudo pacman -S android-tools` |

### 2.2 USB 权限（udev）

没有规则时，只有 root 能打开笔。本仓库提供的规则匹配整个 Rockchip 厂商
（`2207`），因此覆盖 1.2 中的两种 USB 模式：

```sh
sudo install -Dm644 systemd/99-e1-adb.rules /etc/udev/rules.d/99-e1-adb.rules
sudo udevadm control --reload
sudo udevadm trigger --subsystem-match=usb --attr-match=idVendor=2207
```

然后拔下并重新插入笔。该规则授予 `adbusers` 组（Arch/Omarchy）访问权限；在
Debian/Ubuntu 上，把 `GROUP="adbusers"` 改为 `GROUP="adb"`，并确保你的用户属于
该组（`usermod -aG adb $USER`，然后重新登录）。

验证：

```sh
ls -l /dev/bus/usb/001/$(cat /sys/bus/usb/devices/1-8/devnum)   # 应为组可写
groups | tr ' ' '\n' | grep -E 'adbusers|^adb$'
adb devices -l                                                  # 应列出这支笔
```

如果 `e1ctl` 报告 *"adb lists no device"*，原因可能是以下之一：未安装 adb、笔仍处
于仅 MTP 模式（1.3）、缺少 udev 规则，或需要重启 adb 守护进程
（`adb kill-server && adb start-server`）。

### 2.3 本机目录结构

| 路径 | 用途 | 创建者 |
|---|---|---|
| `~/.config/e1ctl/config.yaml` | 配置文件（可选；默认值可直接使用） | 你 |
| `~/.local/share/e1ctl/e1.db` | SQLite 状态（设备、录音、任务、集合） | `e1ctl` |
| `~/Music/E1录音/搜狗E1/yyyy-MM/` | 拷贝的音频 | `e1ctl`（`0755`） |

可用 `E1CTL_STORE_PATH` / `E1CTL_AUDIO_DIR` 覆盖状态/音频根目录（见 3.2），
用 `--config` 或 `E1CTL_CONFIG` 覆盖配置文件。

### 2.4 作为服务运行（systemd）

`systemd/e1ctl.service` 提供了一个用户单元。它在 `127.0.0.1:8787` 上提供 HTTP
API，以你的用户身份运行，只写入音频目录和状态目录：

```sh
mkdir -p ~/.config/systemd/user
install -m644 systemd/e1ctl.service ~/.config/systemd/user/e1ctl.service
systemctl --user daemon-reload
systemctl --user enable --now e1ctl
systemctl --user status e1ctl
curl -s http://127.0.0.1:8787/healthz
```

若使用**系统级**单元（无登录用户的无头机器），安装到 `/etc/systemd/system/`，
把 `User=` 设为拥有 USB 设备的账户；如需共享目录，可添加
`Environment=E1CTL_AUDIO_DIR=/var/lib/e1ctl/audio`。

若只想在开机时同步一次而不常驻服务，把 `ExecStart` 替换为
`/usr/bin/e1ctl sync`，并使用定时器或 `Type=oneshot`。

### 2.5 网络与暴露

- API **默认绑定回环地址**。非回环绑定在未设置 `server.auth_token` 时会拒绝启动；
  非回环客户端之后必须发送 `Authorization: Bearer <token>`。
- API 使用明文 HTTP。远程使用时，请放在 TLS 反向代理（nginx/Caddy）之后，并
  保持绑定在回环地址。
- USB 同步无需开放任何端口；笔的 WiFi 功能是可选的，只由笔本身访问阿里云 OSS。
- **mDNS 发现是可选的。** 设置 `mdns.enabled: true`、使用非回环绑定并提供令牌后，
  `e1ctl serve` 会在局域网广播 `_e1ctl._tcp`，以便笔端客户端找到宿主机。令牌
  永远不会被发布。`e1ctl discover` 从宿主机浏览同一服务。笔必须能访问 API
  端口，请在宿主机防火墙中开放（例如 `sudo ufw allow 8787/tcp`）。
- **网络笔发现是可选的。** 设置 `pen.enabled: true` 后，`e1ctl serve` 会浏览
  `_e1pen._tcp`，并在 `/v1/pens` 中列出发现的笔。`pen.auto_connect` 是另一个
  开关：`adb connect` 是在局域网上以 root 权限明文通信，因此默认关闭，
  `pen.allow` 可以把它限制为已知的序列号。

### 2.6 Omarchy shell 插件

`omarchy/taweili.e1ctl` 是一个 [Omarchy](https://github.com/basecamp/omarchy)
shell 插件：栏上的小部件，以及以录音为主的面板。它只与 e1ctl 的**回环** HTTP
API 通信，因此不需要额外暴露，也绝不以 root 身份运行。

前提条件：`/usr/bin/e1ctl` 上是 e1ctl 0.2.0 或更新版本（`make install`）、
2.4 中的用户服务正在运行（`systemctl --user enable --now e1ctl`），以及 `curl`。
如果使用随附的单元，请先修正其沙箱，使其能够写入 `~/.local/share/e1ctl` ——
见 2.4。

```sh
omarchy/install-plugin.sh              # 复制到 ~/.config/omarchy/plugins 并加入对应的栏区块
omarchy/install-plugin.sh --no-layout  # 仅安装
make install-plugin                    # 等同于第一种形式
omarchy restart shell                  # Quickshell 会缓存 QML；重新加载以编译新代码
omarchy plugin validate ~/.config/omarchy/plugins/taweili.e1ctl
```

栏上显示一个磁带图标（`󰧔`）：服务停止时变暗，同步时以 `i/N` 旋转；电量、时钟和
WiFi 显示在工具提示中。面板包含电量环、一键**同步**、筛选标签、按天分组的录音
卡片（带生成的封面和迷你波形），以及可折叠的**高级**区域（程序、设备详情、服务
控制）。左键和右键切换面板，中键刷新；完整的键盘快捷键见插件自带的 README。

插件设置从其 `shell.json` 条目读取，或通过
`omarchy bar set taweili.e1ctl <key> <value>` 设置：

| 键 | 默认值 | 含义 |
|---|---|---|
| `server` | `http://127.0.0.1:8787` | e1ctl API 基础 URL |
| `device` | `""` | adb 序列号；为空表示找到的第一台 E1 |
| `refreshIntervalSec` | `60` | 栏刷新间隔，最小 15 |
| `minDurationSec` | `10` | 同步的最短录音时长 |
| `notifyOnSync` | `true` | 同步完成时发送通知 |
| `icon` | `󰧔` | 栏图标 |
| `audioDir` | `~/Music/E1录音` | 用于**在文件夹中显示**；从不写入 |

最初的设计归档于 `notes/archive/02-omarchy-plugin-design.md`；用
`node --test omarchy/taweili.e1ctl/tests/` 运行插件测试（由固定服务器代替 e1ctl，
因此不需要笔）。

---

## 3. e1ctl 配置

### 3.1 配置文件

`~/.config/e1ctl/config.yaml`（或 `$XDG_CONFIG_HOME/e1ctl/config.yaml`，或
`--config PATH`）。文件缺失也没关系 —— 会使用默认值。复制示例：

```sh
cp config.example.yaml ~/.config/e1ctl/config.yaml
```

| 键 | 默认值 | 含义 |
|---|---|---|
| `adb_path` | `adb` | adb 可执行文件或完整路径 |
| `device` | `""` | adb 序列号；为空表示找到的第一台 E1 |
| `audio_dir` | `~/Music/E1录音` | 拷贝音频树的根目录 |
| `device_name` | `搜狗E1` | `audio_dir` 下的文件夹名 |
| `min_duration_sec` | `10` | 更短的录音会被记为已处理 |
| `sync_on_start` | `true` | `e1ctl serve` 启动时同步 |
| `sync_clock` | `true` | 当笔的时钟明显错误时，用本机时间校准 |
| `clock_max_drift` | `1m` | 笔的时钟偏差超过此值才校正 |
| `timezone` | `Asia/Shanghai` | 解析笔的 `createTime` 时使用的时区 |
| `db_mode` | `pull` | `pull` 拉取数据库，或 `live` 查询笔上的 sqlite3（失败时回退到 pull） |
| `server.addr` | `127.0.0.1:8787` | HTTP 绑定地址 |
| `server.auth_token` | `""` | 非回环绑定必填 |
| `server.request_timeout` | `30s` | 单个请求的超时 |
| `mdns.enabled` | `false` | 由 `e1ctl serve` 广播 `_e1ctl._tcp` |
| `mdns.service` | `_e1ctl._tcp` | DNS-SD 服务类型 |
| `mdns.instance` | `""` | 实例名称；为空则使用规范化后的主机名 |
| `mdns.domain` | `local.` | DNS-SD 域 |
| `mdns.interface` | `""` | 广播所用网卡；为空则使用默认路由 |
| `mdns.ipv6` | `false` | 同时广播/解析 IPv6 |
| `mdns.txt` | `{}` | 额外的 TXT 键值对；`path`、`version`、`auth` 为内置 |
| `pen.enabled` | `false` | 由 `e1ctl serve` 浏览 `_e1pen._tcp` |
| `pen.service` | `_e1pen._tcp` | DNS-SD 服务类型 |
| `pen.domain` | `local.` | DNS-SD 域 |
| `pen.interface` | `""` | 浏览所用网卡；为空则使用默认路由 |
| `pen.auto_connect` | `false` | 对新发现的网络笔执行 `adb connect` |
| `pen.connect_timeout` | `5s` | 等待网络笔上线的时间 |
| `pen.allow` | `[]` | 可选的序列号白名单；为空表示接受所有广播者 |
| `pen.ttl` | `1h` | 网络笔静默超过此时长后将其遗忘 |
| `store_path` | `~/.local/share/e1ctl/e1.db` | SQLite 状态库 |
| `log_level` | `info` | debug/info/warn/error |
| `pull_timeout` | `1800s` | 单个文件的拉取超时 |
| `adb_timeout` | `120s` | 其余所有 adb 调用的超时 |

路径支持开头的 `~`。

### 3.2 环境变量覆盖

每个键都有对应的 `E1CTL_*` 环境变量，环境变量的优先级更高：

| 变量 | 覆盖对象 |
|---|---|
| `E1CTL_ADB_PATH` | `adb_path` |
| `E1CTL_DEVICE` | `device` |
| `E1CTL_AUDIO_DIR` | `audio_dir` |
| `E1CTL_DEVICE_NAME` | `device_name` |
| `E1CTL_MIN_DURATION_SEC` | `min_duration_sec` |
| `E1CTL_SYNC_ON_START` | `sync_on_start`（`true`/`false`） |
| `E1CTL_SYNC_CLOCK` | `sync_clock`（`true`/`false`） |
| `E1CTL_CLOCK_MAX_DRIFT` | `clock_max_drift`（时长） |
| `E1CTL_TIMEZONE` | `timezone` |
| `E1CTL_DB_MODE` | `db_mode` |
| `E1CTL_STORE_PATH` | `store_path` |
| `E1CTL_LOG_LEVEL` | `log_level` |
| `E1CTL_PULL_TIMEOUT` | `pull_timeout` |
| `E1CTL_SERVER_ADDR` | `server.addr` |
| `E1CTL_AUTH_TOKEN` | `server.auth_token` |
| `E1CTL_MDNS_ENABLED` | `mdns.enabled`（`true`/`false`） |
| `E1CTL_MDNS_SERVICE` | `mdns.service` |
| `E1CTL_MDNS_INSTANCE` | `mdns.instance` |
| `E1CTL_MDNS_DOMAIN` | `mdns.domain` |
| `E1CTL_MDNS_INTERFACE` | `mdns.interface` |
| `E1CTL_MDNS_IPV6` | `mdns.ipv6`（`true`/`false`） |
| `E1CTL_PEN_ENABLED` | `pen.enabled`（`true`/`false`） |
| `E1CTL_PEN_SERVICE` | `pen.service` |
| `E1CTL_PEN_DOMAIN` | `pen.domain` |
| `E1CTL_PEN_INTERFACE` | `pen.interface` |
| `E1CTL_PEN_AUTO_CONNECT` | `pen.auto_connect`（`true`/`false`） |
| `E1CTL_PEN_CONNECT_TIMEOUT` | `pen.connect_timeout`（时长） |
| `E1CTL_PEN_TTL` | `pen.ttl`（时长） |
| `E1CTL_CONFIG` | 配置文件路径 |
| `E1CTL_OSS_ENDPOINT`、`E1CTL_OSS_BUCKET`、`E1CTL_OSS_KEY_ID`、`E1CTL_OSS_KEY_SECRET` | 上传器凭据 |
| `E1CTL_OSS_FILE` | 改为从权限为 `0600` 的 JSON 文件读取凭据 |

凭据从环境变量或权限为 `0600` 的文件读取 —— 绝不来自 YAML，也绝不写入日志。

---

## 4. 笔端程序

`e1ctl programs list` 报告每个辅助程序是否存在、是否与二进制中嵌入的副本一致。
脚本按 **MD5** 比较；上传器按其日志中的**版本号**比较。

```sh
e1ctl programs list
e1ctl programs install clock      # e1sync.sh + 开机钩子，然后启动
e1ctl programs install hook       # 仅安装开机钩子（固件变更后修复用）
e1ctl programs install uploader   # 需要环境中有 OSS 凭据
e1ctl programs start clock
e1ctl programs uninstall clock
```

- **clock** 在电池耗尽后保持笔的时钟准确，并写入 `e1ctl status` 和
  `timeUncertain` 标志所读取的 `clock_status`。笔接入 WiFi 时它会运行 `ntpd`，
  最多每 6 小时同步一次。

笔的 WiFi 在笔自身上配置，而不是由 e1ctl 配置。没有网络时，e1ctl 仍会保持时钟
准确：每次连接时，它会比较笔与本机的时钟；如果偏差超过 `clock_max_drift`（或
报告为 `estimated`，即 RTC 耗尽），就用本机时间设置笔，并把 RTC 以 UTC 写回。
已经在容差范围内的笔不会被改动，因此已由网络同步的笔不会被干扰。设置
`sync_clock: false` 可关闭此功能。

- **hook** 让时钟脚本（以及已安装的上传器）在每次开机时启动。
- **uploader** 是可选的。没有凭据时，`e1ctl` 会拒绝写入 `config.json`，
  而不是推一份坏配置。

---

## 5. 首次同步演示

1. 完成 1.3 和 2.2，然后运行 `e1ctl detect` 和 `e1ctl status`。
2. `e1ctl list` 查看笔上有哪些录音。
3. `e1ctl sync --dry-run` 先看计划，不实际拷贝。
4. `e1ctl sync` 正式同步。

笔在**首次连接**时已存在的录音会被标记为 `before`，不会自动拷贝，因此新接手的
笔不会产生意外的历史积压。用 `e1ctl pull <id>` 主动拷一条；此后每次 `e1ctl sync`
只拷贝新增内容。

文件落在 `<audio_dir>/<device_name>/yyyy-MM/<basename>.wav`；如果笔生成了降噪
副本，会以 `<stem>.mp3` 放在旁边。备忘（`recordType 7`）在笔上只保留降噪 mp3 ——
没有 wav —— 因此 e1ctl 把该 mp3 作为录音本身拷贝。每次拷贝都先写入 `.part`，
完成后才改名为正式文件名，因此拔线不会留下以正式文件名命名的截断文件。已存在
且大小相同的文件会跳过，因此重复运行是幂等的。

---

## 6. CLI

```
e1ctl detect                     # 列出通过 adb 发现的 E1 设备
e1ctl status                     # 电量、时钟、WiFi、上传器、剩余空间
e1ctl list [--json] [--since …]  # 笔上的录音及同步状态
e1ctl sync [--min-duration N] [--dry-run] [--device SERIAL]
e1ctl pull <id> [--output DIR]   # 拷贝一条录音
e1ctl programs list|install|uninstall|start <clock|uploader|hook>
e1ctl serve [--addr 127.0.0.1:8787]
e1ctl discover [--service _e1ctl._tcp] [--domain local.] [--interface IF] [--timeout 5s]
e1ctl pens [--json]                  # 服务端的笔注册表
e1ctl connect <ip:port>              # 手动对网络笔执行 `adb connect`
e1ctl version
```

退出码：`0` 成功，`1` 操作错误（无设备、缺少 adb），`2` 用法错误。
`--json`（全局）输出机器可读结果。

---

## 7. HTTP API

采用 Go 1.22 的模式路由，没有框架。

```
GET  /healthz
GET  /v1/devices
GET  /v1/status[?device=SERIAL]
GET  /v1/recordings?since=<RFC3339>&limit=N[&device=SERIAL]
GET  /v1/recordings/{id}
GET  /v1/recordings/{id}/audio        # 流式传输，带 Content-Disposition
POST /v1/sync                          # {"min_duration_sec":10,"dry_run":false,"device":SERIAL}
GET  /v1/jobs[/<id>]                   # 每个任务都带有其笔的 `device` 序列号
GET  /v1/pens                          # 注册表（需要 pen.enabled）
GET  /v1/pens/{serial|sn}
POST /v1/pens/{serial|sn}/connect      # 手动对网络笔执行 `adb connect`
DELETE /v1/pens/{serial|sn}            # 遗忘，并对网络笔断开连接
GET  /v1/programs[?device=SERIAL]
POST /v1/programs/{kind}/install       # kind: clock | uploader | hook
POST /v1/programs/{kind}/start         # kind: clock | uploader
DELETE /v1/programs/{kind}             # kind: clock | uploader | hook
GET  /v1/events                        # SSE：同步进度 + pen-added/removed/reachable
```

`POST /v1/sync` 是异步的：立即返回任务 id；进度从 `/v1/jobs/<id>` 或 `/v1/events`
读取。

```sh
curl -s http://127.0.0.1:8787/v1/status
curl -s -XPOST -d '{}' http://127.0.0.1:8787/v1/sync
curl -sN http://127.0.0.1:8787/v1/events
```

设置 `pen.enabled: true` 后，`/v1/pens` 列出注册表：通过 `_e1pen._tcp` 发现的
网络笔，以及 adb 通过 USB 报告的笔。`/v1/events` 还携带 `pen-added`、
`pen-removed`、`pen-reachable` 和 `pen-unreachable` 事件，笔信息位于
`fields.pen`。`POST /v1/pens/<key>/connect` 执行手动 `adb connect`；
`pen.auto_connect` 会对允许的序列号自动执行相同操作，从状态库重连已知 SN，并
在首次连接时记录日志/发送通知。对同一支笔再次 `POST /v1/sync` 会被以 409 拒绝。

---

## 8. 桌面 GUI（e1gui）

`e1gui` 是同一引擎的桌面前端，使用
[go-gui](https://github.com/go-gui-org/go-gui) 构建。一个无 CGO 的 Go 二进制
可在 Linux 和 Windows 上运行。如果已有 `e1ctl serve` 在运行，它会直接连接；
否则在同一进程内启动引擎并监听 `server.addr`。运行它不需要 root/管理员权限，
也不需要 systemd 单元。

### 8.1 构建

只需要 Go 1.26+ 工具链来构建；两个目标都是 `CGO_ENABLED=0`，可从任意机器交叉
编译：

```sh
make gui            # ./e1gui      (linux/amd64)
make gui-windows    # ./e1gui.exe  (windows/amd64，GUI 子系统)
make gui-package    # 两者
./e1gui --version
```

在 Linux 上，二进制在运行时才打开 X11/Wayland，而不是链接它们：
`GOGUI_WAYLAND=0` 在 Wayland 桌面上强制使用 X11，`GOGUI_RENDERER=soft` 在没有
可用 GPU 上下文时使用 CPU 渲染器。Windows 版本也会自动回退到软件渲染器，或
遵循 `GOGUI_RENDERER=soft`。

### 8.2 在 Linux 上运行

启动时会检查前置条件，并显示缺少的设置项：

1. **adb** —— 安装 Android platform-tools 并把 `adb` 加入 `PATH`：
   `sudo pacman -S android-tools`（Arch/Omarchy）、`sudo apt install
   android-tools-adb`（Debian/Ubuntu）或 `sudo dnf install android-tools`。
2. **USB 访问** —— 安装 2.2 中的 udev 规则（Arch/Omarchy 用 `adbusers`；
   Debian/Ubuntu 用 `adb` 组），重新加载 udev 并重新插拔笔。
3. **图形会话** —— X11 或 Wayland；GL 不可用时回退到 `GOGUI_RENDERER=soft`。

然后启动：

```sh
./e1gui                                 # 连接 e1ctl serve，否则启动内嵌引擎
./e1gui --connect http://host:8787      # 连接指定服务器
./e1gui --config ~/.config/e1ctl/config.yaml
```

如果 `server.addr`（默认 `127.0.0.1:8787`）被占用，内嵌引擎会选择另一个回环端口，
并在**高级**面板中显示实际 URL。第二次启动会打印 `e1gui is already running`
并退出；第一个实例拥有引擎和状态库。从托盘菜单退出 —— 开启最小化到托盘时，
关闭窗口只会隐藏到托盘。

### 8.3 在 Windows 上运行

把 `e1gui.exe` 复制到电脑（在 Windows 上构建，或用 `make gui-windows` 交叉编译），
然后准备录音笔：

1. 安装 Google 的 **platform-tools**，把 `adb.exe` 加入 `PATH`，或把
   `E1CTL_ADB_PATH` 指向它（例如
   `E1CTL_ADB_PATH=C:\platform-tools\adb.exe`）。
2. 在笔上开启 adb（1.3）并插入电脑。
3. 用 [zadig](https://zadig.akeo.ie/) 给录音笔的 **ADB Interface**
   （USB `VID_2207&PID_0011`）安装 WinUSB 驱动：*Options → List All Devices*，
   选择 E1 的 ADB Interface，把驱动替换为 **WinUSB**。这个一次性步骤需要管理员
   权限，应用本身无法完成。
4. 启动 `e1gui.exe`。

双击即可；`-H=windowsgui` 表示不打开控制台窗口（若构建时未加该参数，窗口后面
会弹出终端）。单实例规则同样适用。

### 8.4 路径与配置

`e1gui` 读取与 `e1ctl` 相同的配置（3.1）；只有各用户默认路径不同：

| | Linux | Windows |
|---|---|---|
| 配置 | `~/.config/e1ctl/config.yaml`（遵循 `$XDG_CONFIG_HOME`） | `%AppData%\e1ctl\config.yaml` |
| 状态库 | `~/.local/share/e1ctl/e1.db`（遵循 `$XDG_DATA_HOME`） | `%LocalAppData%\e1ctl\e1.db` |
| 音频 | `~/Music/E1录音` | `%USERPROFILE%\Music\E1录音` |

可用 `--config`、`E1CTL_CONFIG`、`E1CTL_STORE_PATH`、`E1CTL_AUDIO_DIR` 以及
3.2 中的其他 `E1CTL_*` 变量覆盖。界面偏好（语言 中文 / English、主题、最小化到
托盘、筛选）由 go-gui 单独存储在应用 ID `e1gui` 之下。

### 8.5 故障排查

| 症状 | 处理 |
|---|---|
| 设置检查显示 **安装 adb** | 安装 platform-tools；检查 `PATH` 或 `E1CTL_ADB_PATH` |
| USB 项一直为红色 / `adb devices` 为空 | Linux：安装 udev 规则并加入用户组（2.2）；Windows：用 zadig 安装 WinUSB 驱动 |
| 黑窗或 `ErrNoGPUContext` | `GOGUI_RENDERER=soft ./e1gui` |
| Wayland 下渲染异常 | `GOGUI_WAYLAND=0 ./e1gui` |
| `e1gui is already running` | 已有一个实例拥有引擎；使用它，或从托盘退出 |
| 同步无法开始 | 在**高级**面板查看实际 API URL 和日志尾部 |

设计与实现说明位于 `notes/14-e1gui-design.md` 和 `docs/e1gui.md`。

---

## 9. 从 macOS 应用复刻的行为

| 行为 | 细节 |
|---|---|
| 检测 | 先 `adb devices`，再对每个序列号探测一次；只接受同时具备 `RK3308` 和数据库的设备 |
| 录音列表 | 拉取 `E1-DATA.db`，查询 `record_table` 中 `recordType != 8` 且有 wav 路径的记录，加上备忘（recordType 7），后者唯一的文件是降噪 mp3 |
| 新鲜度 | `durationSec > 0`、`>= min_duration_sec`、尚未拷贝、最后写入时间在 60 秒之前 |
| 幂等性 | 每个 `e1:<sn>:<primaryPath>` 对应一个任务；已处理集合以文件名为键；`.part` + 大小检查 |
| 首次出现 | 首次连接时已存在的录音标记为 `before` |
| 时间不确定性 | 年份 < 2024 或 `clock_status == estimated` |
| 笔的时钟 | 每次连接都与本机比较；偏差超过 `clock_max_drift` 或为 `estimated` 时用本机时间设置 |
| 目标路径 | `<audio_dir>/<device>/yyyy-MM/<basename>`，最旧的优先 |
| 笔端程序 | 时钟脚本和钩子按 MD5 比较；上传器按日志中的版本号比较 |
| 上传器通知 | 已拷贝的路径追加到 `/userdata/e1wifi/state/uploaded` |

## 10. 安全说明

- **不对设备提供的字符串做 shell 拼接。** 来自数据库的路径会先校验（必须是绝对
  路径、位于 `/mnt/sdcard` 或 `/userdata` 下、不含 `..`、不含 shell 元字符），
  编码后才传给设备 shell 命令。
- **最小权限。** 不要以 root 运行；udev 规则加上 `adbusers`/`adb` 组就够了。
  systemd 单元以用户身份运行，只写入音频目录和 `~/.local/share/e1ctl`。
- **回环优先。** 非回环绑定必须有令牌，且 API 是明文 HTTP。
- **文件系统安全。** 音频目录以 `0755` 创建；失败或取消时会删除 `.part` 文件。

## 11. 状态

SQLite 位于 `~/.local/share/e1ctl/e1.db`（纯 Go 驱动，WAL 模式）：已知设备、
录音及其本地路径和状态、任务，以及每设备的 `handled` / `before` / `clock_off`
集合。崩溃后重新运行不会重复文件或重复拷贝。

## 12. 故障排查

| 症状 | 原因 / 处理 |
|---|---|
| `adb lists no device` | 未安装 adb；笔仍处于仅 MTP 模式（1.3）；未安装 udev 规则（2.2）；重启 adb 守护进程 |
| `unauthorized` | 解锁笔并接受本机密钥 |
| `none is an RK3308 with E1-DATA.db` | 该序列号不是 E1，或笔的数据库缺失 |
| `clock: unknown` | 未安装 `/userdata/e1sync` —— 运行 `e1ctl programs install clock` |
| `clock: estimated` | 笔的硬件时钟被重置；e1ctl 会在下次连接时用本机时间设置，或笔接入 WiFi 后由辅助脚本校正 |
| 某条录音被跳过 | 仍在录制（`duration 0`）、太短、修改时间不足 60 秒，或首次出现时被标记为 `before` |
| 拷贝中途停止 | `.part` 文件已删除；重新运行 `e1ctl sync` |

## 13. 构建与测试

笔端上传器源码以 vendor 形式放在 `pen/e1wifi`（来自
[yinloo](https://github.com/seabird000/yinloo)，MIT；见
`THIRD_PARTY_LICENSES.md`）。`./build.sh` 默认用它重建
`internal/assets/e1wifi-arm64`，通过 Go 交叉编译 —— 不需要单独的工具链：

```sh
./build.sh                  # 重建 arm64 上传器，然后构建 e1ctl
SKIP_UPLOADER=1 ./build.sh  # 保留预构建的 internal/assets/e1wifi-arm64
PEN_DIR=/path/to/yinloo/pen ./build.sh   # 从上游检出构建
make pen-uploader           # 仅重建/嵌入上传器
make refresh-uploader       # 同一目标，沿用旧名称
make check-uploader         # 对照 pen/e1wifi 校验架构和版本
go build ./cmd/e1ctl        # 仅构建宿主机版本，使用当前资源
make install                # 安装二进制、systemd 单元、udev 规则、示例配置
```

`e1ctl` 二进制是静态的，并嵌入笔端程序（`e1sync.sh`、`auto_reboot.sh`、
`e1wifi-arm64`），因此部署的机器不需要其他东西。

为其他笔端程序做 Go 交叉编译同样只需要 Go 工具链：

```sh
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o app-arm64 .
```

对于 C/C++，请使用 `-static` 链接：笔运行 glibc 2.26，针对当前发行版 sysroot
构建的动态二进制在那里会失败（见笔记 05）。

```sh
go test ./...           # e1ctl 包 + vendored pen/e1wifi 测试
make pen-discovery-test   # 嵌套的 examples/e1-discovery/discover 模块
make pen-discovery-build  # 静态 arm64 笔端二进制，输出到 examples/e1-discovery/discover-arm64
go test -race ./...
BUILD_FIXTURE=1 go test ./internal/e1 -run TestBuildFixture   # 重新生成 fixtures
```

测试驱动一个**假 adb** shell 脚本（`testdata/fakeadb/`），它根据 fixtures 应答探测
和组件命令，外加一个合成的 `E1-DATA.db`；不需要真实硬件。

## 14. 许可证

**GPL-3.0-or-later** —— 见 `LICENSE`。每个 Go 源文件都带有
`SPDX-License-Identifier: GPL-3.0-or-later` 行。

部分嵌入的资源和行为来自配套项目
[yinloo](https://github.com/seabird000/yinloo)，该项目采用 MIT 许可证；这些文件
保留 MIT 条款（`internal/assets/*.sh`，以及由 `yinloo/pen/e1wifi` 构建的
`e1wifi-arm64` 二进制）。完整声明见 `THIRD_PARTY_LICENSES.md`。

## 15. 代码结构

```
cmd/e1ctl/            CLI 与 HTTP 服务入口
cmd/e1gui/            桌面 GUI 入口（Linux + Windows）
internal/adb/         adb 执行封装（超时、取消、不拼接 shell 字符串）
internal/config/      YAML + 环境变量配置、路径展开
internal/e1/          检测、状态、录音、拉取、程序、时钟
internal/store/       SQLite 任务/录音/已处理集合
internal/sync/        幂等同步 worker + 事件流
internal/server/      HTTP API、认证、SSE
internal/mdns/        mDNS/DNS-SD 广播与地址选择
internal/cli/         cobra 命令树
internal/gui/         GUI 应用：引擎连接/启动、视图、托盘、设置
internal/assets/      嵌入的 e1sync.sh、auto_reboot.sh、e1wifi-arm64
testdata/             假 adb、合成数据库、golden JSON
examples/e1-hello/    原生菜单示例应用
examples/e1-discovery/ 笔端 mDNS 浏览器与遥控应用
omarchy/              Omarchy shell 插件（栏小部件 + 录音面板）
```
