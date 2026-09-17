//go:build windows
// +build windows

package backend

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var (
	user32                       = syscall.NewLazyDLL("user32.dll")
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procEnumDisplayMonitors      = user32.NewProc("EnumDisplayMonitors")
	procGetCurrentProcessId      = kernel32.NewProc("GetCurrentProcessId")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procGetWindowRect            = user32.NewProc("GetWindowRect")
	procMonitorFromPoint         = user32.NewProc("MonitorFromPoint")
	procGetMonitorInfoW          = user32.NewProc("GetMonitorInfoW")
	procSetWindowPos             = user32.NewProc("SetWindowPos")
	procShowWindow               = user32.NewProc("ShowWindow")
	procGetClassNameW            = user32.NewProc("GetClassNameW")
	procGetWindow                = user32.NewProc("GetWindow")
	procIsIconic                 = user32.NewProc("IsIconic")
	procIsZoomed                 = user32.NewProc("IsZoomed")
	procSetThreadDPIAwareness    = user32.NewProc("SetThreadDpiAwarenessContext")
	procSystemParametersInfoW    = user32.NewProc("SystemParametersInfoW")
)

const (
	hwndTopmost             = ^uintptr(0)
	hwndNotopmost           = ^uintptr(1)
	swpShowWindow           = 0x0040
	swpNoZOrder             = 0x0004
	spiGetWorkArea          = 0x0030
	monitorDefaultToNearest = 0x00000002
	swRestore               = 9
)

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type winPoint struct {
	X int32
	Y int32
}

type winMonitorInfo struct {
	CbSize    uint32
	RcMonitor winRect
	RcWork    winRect
	DwFlags   uint32
}

func appWindowCenterPoint() (int, int, bool) {
	pidRet, _, _ := procGetCurrentProcessId.Call()
	if pidRet == 0 {
		return 0, 0, false
	}
	currentPID := uint32(pidRet)
	var rect winRect
	found := false
	cb := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		visible, _, _ := procIsWindowVisible.Call(hwnd)
		if visible == 0 {
			return 1
		}
		var windowPID uint32
		procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&windowPID)))
		if windowPID != currentPID {
			return 1
		}
		ret, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect)))
		if ret == 0 || rect.Right <= rect.Left || rect.Bottom <= rect.Top {
			return 1
		}
		found = true
		return 0
	})
	procEnumWindows.Call(cb, 0)
	if !found {
		return 0, 0, false
	}
	return int(rect.Left + (rect.Right-rect.Left)/2), int(rect.Top + (rect.Bottom-rect.Top)/2), true
}

func primaryWorkArea() workAreaRect {
	rect := winRect{}
	ret, _, _ := procSystemParametersInfoW.Call(
		uintptr(spiGetWorkArea),
		0,
		uintptr(unsafe.Pointer(&rect)),
		0,
	)
	if ret == 0 || rect.Right <= rect.Left || rect.Bottom <= rect.Top {
		return workAreaRect{Left: 0, Top: 0, Width: 1280, Height: 800}
	}
	return workAreaRect{
		Left:   int(rect.Left),
		Top:    int(rect.Top),
		Width:  int(rect.Right - rect.Left),
		Height: int(rect.Bottom - rect.Top),
	}
}

func workAreaForPoint(x int, y int) workAreaRect {
	info := winMonitorInfo{CbSize: uint32(unsafe.Sizeof(winMonitorInfo{}))}
	point := winPoint{X: int32(x), Y: int32(y)}
	monitor, _, _ := procMonitorFromPoint.Call(
		uintptr(*(*uint64)(unsafe.Pointer(&point))),
		uintptr(monitorDefaultToNearest),
	)
	if monitor == 0 {
		return primaryWorkArea()
	}
	ret, _, _ := procGetMonitorInfoW.Call(
		monitor,
		uintptr(unsafe.Pointer(&info)),
	)
	if ret == 0 || info.RcWork.Right <= info.RcWork.Left || info.RcWork.Bottom <= info.RcWork.Top {
		return primaryWorkArea()
	}
	return workAreaRect{
		Left:   int(info.RcWork.Left),
		Top:    int(info.RcWork.Top),
		Width:  int(info.RcWork.Right - info.RcWork.Left),
		Height: int(info.RcWork.Bottom - info.RcWork.Top),
	}
}

