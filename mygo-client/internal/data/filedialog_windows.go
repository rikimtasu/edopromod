package data

import (
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	modComdlg32        = syscall.NewLazyDLL("comdlg32.dll")
	procGetOpenFileW   = modComdlg32.NewProc("GetOpenFileNameW")
)

type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        unsafe.Pointer
	dwReserved        uint32
	flagsEx           uint32
}

const (
	ofnFileMustExist = 0x00001000
	ofnPathMustExist = 0x00000800
	ofnNoChangeDir   = 0x00000008
	ofnExplorer      = 0x00080000
)

// PickFile opens a zero-CGO native Windows File Open dialog.
// filterPairs must be alternating [label, pattern] entries (e.g. "Audio Files", "*.mp3;*.ogg;*.flac;*.wav").
func PickFile(title, initialDir string, filterPairs ...string) (string, bool) {
	if err := procGetOpenFileW.Find(); err != nil {
		return "", false
	}

	var filterStr strings.Builder
	for _, s := range filterPairs {
		filterStr.WriteString(s)
		filterStr.WriteByte(0)
	}
	filterStr.WriteByte(0)
	filterUTF16 := utf16.Encode([]rune(filterStr.String()))

	fileBuf := make([]uint16, 4096)
	titleUTF16, _ := syscall.UTF16PtrFromString(title)

	var dirPtr *uint16
	if initialDir != "" {
		dirPtr, _ = syscall.UTF16PtrFromString(initialDir)
	}

	ofn := openFileNameW{
		lpstrFilter:     &filterUTF16[0],
		nFilterIndex:    1,
		lpstrFile:       &fileBuf[0],
		nMaxFile:        uint32(len(fileBuf)),
		lpstrInitialDir: dirPtr,
		lpstrTitle:      titleUTF16,
		flags:           ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir | ofnExplorer,
	}
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))

	ret, _, _ := procGetOpenFileW.Call(uintptr(unsafe.Pointer(&ofn)))
	if ret == 0 {
		return "", false
	}
	return syscall.UTF16ToString(fileBuf), true
}

// PickAudioFile opens a native Windows picker for MP3, OGG, FLAC, WAV, and AIFF audio files.
func PickAudioFile(title, initialDir string) (string, bool) {
	return PickFile(
		title,
		initialDir,
		"Audio Files (*.mp3;*.ogg;*.flac;*.wav;*.aiff)", "*.mp3;*.ogg;*.flac;*.wav;*.aiff;*.aif",
		"All Files (*.*)", "*.*",
	)
}

// PickImageFile opens a native Windows picker for PNG/JPG/WebP artwork & custom backgrounds.
func PickImageFile(title, initialDir string) (string, bool) {
	return PickFile(
		title,
		initialDir,
		"Image Files (*.png;*.jpg;*.jpeg;*.webp)", "*.png;*.jpg;*.jpeg;*.webp",
		"All Files (*.*)", "*.*",
	)
}
