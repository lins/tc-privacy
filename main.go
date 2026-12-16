package main

import (
	"log"
	"os"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"tcprivacy/internal/privacy"
)

const appVersion = "1.0.0"

func hasArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

func main() {
	args := os.Args[1:]
	demo := hasArg(args, "--demo")
	noElevate := demo || hasArg(args, "--no-elevate") || os.Getenv("TC_PRIVACY_NO_ELEVATE") == "1"

	// Domain blocking edits the system hosts file and HKLM policy. On Windows
	// start elevated up front so the default first-run flow can complete in
	// one pass. If the UAC prompt is cancelled, keep running in limited mode
	// and offer the "提升权限" button.
	if !demo && runtime.GOOS == "windows" && !noElevate && !privacy.IsElevated() {
		if err := privacy.RelaunchElevated(args); err == nil {
			return
		}
	}

	mygo.App.SetName("TC Privacy")
	mygo.App.SetVersion(appVersion)

	var svc *privacy.Service
	if demo {
		var cleanup func()
		svc, cleanup = privacy.NewDemoService()
		defer cleanup()
	} else {
		svc = privacy.NewRealService()
	}

	a := newApp(svc, appOptions{
		version:   appVersion,
		autoStart: true,
	})

	if runtime.GOOS == "darwin" {
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{Role: mygo.RoleEditMenu},
			{Role: mygo.RoleWindowMenu},
		}))
	}

	mygo.App.WhenReady(func() {
		title := "TC Privacy"
		if demo {
			title = "TC Privacy · 演示模式"
		}
		mygo.NewWindow(mygo.WindowOptions{
			Title:     title,
			Width:     420,
			Height:    580,
			MinWidth:  400,
			MinHeight: 560,
			StateKey:  "main",
			Content:   ui.View(a.view),
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
