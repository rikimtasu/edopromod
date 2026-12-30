package views

import (
	"strconv"
	"time"

	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
)

// OBS Game Capture needs D3D11 Present calls even when it attaches to an
// idle menu. MyGo skips Present for identical scenes, so alternate a tiny
// patch matching the canvas behind the UI while the OBS hook is loaded.
func renderCaptureFrames() {
	ctx := ui.Current()
	pulse := ui.NewSignal(false)
	ui.Dynamic(func() {
		if pulse.Get() {
			ui.Box().IgnoreInput(true).Style(s.Width(1), s.Height(1), s.Background(theme.ColorCanvas))
		}
	})
	done := make(chan struct{})
	ui.OnCleanup(func() { close(done) })
	go func() {
		name, _ := windows.UTF16PtrFromString("graphics-hook" + strconv.Itoa(strconv.IntSize) + ".dll")
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				var module windows.Handle
				if windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, name, &module) == nil {
					ctx.Post(func() { pulse.Set(!pulse.Peek()) })
				}
			}
		}
	}()
}
