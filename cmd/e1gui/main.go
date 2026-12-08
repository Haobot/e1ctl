// Command e1gui is the desktop front end for e1ctl.
// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"e1ctl/internal/config"
	egui "e1ctl/internal/gui"
	"e1ctl/internal/gui/views"

	gui "github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/appinfo"
	"github.com/go-gui-org/go-gui/gui/backend"
)

//go:embed appinfo.toml
var appinfoTOML []byte

var version = "dev"

func main() {
	inst, second, err := egui.Acquire()
	if err != nil {
		fatal(err)
	}
	if second {
		fmt.Println("e1gui is already running")
		return
	}
	defer inst.Release()

	var connect, cfgPath string
	var showVersion bool
	flag.StringVar(&connect, "connect", "", "attach to this server URL instead of starting the embedded engine")
	flag.StringVar(&cfgPath, "config", "", "config file (default from the OS config dir)")
	flag.BoolVar(&showVersion, "version", false, "print the version and exit")
	flag.Parse()
	if showVersion {
		fmt.Println("e1gui", version)
		return
	}

	cfg, err := loadConfig(cfgPath)
	if err != nil {
		fatal(err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	var eng *egui.Engine
	if connect != "" {
		eng, err = egui.StartRemote(ctx, connect, cfg.Server.AuthToken)
	} else {
		eng, err = egui.Start(ctx, cfg)
	}
	if err != nil {
		fatal(err)
	}
	defer eng.Close()

	gapp := gui.NewApp()
	gapp.ExitMode = gui.ExitOnTrayRemoved

	a := egui.NewApp(eng.Client, eng, cfg)
	a.GUIApp = gapp
	gapp.OnOpen = func(*gui.App, gui.OpenEvent) {
		a.Queue(func(w *gui.Window) { w.Show() })
	}
	inst.Attach(gapp)
	w := gui.NewWindow(gui.WindowCfg{
		State:          a,
		AppInfo:        appinfo.MustParse(appinfoTOML),
		Title:          "E1 Recorder",
		Width:          1100,
		Height:         720,
		OnCloseRequest: a.OnCloseRequest,
		OnEvent: func(e *gui.Event, w *gui.Window) {
			if e.Type != gui.EventKeyDown || e.KeyRepeat {
				return
			}
			switch e.TypedKey {
			case gui.KeyS:
				a.Sync(w.Ctx())
			case gui.KeyA:
				views.Advanced(w)
			case gui.KeyF, gui.KeySlash:
				w.SetFocus("search")
			case gui.KeyEscape:
				w.DialogDismiss()
			}
		},
		OnInit: func(w *gui.Window) {
			a.Window = w
			w.SetView(views.Root)
			if s, err := egui.LoadSettings(w); err == nil {
				a.Lang, a.Theme, a.Tray, a.Filter = s.Lang, s.Theme, s.Tray, s.Filter
			}
			egui.ApplyTheme(w, a.Theme)
			if err := egui.SetupTray(a); err != nil {
				fmt.Fprintln(os.Stderr, "e1gui: tray:", err)
			}
			go a.Refresh(ctx)
			go a.WatchRecorder(ctx)
			go func() {
				steps := egui.DetectSetup(ctx, cfg.ADBPath)
				a.Queue(func(*gui.Window) {
					a.Setup = steps
					for _, s := range steps {
						if !s.OK {
							a.ShowSetup = true
						}
					}
				})
			}()
		},
	})
	go func() {
		<-ctx.Done()
		a.Quit()
	}()
	backend.RunApp(gapp, w)
}

func loadConfig(path string) (config.Config, error) {
	if path != "" {
		return config.LoadFrom(path)
	}
	return config.Load()
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "e1gui:", err)
	os.Exit(1)
}
