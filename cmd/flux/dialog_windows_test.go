package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"github.com/hajimehoshi/ebiten/v2"
	"golang.org/x/sys/windows"
)

// Exercise the common dialogs from the real window thread. Send commands
// only to this test process's own named dialog, without global keystrokes.
type dialogTest struct {
	*app
	dir   string
	stage int
}

func (d *dialogTest) Update() error {
	d.stage++
	if d.stage < 3 {
		return d.app.Update()
	}
	if d.stage > 5 {
		return ebiten.Termination
	}
	save, cancel := d.stage == 3, d.stage == 5
	title, name := "Open Flux circuit", "Test \u03a9.flx"
	if save {
		title, name = "Save Flux circuit", "Test \u03a9"
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		user := windows.NewLazySystemDLL("user32.dll")
		find := user.NewProc("FindWindowW")
		post := user.NewProc("PostMessageW")
		visible := user.NewProc("IsWindowVisible")
		enabled := user.NewProc("IsWindowEnabled")
		item := user.NewProc("GetDlgItem")
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				hwnd, _, _ := find.Call(0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(title))))
				if hwnd == 0 {
					continue
				}
				var pid uint32
				windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
				if pid != uint32(os.Getpid()) {
					continue
				}
				id := uintptr(1) // IDOK
				if cancel {
					id = 2
				} // IDCANCEL
				// A cold Explorer dialog can have its title well before it
				// accepts commands. Only act on a ready button in this process.
				button, _, _ := item.Call(hwnd, id)
				shown, _, _ := visible.Call(button)
				ready, _, _ := enabled.Call(button)
				if shown != 0 && ready != 0 {
					post.Call(hwnd, 0x111, id, button) // WM_COMMAND
				}
			}
		}
	}()
	path, err := chooseCircuit(save, d.dir, name)
	if err != nil {
		return err
	}
	if cancel {
		if path != "" {
			return fmt.Errorf("cancel returned %s", path)
		}
		return nil
	}
	if path != filepath.Join(d.dir, "Test \u03a9.flx") {
		return fmt.Errorf("unexpected selection: %q", path)
	}
	if save {
		return d.saveTo(path)
	}
	b, err := loadFrom(path)
	if err != nil {
		return err
	}
	if len(b.Parts) != len(d.Parts) {
		return fmt.Errorf("incomplete file")
	}
	return nil
}

func TestNativeDialogs(t *testing.T) {
	if os.Getenv("FLUX_DIALOG_TEST") != "1" {
		t.Skip("opt-in Windows desktop test")
	}
	d := &dialogTest{app: newApp(), dir: t.TempDir()}
	ebiten.SetWindowSize(1120, 720)
	if err := runDesktop(d.app, d); err != nil {
		t.Fatal(err)
	}
	if d.stage < 6 {
		t.Fatal("window closed during dialog test")
	}
}
