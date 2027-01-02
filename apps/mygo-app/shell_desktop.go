//go:build !android

package main

import (
	_ "embed"

	"github.com/egoist/mygo"
)

//go:embed tray_icon.png
var trayIconPNG []byte

const (
	supportsDesktopTray      = true
	supportsDesktopAutostart = true
	supportsCustomTitleBar   = true
)

func applyDesktopWindowOptions(opts *mygo.WindowOptions) {
	opts.TitleBarStyle = mygo.TitleBarHidden
	opts.HideWindowButtons = true
}

func requestSingleInstanceLock(onSecond func()) bool {
	if !mygo.App.RequestSingleInstanceLock() {
		return false
	}
	mygo.App.OnSecondInstance(func(_ []string, _ string) {
		if onSecond != nil {
			onSecond()
		}
	})
	return true
}

func currentOpenAtLogin() bool {
	return mygo.App.OpenAtLogin()
}

func applyOpenAtLogin(enabled bool) error {
	return mygo.App.SetOpenAtLogin(enabled)
}

func setupDesktopTray(win *mygo.Window, isRemote bool, state *shellRuntimeState, showSetupFn func()) *mygo.Tray {
	items := []*mygo.MenuItem{
		{
			ID:    "show",
			Label: "Show Resonare",
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				win.Show()
				win.Focus()
			},
		},
	}
	if isRemote && showSetupFn != nil {
		items = append(items, &mygo.MenuItem{
			ID:    "switch-station",
			Label: "Switch Station...",
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				showSetupFn()
				win.Show()
				win.Focus()
			},
		})
	}
	items = append(items,
		&mygo.MenuItem{Type: mygo.MenuItemSeparator},
		&mygo.MenuItem{
			ID:    "quit",
			Label: "Quit",
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				mygo.App.Quit()
			},
		},
	)
	menu := mygo.NewMenu(items)
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "resonare-main",
		Icon:    trayIconPNG,
		ToolTip: "Resonare",
		Menu:    menu,
	})
	if err != nil {
		return nil
	}
	win.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting && state.isCloseToTray() {
			e.PreventDefault()
			win.Hide()
		}
	})
	return tray
}
