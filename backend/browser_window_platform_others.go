//go:build !windows
// +build !windows

package backend

import "fmt"

func primaryWorkArea() workAreaRect {
	return workAreaRect{Left: 0, Top: 0, Width: 1280, Height: 800}
}

func appWindowCenterPoint() (int, int, bool) {
	return 0, 0, false
}

func workAreaForPoint(x int, y int) workAreaRect {
	return primaryWorkArea()
}

func allWorkAreasUnion() workAreaRect {
	return primaryWorkArea()
}

func allWorkAreas() []workAreaRect {
	return []workAreaRect{primaryWorkArea()}
}

func workAreaForPID(pid int) (workAreaRect, bool) {
	return workAreaRect{}, false
}

func setBrowserWindowsTopmostByPID(pid int, left int, top int, width int, height int) error {
	return nil
}

func nativeWindowSyncBoundsAvailable(pid int) bool { return false }

func windowSyncNativeBoundsOperations(pid int, expected workAreaRect) (func() error, func() (workAreaRect, error), error) {
	return nil, nil, fmt.Errorf("当前平台不支持原生窗口坐标查询")
}
