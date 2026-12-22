//go:build windows

package data

import (
	"fmt"
	"sort"
	"strings"
	"syscall"
	"unsafe"
)

type displayMode struct {
	DeviceName         [32]uint16
	SpecVersion        uint16
	DriverVersion      uint16
	Size               uint16
	DriverExtra        uint16
	Fields             uint32
	PositionX          int32
	PositionY          int32
	DisplayOrientation uint32
	DisplayFixedOutput uint32
	Color              int16
	Duplex             int16
	YResolution        int16
	TTOption           int16
	Collate            int16
	FormName           [32]uint16
	LogPixels          uint16
	BitsPerPel         uint32
	PelsWidth          uint32
	PelsHeight         uint32
	DisplayFlags       uint32
	DisplayFrequency   uint32
	ICMMethod          uint32
	ICMIntent          uint32
	MediaType          uint32
	DitherType         uint32
	Reserved1          uint32
	Reserved2          uint32
	PanningWidth       uint32
	PanningHeight      uint32
}

var (
	user32Display         = syscall.NewLazyDLL("user32.dll")
	enumDisplaySettings   = user32Display.NewProc("EnumDisplaySettingsW")
	changeDisplaySettings = user32Display.NewProc("ChangeDisplaySettingsW")
	getDPIForWindow       = user32Display.NewProc("GetDpiForWindow")
	getDPIForSystem       = user32Display.NewProc("GetDpiForSystem")
)

// DisplayDIPScale converts physical display pixels into the logical units used by MyGo windows.
func DisplayDIPScale(hwnd uintptr) float64 {
	var dpi uintptr
	if hwnd != 0 {
		dpi, _, _ = getDPIForWindow.Call(hwnd)
	}
	if dpi == 0 {
		dpi, _, _ = getDPIForSystem.Call()
	}
	if dpi < 96 {
		return 1
	}
	return 96.0 / float64(dpi)
}

func currentDisplayMode() (displayMode, bool) {
	var mode displayMode
	mode.Size = uint16(unsafe.Sizeof(mode))
	ok, _, _ := enumDisplaySettings.Call(0, ^uintptr(0), uintptr(unsafe.Pointer(&mode)))
	return mode, ok != 0
}

func DisplayModes() []string {
	modes := map[string]bool{}
	var current displayMode
	if mode, ok := currentDisplayMode(); ok {
		current = mode
		modes[fmt.Sprintf("%dx%d", mode.PelsWidth, mode.PelsHeight)] = true
	}
	for i := uintptr(0); i < 512; i++ {
		var mode displayMode
		mode.Size = uint16(unsafe.Sizeof(mode))
		ok, _, _ := enumDisplaySettings.Call(0, i, uintptr(unsafe.Pointer(&mode)))
		if ok == 0 {
			break
		}
		if mode.PelsWidth > 0 && mode.PelsHeight > 0 {
			modes[fmt.Sprintf("%dx%d", mode.PelsWidth, mode.PelsHeight)] = true
		}
	}
	out := make([]string, 0, len(modes))
	for mode := range modes {
		out = append(out, mode)
	}
	sort.Slice(out, func(i, j int) bool {
		var wi, hi, wj, hj int
		fmt.Sscanf(out[i], "%dx%d", &wi, &hi)
		fmt.Sscanf(out[j], "%dx%d", &wj, &hj)
		if wi*hi != wj*hj {
			return wi*hi < wj*hj
		}
		return wi < wj
	})
	if current.PelsWidth != 0 {
		selected := fmt.Sprintf("%dx%d", current.PelsWidth, current.PelsHeight)
		for i, mode := range out {
			if mode == selected {
				copy(out[1:i+1], out[0:i])
				out[0] = selected
				break
			}
		}
	}
	return out
}

func DefaultDisplayMode() string {
	if modes := DisplayModes(); len(modes) > 0 {
		return modes[0]
	}
	return "1280x720"
}

var displayModeChanged bool

func ApplyDisplayMode(value string, fullscreen bool) error {
	if !fullscreen {
		if !displayModeChanged {
			return nil
		}
		result, _, _ := changeDisplaySettings.Call(0, 0)
		if result != 0 {
			return fmt.Errorf("restore desktop display mode: result %d", result)
		}
		displayModeChanged = false
		return nil
	}
	var width, height uint32
	if _, err := fmt.Sscanf(strings.TrimSpace(value), "%dx%d", &width, &height); err != nil || width == 0 || height == 0 {
		return fmt.Errorf("invalid display mode %q", value)
	}

	// Skip ChangeDisplaySettingsW when the requested resolution already matches the active desktop mode.
	// Borderless fullscreen runs directly on the desktop compositor; forcing a hardware mode switch causes
	// a 2-4 second black screen and can inadvertently drop the monitor's refresh rate.
	cur, hasCur := currentDisplayMode()
	if hasCur && cur.PelsWidth == width && cur.PelsHeight == height {
		if displayModeChanged {
			result, _, _ := changeDisplaySettings.Call(0, 0)
			if result == 0 {
				displayModeChanged = false
			}
		}
		return nil
	}

	var mode displayMode
	var fallback displayMode
	found := false
	hasFallback := false
	for i := uintptr(0); i < 512; i++ {
		cand := displayMode{Size: uint16(unsafe.Sizeof(mode))}
		ok, _, _ := enumDisplaySettings.Call(0, i, uintptr(unsafe.Pointer(&cand)))
		if ok == 0 {
			break
		}
		if cand.PelsWidth == width && cand.PelsHeight == height {
			if !hasFallback {
				fallback = cand
				hasFallback = true
			}
			// Prefer a mode matching the desktop's refresh rate and color depth.
			if hasCur && cand.DisplayFrequency == cur.DisplayFrequency && cand.BitsPerPel == cur.BitsPerPel {
				mode = cand
				found = true
				break
			}
		}
	}
	if !found {
		if !hasFallback {
			return fmt.Errorf("display mode %s is not supported", value)
		}
		mode = fallback
	}
	mode.Fields = 0x00180000 // DM_PELSWIDTH | DM_PELSHEIGHT
	if hasCur && mode.DisplayFrequency > 0 {
		mode.Fields |= 0x00400000 // DM_DISPLAYFREQUENCY
	}
	result, _, _ := changeDisplaySettings.Call(uintptr(unsafe.Pointer(&mode)), 0x00000004) // CDS_FULLSCREEN
	if result != 0 {
		return fmt.Errorf("set display mode %s: result %d", value, result)
	}
	displayModeChanged = true
	return nil
}
