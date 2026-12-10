# e1ctl

> 其他语言：[English](README.md)
>
> **第一次使用？** 按照[快速开始](QUICKSTART.zh-CN.md)把录音取到电脑上；本文件
> 是完整参考。

一个用 Go 编写的程序，通过 **USB（adb）** 控制 **搜狗 E1** 录音笔。它既可以作为
CLI 供人在无图形界面的机器上使用，也可以作为本地 HTTP 服务，让 Home Assistant、
同步守护进程或网页界面调用同一套操作；同时提供桌面 GUI：Linux 和 Windows 上的
`e1gui`、macOS 上的 `e1app` —— 见第 7 节。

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

### 1.3 e1ctl 使用的笔端目录结构

| 路径 | 用途 |
|---|---|
| `/userdata/databases/E1-DATA.db` | 录音数据库（日志模式为 `delete`，不是 WAL） |
| `/mnt/sdcard/<...>.wav` | 原始录音 |
| `/mnt/sdcard/<...>_denoise.mp3` | 降噪副本（笔端生成时才有） |
| `/userdata/e1sync/e1sync.sh` | 时钟辅助脚本（由 `e1ctl programs install clock` 安装） |
| `/userdata/e1sync/state/clock_status` | `rtc_ok` / `synced` / `estimated` |
| `/userdata/cfg/rockchip_test/auto_reboot.sh` | 开机钩子，由厂商的 `S98_lunch_init` 加载 |
| `/userdata/e1wifi/e1wifi` | WiFi 上传器（可选；需要 OSS 凭据） |
| `/userdata/e1atvv/e1atvv` | BLE ATVV 守护进程（可选；让笔以语音遥控器身份广播） |
| `/userdata/e1atvv/e1atvv.log` | ATVV 守护进程的日志 |

写入范围限于 `/userdata`（以及上面的厂商钩子路径）。`e1ctl` 绝不写入录音文件或
数据库。

---

## 2. 系统配置

### 2.1 要求

- Linux，且 `adb` 在 `PATH` 中（或设置 `adb_path`）；Windows 用于 `e1gui`。
- 仅需 Go 1.26+ 工具链用于**编译**；生成的二进制是静态的，没有运行时依赖。
- 使用可打开 USB 设备的用户账户。**不要以 root 身份运行。**

安装 adb 并授予 USB 访问权限的步骤见
[QUICKSTART.zh-CN.md](QUICKSTART.zh-CN.md) 第 3–4 步。

### 2.2 USB 权限（udev）

本仓库提供的规则（`systemd/99-e1-adb.rules`）匹配整个 Rockchip 厂商（`2207`），
因此覆盖 1.2 中的两种 USB 模式。它授予 `adbusers` 组（Arch/Omarchy）访问权限；
在 Debian/Ubuntu 上使用 `adb` 组。安装与验证见
[QUICKSTART.zh-CN.md](QUICKSTART.zh-CN.md) 第 4 步。

如果 `e1ctl` 报告 *"adb lists no device"*，原因可能是以下之一：未安装 adb、笔仍处
于仅 MTP 模式（1.2）、缺少 udev 规则，或需要重启 adb 守护进程
（`adb kill-server && adb start-server`）。

### 2.3 本机目录结构

| 路径 | 用途 | 创建者 |
|---|---|---|
| `~/.config/e1ctl/config.yaml` | 配置文件（可选；默认值可直接使用） | 你 |
| `~/.local/share/e1ctl/e1.db` | SQLite 状态（设备、录音、任务、集合） | `e1ctl` |
| `~/Music/E1录音/搜狗E1/yyyy-MM/` | 拷贝的音频 | `e1ctl`（`0755`） |

可用 `E1CTL_STORE_PATH` / `E1CTL_AUDIO_DIR` 覆盖状态/音频根目录（见 3.2），
用 `--config` 或 `E1CTL_CONFIG` 覆盖配置文件。

### 2.4 网络与暴露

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

### 2.5 Omarchy shell 插件

