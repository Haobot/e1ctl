# e1ctl 快速开始

> 其他语言：[English](QUICKSTART.md)

把 **搜狗 E1** 录音笔里的录音取到电脑上。这是最短的路径；完整参考见
[README.zh-CN.md](README.zh-CN.md)。

## 1. 你需要什么

- 一支 **搜狗 E1 AI 录音笔**（Rockchip RK3308，通过 adb 连接）—— 见
  [README 第 1 节](README.zh-CN.md#1-设备)。
- 一台 Linux 或 Windows 电脑。
- `adb`（Android platform-tools）在 `PATH` 中。
- 对笔的 USB 访问权限 —— 用 udev 规则，**不要用 root**（第 4 步）。
- 可选：图形会话，用于桌面 GUI（`e1gui`，第 8 步）。

## 2. 准备录音笔

1. 在设备上开启 adb：
   **通用设置 → 关于本机 → 连续点「MAC 地址」→ 开发者模式 → 基本设置 → adb**。
2. 保持笔有电。`e1ctl` 不会因电量低而中断录音，但笔自身的 WiFi 上传器在电量
   低于 15 % 时会跳过上传。
3. 屏幕熄灭几分钟后，笔会挂起到内存。同步前请按电源键唤醒，否则可能读到过期
   数据。

## 3. 安装 adb

| 发行版 | 命令 |
|---|---|
| Debian / Ubuntu | `sudo apt install android-tools-adb` |
| Fedora | `sudo dnf install android-tools` |
| Arch / Omarchy | `sudo pacman -S android-tools` |

在 Windows 上，安装 Google 的 **platform-tools** 并把 `adb.exe` 加入 `PATH`，
或把 `E1CTL_ADB_PATH` 指向它（例如
`E1CTL_ADB_PATH=C:\platform-tools\adb.exe`）。

## 4. 授予 USB 访问权限（Linux）

没有规则时，只有 root 能打开笔。安装本仓库提供的规则：

```sh
sudo install -Dm644 systemd/99-e1-adb.rules /etc/udev/rules.d/99-e1-adb.rules
sudo udevadm control --reload
sudo udevadm trigger --subsystem-match=usb --attr-match=idVendor=2207
```

然后拔下并重新插入笔。该规则授予 `adbusers` 组（Arch/Omarchy）访问权限；在
Debian/Ubuntu 上，把 `GROUP="adbusers"` 改为 `GROUP="adb"`，并把你的用户加入
该组（`usermod -aG adb $USER`，然后重新登录）。

验证：

```sh
adb devices -l                                                  # 应列出这支笔
groups | tr ' ' '\n' | grep -E 'adbusers|^adb$'
```

如果 `e1ctl` 报告 *"adb lists no device"*，见
[README 第 11 节](README.zh-CN.md#11-故障排查)。

## 5. 构建 e1ctl

```sh
go build ./cmd/e1ctl        # 在当前目录生成宿主机二进制
sudo make install           # /usr/bin/e1ctl + udev 规则 + 用户单元 + 示例配置
```

`sudo make install` 也会一并安装 udev 规则和 systemd 用户单元，因此第 4 步和第 9 步
也顺带完成了。交叉编译与打包见
[README 第 12 节](README.zh-CN.md#12-构建与测试)。

## 6. 检查连接

```sh
e1ctl detect        # 列出通过 adb 发现的 E1 设备
e1ctl status        # 电量、时钟、WiFi、上传器、剩余空间
e1ctl list          # 笔上的录音及同步状态
```

## 7. 首次同步

```sh
e1ctl sync --dry-run    # 先看计划，不实际拷贝
e1ctl sync              # 拷贝新增录音
```

笔在**首次连接**时已存在的录音会被标记为 `before`，不会自动拷贝，因此新接手的
笔不会产生意外的历史积压。用 `e1ctl pull <id>` 主动拷一条；此后每次 `e1ctl sync`
只拷贝新增内容。

文件落在 `<audio_dir>/<device_name>/yyyy-MM/<basename>.wav` —— 默认为
`~/Music/E1录音/搜狗E1/yyyy-MM/` —— 如果笔生成了降噪副本，会以 `<stem>.mp3`
放在旁边。拷贝先写入 `.part`，完成后才改名为正式文件名；已存在且大小相同的文件
会跳过，因此重复运行是幂等的。配置项见
[README 第 3 节](README.zh-CN.md#3-e1ctl-配置)。

## 8. 运行桌面 GUI（可选）

`e1gui` 是同一引擎的窗口版。如果已有 `e1ctl serve` 在运行，它会直接连接；否则
在同一进程内启动引擎。

从仓库构建：

```sh
make gui            # ./e1gui      (linux/amd64)
make gui-windows    # ./e1gui.exe  (windows/amd64，GUI 子系统)
make gui-package    # 两者
./e1gui --version
```

在 Linux 上运行：

```sh
./e1gui                                 # 连接 e1ctl serve，否则启动内嵌引擎
./e1gui --connect http://host:8787      # 连接指定服务器
./e1gui --config ~/.config/e1ctl/config.yaml
```

`e1gui` 启动时会检查前置条件，并显示缺少的设置项（adb、USB 访问、图形会话）。
如果 `server.addr` 被占用，内嵌引擎会选择另一个回环端口，并在**高级**面板中显示
实际 URL。第二次启动会打印 `e1gui is already running` 并退出；第一个实例拥有引擎
和状态库。从托盘菜单退出。路径、配置和故障排查见
[README 第 7 节](README.zh-CN.md#7-桌面-guie1gui)。

在 Windows 上运行：把 `e1gui.exe` 复制到电脑，安装 platform-tools，在笔上开启
adb，然后用 [zadig](https://zadig.akeo.ie/) 给录音笔的 **ADB Interface**
（USB `VID_2207&PID_0011`）安装 WinUSB 驱动 —— *Options → List All Devices*，
选择 E1 的 ADB Interface，把驱动替换为 **WinUSB**。这个一次性步骤需要管理员权限。
然后启动 `e1gui.exe`。细节见 [README 第 7 节](README.zh-CN.md#7-桌面-guie1gui)。

**macOS：** `app/` 是同一引擎的 Wails `.app`，需在将要运行它的 Mac 上从源码构建
（需要 CGO；Apple 芯片或 Intel 均可）—— 它**不在**发布包中：

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@latest   # 一次性
cd app && wails build -platform darwin
open build/bin/e1app.app
```

除同步外，它的列表行还能在应用内预览录音、重命名，并打开 **AI** 弹窗：离线转写
（SenseVoiceSmall，首次使用时下载）以及用本地 Ollama 或 DeepSeek API 生成总结。
想用 API 后端，启动前设置 `E1CTL_DEEPSEEK_API_KEY`。见
[README 7.3 节](README.zh-CN.md#73-macos-桌面应用e1app)。

## 9. 保持运行（可选）

**作为服务。** 安装用户单元并启用：

```sh
mkdir -p ~/.config/systemd/user
install -m644 systemd/e1ctl.service ~/.config/systemd/user/e1ctl.service
systemctl --user daemon-reload
systemctl --user enable --now e1ctl
curl -s http://127.0.0.1:8787/healthz
```

该单元在 `127.0.0.1:8787` 上提供 HTTP API，以你的用户身份运行，只写入音频目录
和状态目录。对于无登录用户的无头机器，若要使用**系统级**单元，安装到
`/etc/systemd/system/`，把 `User=` 设为拥有 USB 设备的账户；如需共享目录，可添加
`Environment=E1CTL_AUDIO_DIR=/var/lib/e1ctl/audio`。若只想在开机时同步一次而非常驻
服务，把 `ExecStart` 替换为 `/usr/bin/e1ctl sync`，并使用定时器或 `Type=oneshot`。

**Omarchy shell 插件。** 在 Omarchy 上：

```sh
omarchy/install-plugin.sh              # 复制到 ~/.config/omarchy/plugins 并加入栏区块
omarchy/install-plugin.sh --no-layout  # 仅安装
make install-plugin                    # 等同于第一种形式
omarchy restart shell                  # Quickshell 会缓存 QML；重新加载以编译新代码
omarchy plugin validate ~/.config/omarchy/plugins/taweili.e1ctl
```

其设置见 [README 第 2.5 节](README.zh-CN.md#25-omarchy-shell-插件)。

## 10. 下一步

- 配置项与 `E1CTL_*` 覆盖：[README 第 3 节](README.zh-CN.md#3-e1ctl-配置)
- 全部 CLI 命令：[README 第 5 节](README.zh-CN.md#5-cli)
- HTTP API：[README 第 6 节](README.zh-CN.md#6-http-api)
- 笔端程序（clock、hook、uploader）：[README 第 4 节](README.zh-CN.md#4-笔端程序)
- 故障排查：[README 第 11 节](README.zh-CN.md#11-故障排查)
