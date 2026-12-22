//go:build !windows

package data

func DisplayModes() []string                               { return []string{"1280x720", "1600x900", "1920x1080"} }
func DefaultDisplayMode() string                           { return "1280x720" }
func ApplyDisplayMode(value string, fullscreen bool) error { return nil }
func DisplayDIPScale(hwnd uintptr) float64                 { return 1 }