`omarchy/taweili.e1ctl` 是一个 [Omarchy](https://github.com/basecamp/omarchy)
shell 插件：栏上的小部件，以及以录音为主的面板。它只与 e1ctl 的**回环** HTTP
API 通信，因此不需要额外暴露，也绝不以 root 身份运行。

前提条件：`/usr/bin/e1ctl` 上是 e1ctl 0.2.0 或更新版本（`sudo make install`）、
用户服务正在运行，以及 `curl` —— 见
[QUICKSTART.zh-CN.md](QUICKSTART.zh-CN.md) 第 9 步。如果使用随附的单元，请先修正
其沙箱，使其能够写入 `~/.local/share/e1ctl`。

安装见 [QUICKSTART.zh-CN.md](QUICKSTART.zh-CN.md) 第 9 步。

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
| `ai.language` | `auto` | SenseVoice 语言：`auto`/`zh`/`en`/`ja`/`ko`/`yue` |
| `ai.model_dir` | `~/.local/share/e1ctl/models` | 语音模型的缓存目录 |
| `ai.model_mirror` | *(镜像，再回退 github.com)* | 模型下载源：可填镜像前缀（如 `https://gh-proxy.com/`），或填 `direct` 只用 github.com |
| `ai.summary_backend` | `auto` | 总结后端：`auto`/`ollama`/`deepseek`/`off` |
| `ai.ollama_url` | `http://127.0.0.1:11434` | Ollama 地址 |
| `ai.ollama_model` | `qwen2.5:7b` | 总结所用的 Ollama 模型 |
| `ai.deepseek_url` | `https://api.deepseek.com` | 兼容 OpenAI 的总结接口地址 |
| `ai.deepseek_model` | `deepseek-chat` | 总结所用的模型名 |
| `ai.deepseek_api_key` | `""` | API key；建议改用环境变量（见下） |
| `ai.timeout` | `300s` | 单次总结请求超时；转写不设超时 |

路径支持开头的 `~`。

`ai:` 一节只影响桌面应用（7.3）。总结的 key 以 bearer token 发送；请导出
`E1CTL_DEEPSEEK_API_KEY`，不要把 key 写进 YAML。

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
| `E1CTL_AI_LANGUAGE` | `ai.language` |
| `E1CTL_AI_MODEL_DIR` | `ai.model_dir` |
| `E1CTL_AI_MODEL_MIRROR` | `ai.model_mirror` |
| `E1CTL_AI_SUMMARY_BACKEND` | `ai.summary_backend` |
| `E1CTL_AI_TIMEOUT` | `ai.timeout`（时长） |
| `E1CTL_OLLAMA_URL` | `ai.ollama_url` |
| `E1CTL_OLLAMA_MODEL` | `ai.ollama_model` |
| `E1CTL_DEEPSEEK_URL` | `ai.deepseek_url` |
| `E1CTL_DEEPSEEK_MODEL` | `ai.deepseek_model` |
| `E1CTL_DEEPSEEK_API_KEY` | `ai.deepseek_api_key` |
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
e1ctl programs install atvv       # BLE 守护进程：让笔充当语音遥控器（开机自启）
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

- **hook** 让时钟脚本（以及已安装的上传器和 ATVV 守护进程）在每次开机时启动。
- **uploader** 是可选的。没有凭据时，`e1ctl` 会拒绝写入 `config.json`，
  而不是推一份坏配置。
- **atvv** 是可选的。它在笔上运行一个小守护进程，注册一个 BLE 外设，以
  `RC-XXXX` 名称广播小米遥控器（ATVV）档案，并把录音键的按下/松开转成 ATVV
  语音按键。支持该档案的宿主机（如 macOS 上的 **VoiceStickPlus**）便会把笔
  视为蓝牙语音遥控器：长按录音键即启动语音输入，音频在宿主机上识别并键入。
  未在录音时，Mark 键发送回车、Stop 键发送退格，长按 Stop 则按宿主机按键映射
  的连发节拍连续删除（守护进程读取笔端录音状态，故录音时这两个键保持原有
  含义）。按键在笔端去抖，且守护进程会在 BlueZ 释放广播后重新注册，使宿主机能重连。
  当宿主机订阅守护进程的 notify 特征（即已配对并在接收）时，守护进程会把它写进
  `/userdata/e1sync/state/pairing`，供笔端 UI 显示配对反馈。
  安装它会一并安装开机钩子，因此守护进程每次开机都会启动。安装走 USB
  （`e1ctl programs install atvv`，不涉及蓝牙），但功能本身走蓝牙。

---

## 5. CLI

```
e1ctl detect                     # 列出通过 adb 发现的 E1 设备
e1ctl status                     # 电量、时钟、WiFi、上传器、剩余空间
e1ctl list [--json] [--since …]  # 笔上的录音及同步状态
e1ctl sync [--min-duration N] [--dry-run] [--device SERIAL]
e1ctl pull <id> [--output DIR]   # 拷贝一条录音
e1ctl programs list|install|uninstall|start <clock|uploader|hook|atvv>
e1ctl serve [--addr 127.0.0.1:8787]
e1ctl discover [--service _e1ctl._tcp] [--domain local.] [--interface IF] [--timeout 5s]
e1ctl pens [--json]                  # 服务端的笔注册表
e1ctl connect <ip:port>              # 手动对网络笔执行 `adb connect`
e1ctl version
```

退出码：`0` 成功，`1` 操作错误（无设备、缺少 adb），`2` 用法错误。
`--json`（全局）输出机器可读结果。

---

## 6. HTTP API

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
POST /v1/programs/{kind}/install       # kind: clock | uploader | hook | atvv
POST /v1/programs/{kind}/start         # kind: clock | uploader | atvv
DELETE /v1/programs/{kind}             # kind: clock | uploader | hook | atvv
GET  /v1/events                        # SSE：同步进度 + 笔事件 + 录音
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

当可选的笔端录音 hook（见 `e1-re` 仓库）发布 `/userdata/e1sync/state/recording`
后，`/v1/status` 会多出一个 `recorder` 对象
（`{"recording":bool,"path":...,"since":<unix>}`），`/v1/events` 会在录音开始或
结束时携带一个 `recording` 事件，同样的值位于 `fields` 下。未安装该 hook 的笔会
省略这两者，行为不受影响。

---

## 7. 桌面 GUI（e1gui）

`e1gui` 是同一引擎的桌面前端，使用
[go-gui](https://github.com/go-gui-org/go-gui) 构建。一个无 CGO 的 Go 二进制
可在 Linux 和 Windows 上运行。如果已有 `e1ctl serve` 在运行，它会直接连接；
否则在同一进程内启动引擎并监听 `server.addr`。运行它不需要 root/管理员权限，
也不需要 systemd 单元。

在 macOS 上，同一引擎有它自己的前端 **`e1app`** —— 一个用
[Wails](https://wails.io) 构建的原生 `.app` —— 见
[7.3](#73-macos-桌面应用e1app)。

构建与运行见 [QUICKSTART.zh-CN.md](QUICKSTART.zh-CN.md) 第 8 步。在 Linux 上，
二进制在运行时才打开 X11/Wayland，而不是链接它们：`GOGUI_WAYLAND=0` 在 Wayland
桌面上强制使用 X11，`GOGUI_RENDERER=soft` 在没有可用 GPU 上下文时使用 CPU 渲染器。
Windows 版本也会自动回退到软件渲染器，或遵循 `GOGUI_RENDERER=soft`。

当安装了可选的笔端录音 hook（见 `e1-re` 仓库，§6）时，`e1gui` 会跟随
`/v1/events`，在状态卡上显示实时的**录音中**徽标（含当前文件名），并同步更新
托盘工具提示。

### 7.1 路径与配置

`e1gui` 读取与 `e1ctl` 相同的配置（3.1）；只有各用户默认路径不同：

| | Linux | Windows |
|---|---|---|
| 配置 | `~/.config/e1ctl/config.yaml`（遵循 `$XDG_CONFIG_HOME`） | `%AppData%\e1ctl\config.yaml` |
| 状态库 | `~/.local/share/e1ctl/e1.db`（遵循 `$XDG_DATA_HOME`） | `%LocalAppData%\e1ctl\e1.db` |
| 音频 | `~/Music/E1录音` | `%USERPROFILE%\Music\E1录音` |

可用 `--config`、`E1CTL_CONFIG`、`E1CTL_STORE_PATH`、`E1CTL_AUDIO_DIR` 以及
3.2 中的其他 `E1CTL_*` 变量覆盖。界面偏好（语言 中文 / English、主题、最小化到
托盘、筛选）由 go-gui 单独存储在应用 ID `e1gui` 之下。界面字体按平台选择
（Linux 上为 Noto Sans CJK SC，Windows 上为 Microsoft YaHei，macOS 上为
PingFang SC）；见 `docs/e1gui.md`。

### 7.2 故障排查

| 症状 | 处理 |
|---|---|
| 设置检查显示 **安装 adb** | 安装 platform-tools；检查 `PATH` 或 `E1CTL_ADB_PATH` |
| USB 项一直为红色 / `adb devices` 为空 | Linux：安装 udev 规则并加入用户组（[QUICKSTART.zh-CN.md](QUICKSTART.zh-CN.md) 第 4 步）；Windows：用 zadig 安装 WinUSB 驱动 |
| 黑窗或 `ErrNoGPUContext` | `GOGUI_RENDERER=soft ./e1gui` |
| Wayland 下渲染异常 | `GOGUI_WAYLAND=0 ./e1gui` |
| `e1gui is already running` | 已有一个实例拥有引擎；使用它，或从托盘退出 |
| 同步无法开始 | 在**高级**面板查看实际 API URL 和日志尾部 |

设计与实现说明位于 `notes/14-e1gui-design.md` 和 `docs/e1gui.md`。

### 7.3 macOS 桌面应用（e1app）

`app/` 是基于同一引擎的 macOS 桌面前端，打包为原生 `.app`，界面采用
WebView（基于 [Wails v2](https://wails.io)），与录音笔自身的屏幕一样使用
中文。它在进程内嵌引擎，通过 Go 绑定与前端通信，既不需要运行中的 `e1ctl
serve`，也不占用 HTTP 端口。它是独立的 Go 模块（`module e1ctl/app`，
`replace e1ctl => ../`），因此主仓库仍能保持 `CGO_ENABLED=0` 构建。

#### 7.3.1 安装

**发布包中不含 e1app**——发布归档只包含 Linux 和 Windows 的 `e1ctl` 与
`e1gui`——而且它需要 CGO，与仓库其它部分不同。请在将要运行它的 Mac 上构建：

| 要求 | 原因 |
|---|---|
| macOS，Apple 芯片**或** Intel | `sherpa-onnx-go-macos` 为两种架构都提供预编译库 |
| Go 1.26+ 与 Xcode 命令行工具（`xcode-select --install`） | 语音引擎是 CGO |
| Node.js 与 npm | `wails build` 会为前端执行 `npm install` 和 `npm run build` |
| `adb`（Android platform-tools） | 应用会在 `PATH`、Homebrew 和 Android Studio 的常见位置查找它 |

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@latest   # 只需一次
cd app
wails build -platform darwin
open build/bin/e1app.app          # 或把 .app 拖进 /Applications
```

该 bundle 未做公证，从网络下载来的副本需要手动放行一次（右键 → **打开**），
或者：

```sh
xattr -dr com.apple.quarantine /Applications/e1app.app
```

**没有 Wails CLI 时**——当 `wails` 本身装不上时——先构建前端，再直接运行该
模块。`frontend/dist` 被 git 忽略，而 `go:embed` 需要它存在；Wails 的 macOS
代码还会调用 `UTType`，CLI 会替你链接这个框架，所以需要手动加上：

```sh
cd app/frontend && npm install && npm run build
cd ..
CGO_LDFLAGS="-framework UniformTypeIdentifiers" go build -tags production -o e1app .
./e1app
```

#### 7.3.2 首次运行

它读取与 `e1ctl` 相同的配置（§3.1）。在 macOS 上，按用户的默认路径为：

| | macOS |
|---|---|
| 配置 | `~/Library/Application Support/e1ctl/config.yaml` |
| 状态库 | `~/.local/share/e1ctl/e1.db` |
| 音频 | `~/Music/E1录音` |
| 模型 | `~/.local/share/e1ctl/models` |

配置文件不存在也没关系——每个取值都会回退到 §3.1 中的默认值。这里没有
`--config` 参数；如需改变这些位置，请使用 `E1CTL_CONFIG`、`E1CTL_AUDIO_DIR`、
`E1CTL_STORE_PATH` 或 `E1CTL_AI_MODEL_DIR`。

#### 7.3.3 使用

1. 在开启 adb 的情况下用 USB 连接录音笔，然后点击顶栏的 **刷新**。设备卡片变为
   绿色，并显示电量、可用空间、笔端时钟、WiFi 状态、固件版本和录音数量。
2. **立即同步**会拷贝新的录音；**试运行**只列出同步会拷贝的内容，不写入任何
   文件。
3. 三个标签页分别承载两个列表和日志：**录音笔**（仍在笔上）、**本地已下载**
   （本地库）和 **同步记录**（同步日志）。
4. **录音笔**中的一行提供该条录音的 **下载**。**本地已下载**中的一行提供四个
   操作：**播放**、**AI**、**重命名** 和 **目录**。
5. **播放**会在窗口底部打开播放器条——播放/暂停、可拖动的进度条、已播与总
   时长，以及 0.75×–2× 倍速。它通过应用自身的 asset server 串流文件
   （`GET /audio?id=<id>`，用 store 解析 id 并提供文件），因此不涉及任何外部
   播放器；若笔端在 `.wav` 旁生成了降噪 `.mp3`，则优先播放它。
6. **重命名**修改库内标题，笔端自带标题不受影响。**目录**在访达中定位文件。
7. 顶栏的 **信息** 显示版本、正在使用的 `adb`、录音目录、状态库、时区和笔的
   序列号。

#### 7.3.4 转写与总结

**AI** 打开转写与总结弹窗：

- **下载语音模型**首次使用时获取语音模型——体积数百兆，链路中断后会续传而不是
  重新开始。弹窗中的「语音模型」一行会显示它们是否已就绪。
- **开始转写**离线运行识别器，使用 `sherpa-onnx` + **SenseVoiceSmall**（int8
  ONNX），位于 `ai.model_dir` 下。长录音会按 Silero VAD 的静音切分后逐段解码，
  进度通过 `ai` 事件上报给界面。两个模型文件都取自 GitHub 上
  `k2-fsa/sherpa-onnx` 的 release，经国内可用的 GitHub 代理下载
  （`ai.model_mirror` 可覆盖）。
- **生成总结**以已保存的转写文本作为提示词，调用本地 **Ollama**
  （`/api/chat`）或兼容 OpenAI 的 **DeepSeek**（`/chat/completions`）；
  `ai.summary_backend: auto` 会优先使用可连通的 Ollama，没有时回退到配置了 key
  的 DeepSeek。要在启动前设置 `E1CTL_DEEPSEEK_API_KEY` 才能使用 API 后端。

转写与总结都按录音存进 `ai_notes` 表，并在列表行上显示（`已转写` / `已总结`），
也可以从弹窗中复制出来。转写与总结是串行的：同一时刻只跑一个任务。

---

## 8. 从 macOS 应用复刻的行为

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
| 笔端程序 | 时钟脚本、钩子与 ATVV 守护进程按 MD5 比较；上传器按日志中的版本号比较 |
| 上传器通知 | 已拷贝的路径追加到 `/userdata/e1wifi/state/uploaded` |

## 9. 安全说明

- **不对设备提供的字符串做 shell 拼接。** 来自数据库的路径会先校验（必须是绝对
  路径、位于 `/mnt/sdcard` 或 `/userdata` 下、不含 `..`、不含 shell 元字符），
  编码后才传给设备 shell 命令。
- **最小权限。** 不要以 root 运行；udev 规则加上 `adbusers`/`adb` 组就够了。
  systemd 单元以用户身份运行，只写入音频目录和 `~/.local/share/e1ctl`。
- **回环优先。** 非回环绑定必须有令牌，且 API 是明文 HTTP。
- **文件系统安全。** 音频目录以 `0755` 创建；失败或取消时会删除 `.part` 文件。

## 10. 状态

SQLite 位于 `~/.local/share/e1ctl/e1.db`（纯 Go 驱动，WAL 模式）：已知设备、
录音及其本地路径和状态、任务，以及每设备的 `handled` / `before` / `clock_off`
集合。崩溃后重新运行不会重复文件或重复拷贝。

## 11. 故障排查

| 症状 | 原因 / 处理 |
|---|---|
| `adb lists no device` | 未安装 adb；笔仍处于仅 MTP 模式（1.2）；未安装 udev 规则（2.2）；重启 adb 守护进程 |
| `unauthorized` | 解锁笔并接受本机密钥 |
| `none is an RK3308 with E1-DATA.db` | 该序列号不是 E1，或笔的数据库缺失 |
| `clock: unknown` | 未安装 `/userdata/e1sync` —— 运行 `e1ctl programs install clock` |
| `clock: estimated` | 笔的硬件时钟被重置；e1ctl 会在下次连接时用本机时间设置，或笔接入 WiFi 后由辅助脚本校正 |
| 某条录音被跳过 | 仍在录制（`duration 0`）、太短、修改时间不足 60 秒，或首次出现时被标记为 `before` |
| 拷贝中途停止 | `.part` 文件已删除；重新运行 `e1ctl sync` |

## 12. 构建与测试

笔端上传器源码以 vendor 形式放在 `pen/e1wifi`（来自
[yinloo](https://github.com/seabird000/yinloo)，MIT；见
`THIRD_PARTY_LICENSES.md`）。`./build.sh` 默认用它重建
`internal/assets/e1wifi-arm64`，通过 Go 交叉编译 —— 不需要单独的工具链：

```sh
./build.sh                  # 重建 arm64 程序，然后构建 e1ctl
SKIP_UPLOADER=1 ./build.sh  # 保留预构建的 internal/assets/e1wifi-arm64
SKIP_ATVV=1 ./build.sh      # 保留预构建的 internal/assets/e1atvv-arm64
PEN_DIR=/path/to/yinloo/pen ./build.sh   # 从上游检出构建
make pen-uploader           # 仅重建/嵌入上传器
make refresh-uploader       # 同一目标，沿用旧名称
make check-uploader         # 对照 pen/e1wifi 校验架构和版本
make pen-e1atvv             # 仅重建/嵌入 ATVV 守护进程（pen/e1atvv）
make check-e1atvv           # 校验嵌入的 ATVV 守护进程为 linux/arm64
go build ./cmd/e1ctl        # 仅构建宿主机版本，使用当前资源
make install                # 安装二进制、systemd 单元、udev 规则、示例配置
```

`e1ctl` 二进制是静态的，并嵌入笔端程序（`e1sync.sh`、`auto_reboot.sh`、
`e1wifi-arm64`、`e1atvv-arm64`），因此部署的机器不需要其他东西。ATVV 守护进程
源码以 vendor 形式放在 `pen/e1atvv`。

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

### 12.1 发布

`make release VERSION=x.y.z` 是发布路径：它会更新
`internal/version/version.go` 和 `cmd/e1gui/appinfo.toml`，为 `CHANGELOG.md`
加盖版本戳，提交，打标签 `vX.Y.Z` 并推送。标签推送会运行
`.github/workflows/release.yml`：它校验标签与 `internal/version` 一致，构建产物
并发布 GitHub Release。每个平台一个包，同时包含两个程序：

| 产物 | 内容 |
|---|---|
| `e1ctl-<ver>-linux-amd64.tar.gz` | `e1ctl` + `e1gui`、`e1gui` 的 `.desktop` 条目、`install.sh`、systemd 单元、udev 规则、示例配置以及文档 |
| `e1ctl-<ver>-windows-amd64.zip` | `e1ctl.exe` + `e1gui.exe` 以及文档 |
| `SHA256SUMS` | 上述两个压缩包的校验和 |

`make dist` 在本地把同样的产物构建到 `dist/`，用于预演。CI
（`.github/workflows/ci.yml`）在每次推送和 PR 上运行 `gofmt`、`go vet`、
`go test ./...` 以及一次 Windows 交叉编译。

## 13. 许可证

**GPL-3.0-or-later** —— 见 `LICENSE`。每个 Go 源文件都带有
`SPDX-License-Identifier: GPL-3.0-or-later` 行。

部分嵌入的资源和行为来自配套项目
[yinloo](https://github.com/seabird000/yinloo)，该项目采用 MIT 许可证；这些文件
保留 MIT 条款（`internal/assets/*.sh`，以及由 `yinloo/pen/e1wifi` 构建的
`e1wifi-arm64` 二进制）。完整声明见 `THIRD_PARTY_LICENSES.md`。

## 14. 代码结构

```
cmd/e1ctl/            CLI 与 HTTP 服务入口
cmd/e1gui/            桌面 GUI 入口（Linux + Windows）
app/                  macOS 桌面应用（Wails v2 WebView，独立 Go 模块）
internal/adb/         adb 执行封装（超时、取消、不拼接 shell 字符串）
internal/config/      YAML + 环境变量配置、路径展开
internal/e1/          检测、状态、录音、拉取、程序、时钟
internal/store/       SQLite 任务/录音/已处理集合
internal/sync/        幂等同步 worker + 事件流
internal/server/      HTTP API、认证、SSE
internal/mdns/        mDNS/DNS-SD 广播与地址选择
internal/cli/         cobra 命令树
internal/gui/         GUI 应用：引擎连接/启动、视图、托盘、设置
internal/assets/      嵌入的 e1sync.sh、auto_reboot.sh、e1wifi-arm64、e1atvv-arm64
testdata/             假 adb、合成数据库、golden JSON
examples/e1-hello/    原生菜单示例应用
examples/e1-discovery/ 笔端 mDNS 浏览器与遥控应用
omarchy/              Omarchy shell 插件（栏小部件 + 录音面板）
```
