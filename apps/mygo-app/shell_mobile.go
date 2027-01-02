//go:build android

package main

import "github.com/egoist/mygo"

const (
	supportsDesktopTray      = false
	supportsDesktopAutostart = false
	supportsCustomTitleBar   = false
)

func applyDesktopWindowOptions(_ *mygo.WindowOptions) {}

func requestSingleInstanceLock(_ func()) bool {
	return true
}

func currentOpenAtLogin() bool {
	return false
}

func applyOpenAtLogin(_ bool) error {
	return nil
}

func setupDesktopTray(_ *mygo.Window, _ bool, _ *shellRuntimeState, _ func()) *mygo.Tray {
	return nil
}
