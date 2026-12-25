package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"casebook/internal/applog"
	"casebook/internal/config"
	"casebook/internal/gui"
	"casebook/internal/library"
	"casebook/internal/ocr"
	"casebook/internal/worker"
)

var version = "0.2.0"

func main() {
	if len(os.Args) >= 2 && os.Args[1] == ocr.WeChatCommandName {
		os.Exit(ocr.RunWeChatCommand())
	}
	if len(os.Args) >= 3 && os.Args[1] == worker.CommandName {
		os.Exit(worker.Run(os.Args[2]))
	}

	closeLog, err := applog.Setup(version)
	if closeLog != nil {
		defer closeLog()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "无法初始化日志：%v\n", err)
	}

	executable, err := os.Executable()
	if err != nil {
		executable = os.Args[0]
	}
	executable, _ = filepath.Abs(executable)

	cfg := config.New()
	backend := library.NewManager(executable, version, cfg)
	uiApp := gui.New(backend)

	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		backend.Close()
	})
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:                "Casebook",
			Width:                1280,
			Height:               800,
			MinWidth:             1040,
			MinHeight:            680,
			StateKey:             "casebook-main",
			TitleBarStyle:        mygo.TitleBarHidden,
			TrafficLightPosition: &mygo.Point{X: 14, Y: 18},
			BackgroundColor:      "light-dark(#eef1f5, #171a1e)",
			Content:              ui.View(uiApp.View),
		})
		win.OnClosed(func() {
			backend.Close()
		})
		uiApp.Attach(win)
	})
	if err := mygo.App.Run(); err != nil {
		applog.Printf("启动失败：%v", err)
	}
}
