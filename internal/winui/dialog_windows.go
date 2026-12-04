package winui

import (
	"fmt"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	enableWindow  = user.NewProc("EnableWindow")
	setFocus      = user.NewProc("SetFocus")
	setForeground = user.NewProc("SetForegroundWindow")
	sendMessage   = user.NewProc("SendMessageW")
	messageBox    = user.NewProc("MessageBoxW")
)

func (w *Window) Message(title, msg string) {
	messageBox.Call(w.hwnd, uintptr(unsafe.Pointer(utf(msg))), uintptr(unsafe.Pointer(utf(title))), 0x40)
}
func (w *Window) Confirm(title, msg string) bool {
	result, _, _ := messageBox.Call(w.hwnd, uintptr(unsafe.Pointer(utf(msg))), uintptr(unsafe.Pointer(utf(title))), 0x24)
	return result == 6
}

// Input runs a nested message loop so the edit control supports standard
// paste, IME, and text selection. Tab, Enter, and Escape work from all controls.
func (w *Window) Input(title, label, initial string) (string, bool) {
	var bounds rect
	user.NewProc("GetWindowRect").Call(w.hwnd, uintptr(unsafe.Pointer(&bounds)))
	const width, height = 460, 185
	x, y := (int(bounds.left)+int(bounds.right)-width)/2, (int(bounds.top)+int(bounds.bottom)-height)/2
	instance, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	dlg, _, _ := createWindow.Call(1, uintptr(unsafe.Pointer(utf(className))), uintptr(unsafe.Pointer(utf(title))), 0x80c80000, uintptr(x), uintptr(y), width, height, w.hwnd, 0, instance, 0)
	if dlg == 0 {
		return "", false
	}
	enableWindow.Call(w.hwnd, 0)
	defer func() { enableWindow.Call(w.hwnd, 1); setForeground.Call(w.hwnd) }()
	font, _, _ := getStockObject.Call(17)
	child := func(class, value string, ex, style uintptr, x, y, width, height, id int) uintptr {
		handle, _, _ := createWindow.Call(ex, uintptr(unsafe.Pointer(utf(class))), uintptr(unsafe.Pointer(utf(value))), 0x50000000|style, uintptr(x), uintptr(y), uintptr(width), uintptr(height), dlg, uintptr(id), instance, 0)
		sendMessage.Call(handle, 0x30, font, 0)
		return handle
	}
	child("STATIC", label, 0, 0, 16, 12, 418, 34, 0)
	edit := child("EDIT", initial, 0x200, 0x10080, 16, 48, 418, 27, 3)
	ok := child("BUTTON", "ОК", 0, 0x10001, 230, 96, 96, 30, 1)
	cancel := child("BUTTON", "Отмена", 0, 0x10000, 338, 96, 96, 30, 2)
	if edit == 0 || ok == 0 || cancel == 0 {
		destroyWindow.Call(dlg)
		return "", false
	}
	accepted, done := false, false
	value := ""
	end := func(save bool) {
		if save {
			n, _, _ := user.NewProc("GetWindowTextLengthW").Call(edit)
			buf := make([]uint16, n+1)
			user.NewProc("GetWindowTextW").Call(edit, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
			value = syscall.UTF16ToString(buf)
		}
		accepted, done = save, true
	}
	windows.Store(dlg, handler(func(hwnd uintptr, code uint32, wp, lp uintptr) uintptr {
		switch code {
		case 0x111:
			switch uint16(wp) {
			case 1:
				end(true)
			case 2:
				end(false)
			}
		case wmClose, 2:
			end(false)
		default:
			return defaultProc(hwnd, code, wp, lp)
		}
		return 0
	}))
	defer windows.Delete(dlg)
	showWindow.Call(dlg, 1)
	setFocus.Call(edit)
	sendMessage.Call(edit, 0xb1, 0, ^uintptr(0))
	dialogMessage := user.NewProc("IsDialogMessageW")
	var m msg
	for !done {
		r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			if r == 0 {
				postQuit.Call(m.wparam)
			}
			break
		}
		if m.message == 0x100 {
			switch m.wparam {
			case 13:
				end(m.hwnd != cancel)
				continue
			case 27:
				end(false)
				continue
			}
		}
		if handled, _, _ := dialogMessage.Call(dlg, uintptr(unsafe.Pointer(&m))); handled == 0 {
			translateMessage.Call(uintptr(unsafe.Pointer(&m)))
			dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
	}
	windows.Delete(dlg)
	destroyWindow.Call(dlg)
	return value, accepted
}

type openFileName struct {
	size                   uint32
	owner, instance        uintptr
	filter, customFilter   *uint16
	maxCustom, filterIndex uint32
	file                   *uint16
	maxFile                uint32
	fileTitle              *uint16
	maxTitle               uint32
	initialDir, title      *uint16
	flags                  uint32
	fileOffset, extension  uint16
	defaultExt             *uint16
	customData, hook       uintptr
	template               *uint16
	reserved               uintptr
	reservedNum, flagsEx   uint32
}

func (w *Window) ChooseFile() (string, bool) {
	buf := make([]uint16, 32768)
	filter := utf16.Encode([]rune("Стенограмма ZTMZ (*.pacenote)\x00*.pacenote\x00Все файлы (*.*)\x00*.*\x00\x00"))
	info := openFileName{owner: w.hwnd, filter: &filter[0], filterIndex: 1, file: &buf[0], maxFile: uint32(len(buf)), title: utf("Выберите стенограмму ZTMZ"), flags: 0x1000 | 0x800 | 0x8 | 0x80000}
	info.size = uint32(unsafe.Sizeof(info))
	result, _, _ := syscall.NewLazyDLL("comdlg32.dll").NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&info)))
	if result == 0 {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}
func (w *Window) Copy(text string) error {
	buf, err := syscall.UTF16FromString(text)
	if err != nil {
		return err
	}
	size := uintptr(len(buf) * 2)
	global, _, err := kernel.NewProc("GlobalAlloc").Call(2, size)
	if global == 0 {
		return fmt.Errorf("GlobalAlloc: %w", err)
	}
	defer func() {
		if global != 0 {
			kernel.NewProc("GlobalFree").Call(global)
		}
	}()
	p, _, err := kernel.NewProc("GlobalLock").Call(global)
	if p == 0 {
		return fmt.Errorf("GlobalLock: %w", err)
	}
	kernel.NewProc("RtlMoveMemory").Call(p, uintptr(unsafe.Pointer(&buf[0])), size)
	kernel.NewProc("GlobalUnlock").Call(global)
	if r, _, err := user.NewProc("OpenClipboard").Call(w.hwnd); r == 0 {
		return fmt.Errorf("OpenClipboard: %w", err)
	}
	defer user.NewProc("CloseClipboard").Call()
	if r, _, err := user.NewProc("EmptyClipboard").Call(); r == 0 {
		return fmt.Errorf("EmptyClipboard: %w", err)
	}
	if r, _, err := user.NewProc("SetClipboardData").Call(13, global); r == 0 {
		return fmt.Errorf("SetClipboardData: %w", err)
	}
	global = 0 // The system owns the allocation after SetClipboardData succeeds.
	return nil
}
