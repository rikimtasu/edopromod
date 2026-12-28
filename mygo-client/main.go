package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"
	"edopromod/mygo-client/internal/views"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	// Keep Go heap and Windows working set lean (comparable to native C++ EDOPro)
	// unless the user explicitly overrides GOGC / GOMEMLIMIT.
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(50)
	}
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(256 << 20)
	}
	root := data.ResolveRuntimeRoot()
	crashLogPath := filepath.Join(root, "client-crash.log")
	if info, err := os.Stat(crashLogPath); err == nil && info.Size() > 0 {
		_ = os.Rename(crashLogPath, filepath.Join(root, "client-crash.prev.log"))
	}
	if f, err := os.OpenFile(crashLogPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); err == nil {
		_ = debug.SetCrashOutput(f, debug.CrashOptions{})
		_ = f.Close()
	}
	installNativeCrashLogger(crashLogPath)
	if os.Getenv("EDOPROMOD_ONLINE_TRACE") == "1" {
		tracePath := filepath.Join(root, "online-trace.log")
		if info, err := os.Stat(tracePath); err == nil && info.Size() > 0 {
			_ = os.Rename(tracePath, filepath.Join(root, "online-trace.prev.log"))
		}
		_ = os.WriteFile(tracePath, nil, 0o644)
	}
	theme.RegisterFonts()
	if handedOff, err := data.StartPendingClientUpdate(root); err != nil {
		// Keep the current client available if the staged restart helper cannot start.
	} else if handedOff {
		os.Exit(0)
	}
	var win *mygo.Window
	dispatch := func(fn func()) {
		safeFn := func() {
			defer func() {
				if r := recover(); r != nil {
					if f, err := os.OpenFile(crashLogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
						_, _ = fmt.Fprintf(f, "\n[%s] ui-dispatch panic: %v\n%s\n", time.Now().Format(time.RFC3339), r, debug.Stack())
						_ = f.Close()
					}
				}
			}()
			fn()
		}
		if win != nil {
			win.Update(safeFn)
		} else {
			safeFn()
		}
	}

	app := views.NewApp(root, dispatch)
	views.AttachDuelController(app)

	mygo.App.WhenReady(func() {
		if err := data.ApplyDisplayMode(app.Config.DisplayResolution, app.Config.DisplayFullscreen); err != nil {
			app.Config.DisplayResolution = data.DefaultDisplayMode()
			_ = data.ApplyDisplayMode(app.Config.DisplayResolution, app.Config.DisplayFullscreen)
		}
		saveOnExit := func() {
			if app.Config != nil {
				if d := app.CurrentDeck.Get(); d != nil && d.Name != "" {
					app.Config.LastDeck = d.Name
				}
				_ = app.Config.Save()
			}
		}
		app.Exit = func() {
			saveOnExit()
			if win != nil {
				win.Close()
			}
			mygo.App.Quit()
		}
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:      "EDOProMod — MyGo GPU Edition",
			Width:      displayDimension(app.Config.DisplayResolution, 0, 1440, 0),
			Height:     displayDimension(app.Config.DisplayResolution, 1, 900, 0),
			MinWidth:   1024,
			MinHeight:  640,
			FullScreen: app.Config.DisplayFullscreen,
			Content:    ui.View(app.View),
		})
		win.OnClose(func(_ *mygo.CloseEvent) {
			saveOnExit()
		})
		if !app.Config.DisplayFullscreen {
			win.SetContentSize(
				displayDimension(app.Config.DisplayResolution, 0, 1440, win.NativeHandle()),
				displayDimension(app.Config.DisplayResolution, 1, 900, win.NativeHandle()),
			)
			win.Center()
		}
		app.ApplyDisplay = func(fullscreen bool, resolution string) error {
			if err := data.ApplyDisplayMode(resolution, fullscreen); err != nil {
				return err
			}
			win.SetFullScreen(fullscreen)
			if !fullscreen {
				win.SetContentSize(displayDimension(resolution, 0, 1440, win.NativeHandle()), displayDimension(resolution, 1, 900, win.NativeHandle()))
				win.Center()
			}
			return nil
		}
		app.StartAsync()
	})

	mygo.App.Run()
}

func displayDimension(value string, index int, fallback int, hwnd uintptr) int {
	parts := strings.Split(value, "x")
	if len(parts) != 2 || index < 0 || index > 1 {
		return fallback
	}
	n, err := strconv.Atoi(parts[index])
	if err != nil || n < 320 || n > 16384 {
		return fallback
	}
	return int(float64(n)*data.DisplayDIPScale(hwnd) + 0.5)
}
