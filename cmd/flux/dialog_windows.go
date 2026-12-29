package main

import (
	"fmt"
	"os"
	"runtime"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Layout of the Win32 OPENFILENAMEW structure, including the reserved
// fields required by the Explorer-style common file dialogs.
type openFileName struct {
	size                                 uint32
	owner                                windows.HWND
	instance                             windows.Handle
	filter, customFilter                 *uint16
	maxCustomFilter, filterIndex         uint32
	file                                 *uint16
	maxFile                              uint32
	fileTitle                            *uint16
	maxFileTitle                         uint32
	initialDir, title                    *uint16
	flags                                uint32
	fileOffset, fileExtension            uint16
	defaultExt                           *uint16
	customData, hook, template, reserved uintptr
	reservedBits, flagsEx                uint32
}

var commonDialogs = windows.NewLazySystemDLL("comdlg32.dll")
var activeWindow = windows.NewLazySystemDLL("user32.dll").NewProc("GetActiveWindow")

func chooseCircuit(save bool, dir, name string) (string, error) {
	// The window owner and CommDlgExtendedError are thread-local.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	owner, _, _ := activeWindow.Call()
	const (
		overwritePrompt = 0x2
		hideReadOnly    = 0x4
		noChangeDir     = 0x8
		pathMustExist   = 0x800
		fileMustExist   = 0x1000
		explorer        = 0x80000
		enableSizing    = 0x800000
	)
	flags := uint32(hideReadOnly | noChangeDir | pathMustExist | explorer | enableSizing)
	fn, title := "GetOpenFileNameW", "Open Flux circuit"
	filter := "Flux circuits (*.flx)\x00*.flx\x00"
	if save {
		fn, title = "GetSaveFileNameW", "Save Flux circuit"
		flags |= overwritePrompt
	} else {
		flags |= fileMustExist
		filter += "Legacy Flux circuits (*.json)\x00*.json\x00"
	}
	filters := utf16.Encode([]rune(filter + "\x00"))
	buf := make([]uint16, 32768)
	initial, err := windows.UTF16FromString(name)
	if err != nil || len(initial) > len(buf) {
		return "", fmt.Errorf("invalid file name")
	}
	copy(buf, initial)
	d := openFileName{owner: windows.HWND(owner), filter: &filters[0], filterIndex: 1,
		file: &buf[0], maxFile: uint32(len(buf)), flags: flags, title: windows.StringToUTF16Ptr(title),
		defaultExt: windows.StringToUTF16Ptr("flx")}
	d.size = uint32(unsafe.Sizeof(d))
	if dir != "" {
		d.initialDir = windows.StringToUTF16Ptr(dir)
	}
	ok, _, _ := commonDialogs.NewProc(fn).Call(uintptr(unsafe.Pointer(&d)))
	if ok == 0 {
		code, _, _ := commonDialogs.NewProc("CommDlgExtendedError").Call()
		if code == 0 {
			return "", nil
		}
		return "", fmt.Errorf("Windows error 0x%X", code)
	}
	path := windows.UTF16ToString(buf)
	if !save {
		return path, nil
	}
	// Windows adds the default extension only when no other extension
	// was entered. Still confirm replacement of the actual .flx target.
	final := flxName(path)
	if path != final {
		if _, err := os.Stat(final); err == nil {
			answer, err := windows.MessageBox(d.owner, windows.StringToUTF16Ptr("Replace the existing file?\n"+final), d.title,
				windows.MB_YESNO|windows.MB_ICONWARNING|windows.MB_DEFBUTTON2)
			if err != nil || answer != 6 {
				return "", err
			}
		} else if !os.IsNotExist(err) {
			return "", err
		}
	}
	return final, nil
}
