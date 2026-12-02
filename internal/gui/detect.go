// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package gui

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// SetupStep is one prerequisite shown in the first-run setup state.
type SetupStep struct {
	ID    string
	Title string
	Body  string
	OK    bool
	Hint  string
}

// DetectSetup probes the prerequisites the app cannot bundle: adb, the USB
// permission/driver, and the pen itself. It never installs anything.
func DetectSetup(ctx context.Context, adbPath string) []SetupStep {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	adbOK := false
	if out, err := exec.CommandContext(ctx, adbPath, "version").CombinedOutput(); err == nil || strings.Contains(string(out), "Android Debug Bridge") {
		adbOK = true
	}

	penOK := false
	if adbOK {
		out, err := exec.CommandContext(ctx, adbPath, "devices").CombinedOutput()
		if err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				fields := strings.Fields(line)
				if len(fields) >= 2 && fields[1] == "device" {
					penOK = true
				}
			}
		}
	}

	usbTitle := "配置 USB 权限（仅 Linux）"
	usbHint := "安装 udev 规则并把自己加入 adbusers 组（应用不会代你安装）：\n" +
		"sudo install -Dm644 99-e1-adb.rules /etc/udev/rules.d/\n" +
		"sudo usermod -aG adbusers $USER"
	if runtime.GOOS == "windows" {
		usbTitle = "安装 USB 驱动（Windows）"
		usbHint = "用 zadig 给录音笔装 WinUSB 驱动（应用不会代你安装）。"
	}

	return []SetupStep{
		{
			ID:    "adb",
			Title: "安装 adb",
			Body:  "下载 Android platform-tools，解压并把目录加入 PATH。",
			OK:    adbOK,
			Hint:  "https://developer.android.com/tools/releases/platform-tools",
		},
		{
			ID:    "usb",
			Title: usbTitle,
			Body:  "让当前用户能访问录音笔的 adb 接口。",
			OK:    penOK,
			Hint:  usbHint,
		},
		{
			ID:    "pen",
			Title: "连接录音笔",
			Body:  "用 USB 连接录音笔，等待识别。",
			OK:    penOK,
			Hint:  "",
		},
	}
}