func allWorkAreasUnion() workAreaRect {
	areas := allWorkAreas()
	if len(areas) == 0 {
		return primaryWorkArea()
	}
	left := areas[0].Left
	top := areas[0].Top
	right := areas[0].Left + areas[0].Width
	bottom := areas[0].Top + areas[0].Height
	for _, area := range areas[1:] {
		left = minInt(left, area.Left)
		top = minInt(top, area.Top)
		right = maxInt(right, area.Left+area.Width)
		bottom = maxInt(bottom, area.Top+area.Height)
	}
	return workAreaRect{
		Left:   left,
		Top:    top,
		Width:  maxInt(1, right-left),
		Height: maxInt(1, bottom-top),
	}
}

func allWorkAreas() []workAreaRect {
	areas := make([]workAreaRect, 0, 2)
	cb := syscall.NewCallback(func(monitor uintptr, hdc uintptr, rect uintptr, lparam uintptr) uintptr {
		info := winMonitorInfo{CbSize: uint32(unsafe.Sizeof(winMonitorInfo{}))}
		ret, _, _ := procGetMonitorInfoW.Call(
			monitor,
			uintptr(unsafe.Pointer(&info)),
		)
		if ret == 0 || info.RcWork.Right <= info.RcWork.Left || info.RcWork.Bottom <= info.RcWork.Top {
			return 1
		}
		areas = append(areas, workAreaRect{
			Left:   int(info.RcWork.Left),
			Top:    int(info.RcWork.Top),
			Width:  int(info.RcWork.Right - info.RcWork.Left),
			Height: int(info.RcWork.Bottom - info.RcWork.Top),
		})
		return 1
	})
	procEnumDisplayMonitors.Call(0, 0, cb, 0)
	if len(areas) == 0 {
		return []workAreaRect{primaryWorkArea()}
	}
	return areas
}

func workAreaForPID(pid int) (workAreaRect, bool) {
	if pid <= 0 {
		return workAreaRect{}, false
	}
	best := workAreaRect{}
	bestArea := 0
	cb := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		visible, _, _ := procIsWindowVisible.Call(hwnd)
		if visible == 0 {
			return 1
		}
		var windowPID uint32
		procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&windowPID)))
		if int(windowPID) != pid {
			return 1
		}
		var rect winRect
		ret, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect)))
		if ret == 0 || rect.Right <= rect.Left || rect.Bottom <= rect.Top {
			return 1
		}
		width := int(rect.Right - rect.Left)
		height := int(rect.Bottom - rect.Top)
		area := width * height
		if area > bestArea {
			bestArea = area
			best = workAreaRect{
				Left:   int(rect.Left),
				Top:    int(rect.Top),
				Width:  width,
				Height: height,
			}
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	if bestArea <= 0 {
		return workAreaRect{}, false
	}
	return workAreaForRect(best), true
}

func workAreaForRect(rect workAreaRect) workAreaRect {
	areas := allWorkAreas()
	if len(areas) == 0 {
		return workAreaForPoint(rect.Left+rect.Width/2, rect.Top+rect.Height/2)
	}
	best := areas[0]
	bestOverlap := -1
	for _, area := range areas {
		overlap := rectIntersectionArea(rect, area)
		if overlap > bestOverlap {
			bestOverlap = overlap
			best = area
		}
	}
	if bestOverlap > 0 {
		return best
	}
	return workAreaForPoint(rect.Left+rect.Width/2, rect.Top+rect.Height/2)
}

func rectIntersectionArea(a workAreaRect, b workAreaRect) int {
	left := maxInt(a.Left, b.Left)
	top := maxInt(a.Top, b.Top)
	right := minInt(a.Left+a.Width, b.Left+b.Width)
	bottom := minInt(a.Top+a.Height, b.Top+b.Height)
	if right <= left || bottom <= top {
		return 0
	}
	return (right - left) * (bottom - top)
}

func setBrowserWindowsTopmostByPID(pid int, left int, top int, width int, height int) error {
	if pid <= 0 {
		return nil
	}
	cb := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		visible, _, _ := procIsWindowVisible.Call(hwnd)
		if visible == 0 {
			return 1
		}
		var windowPID uint32
		procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&windowPID)))
		if int(windowPID) == pid {
			procSetWindowPos.Call(
				hwnd,
				hwndTopmost,
				uintptr(left),
				uintptr(top),
				uintptr(width),
				uintptr(height),
				uintptr(swpShowWindow),
			)
			procSetWindowPos.Call(
				hwnd,
				hwndNotopmost,
				uintptr(left),
				uintptr(top),
				uintptr(width),
				uintptr(height),
				uintptr(swpShowWindow),
			)
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	return nil
}

func windowSyncNativeBoundsOperations(pid int, expected workAreaRect) (func() error, func() (workAreaRect, error), error) {
	defer physicalDesktopCoordinates()()
	hwnd, err := browserWindowHandleByPID(pid)
	if err != nil {
		return nil, nil, err
	}
	// Keep one handle through movement and verification, even if another
	// window of the same browser becomes larger after this one is resized.
	return func() error {
			return setBrowserWindowBounds(hwnd, expected)
		}, func() (workAreaRect, error) {
			return browserWindowBounds(hwnd)
		}, nil
}

func setBrowserWindowBounds(hwnd uintptr, expected workAreaRect) error {
	defer physicalDesktopCoordinates()()
	minimised, _, _ := procIsIconic.Call(hwnd)
	maximised, _, _ := procIsZoomed.Call(hwnd)
	if minimised != 0 || maximised != 0 {
		procShowWindow.Call(hwnd, uintptr(swRestore))
	}
	ret, _, callErr := procSetWindowPos.Call(hwnd, 0, uintptr(expected.Left), uintptr(expected.Top), uintptr(expected.Width), uintptr(expected.Height), uintptr(swpShowWindow|swpNoZOrder|0x0010))
	if ret == 0 {
		return fmt.Errorf("设置浏览器窗口位置失败: %v", callErr)
	}
	return nil
}

func nativeWindowSyncBoundsAvailable(pid int) bool { return pid > 0 }

func browserWindowBounds(hwnd uintptr) (workAreaRect, error) {
	defer physicalDesktopCoordinates()()
	var rect winRect
	ret, _, callErr := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect)))
	if ret == 0 {
		return workAreaRect{}, fmt.Errorf("读取浏览器窗口位置失败: %v", callErr)
	}
	return workAreaRect{int(rect.Left), int(rect.Top), int(rect.Right - rect.Left), int(rect.Bottom - rect.Top)}, nil
}

type browserWindowSearch struct {
	pid      int
	best     uintptr
	bestArea int64
}

var browserWindowSearches sync.Map
var browserWindowSearchSequence atomic.Uintptr

// Allocate the callback once: Go's Windows callback slots cannot be reclaimed.
var browserWindowSearchCallback = syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
	value, ok := browserWindowSearches.Load(lparam)
	if !ok {
		return 0
	}
	search := value.(*browserWindowSearch)
	visible, _, _ := procIsWindowVisible.Call(hwnd)
	if visible == 0 {
		return 1
	}
	var windowPID uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&windowPID)))
	if int(windowPID) != search.pid {
		return 1
	}
	owner, _, _ := procGetWindow.Call(hwnd, 4) // GW_OWNER
	var class [256]uint16
	procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&class[0])), uintptr(len(class)))
	if owner != 0 || syscall.UTF16ToString(class[:]) != "Chrome_WidgetWin_1" {
		return 1
	}
	var rect winRect
	ret, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect)))
	area := int64(rect.Right-rect.Left) * int64(rect.Bottom-rect.Top)
	if ret != 0 && area > search.bestArea {
		search.best, search.bestArea = hwnd, area
	}
	return 1
})

// Only the browser's main top-level window is eligible, not tooltips, owned
// dialogs or other windows hosted by the same browser process.
func browserWindowHandleByPID(pid int) (uintptr, error) {
	if pid <= 0 {
		return 0, fmt.Errorf("浏览器进程 ID 不可用")
	}
	search := browserWindowSearch{pid: pid, bestArea: -1}
	key := browserWindowSearchSequence.Add(1)
	browserWindowSearches.Store(key, &search)
	defer browserWindowSearches.Delete(key)
	procEnumWindows.Call(browserWindowSearchCallback, key)
	if search.best == 0 {
		return 0, fmt.Errorf("未找到进程 %d 的浏览器主窗口", pid)
	}
	return search.best, nil
}

func physicalDesktopCoordinates() func() {
	runtime.LockOSThread()
	var previous uintptr
	if procSetThreadDPIAwareness.Find() == nil {
		previous, _, _ = procSetThreadDPIAwareness.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2
	}
	return func() {
		if previous != 0 {
			procSetThreadDPIAwareness.Call(previous)
		}
		runtime.UnlockOSThread()
	}
}
