package backend

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	windowSyncBoundsPositionTolerance = 6
	windowSyncBoundsSizeTolerance     = 8
	windowSyncBoundsSettleDelay       = 90 * time.Millisecond
)

type windowSyncProfileBoundsTarget struct {
	ProfileId   string
	ProfileName string
	DebugPort   int
	Pid         int
	Master      bool
	Rect        workAreaRect
}

type windowSyncProfileBoundsApplyResult struct {
	Target windowSyncProfileBoundsTarget
	Err    error
}

func (a *App) applyWindowSyncLayoutToState(settings WindowSyncLayoutSettings, state *WindowSyncState) error {
	if state == nil || len(state.Windows) == 0 {
		return fmt.Errorf("窗口同步未启动")
	}
	windows := orderedWindowSyncWindows(state)
	rects := a.calculateWindowSyncLayoutRectsForSettings(settings, windows)
	if len(rects) != len(windows) {
		return fmt.Errorf("无法读取显示器工作区，请等待桌面就绪后重试排布")
	}
	targets := make([]windowSyncProfileBoundsTarget, 0, len(state.Windows))
	failures := make([]string, 0)
	for _, item := range windows {
		rect, ok := rects[item.ProfileId]
		if !ok {
			continue
		}
		target, err := windowSyncProfileBoundsTargetFromCandidate(item, rect)
		if err != nil {
			name := windowSyncProfileDisplayName(item.ProfileName, item.ProfileId)
			failures = append(failures, fmt.Sprintf("%s：%v", name, err))
			continue
		}
		targets = append(targets, target)
	}
	for _, result := range a.applyWindowSyncProfileBoundsBatch(targets) {
		if result.Err == nil {
			continue
		}
		name := windowSyncProfileDisplayName(result.Target.ProfileName, result.Target.ProfileId)
		failures = append(failures, fmt.Sprintf("%s：%v", name, result.Err))
	}

	if strings.EqualFold(strings.TrimSpace(settings.Mode), "stack") {
		_ = a.showWindowSyncProfile(state.MasterProfileId)
	}
	if len(failures) > 0 {
		return fmt.Errorf("部分窗口布局失败：%s", strings.Join(failures, "；"))
	}
	return nil
}

func (a *App) calculateWindowSyncLayoutRectsForSettings(settings WindowSyncLayoutSettings, windows []WindowSyncCandidate) map[string]workAreaRect {
	settings = normalizeWindowSyncLayoutSettings(settings)
	if normalizeWindowSyncLayoutScope(settings.Scope) == windowSyncLayoutScopeAllScreens {
		areas := a.windowSyncAllWorkAreas()
		if len(areas) == 0 {
			return nil
		}
		return calculateWindowSyncLayoutRectsAcrossAreas(settings, windows, areas)
	}
	area := a.windowSyncLayoutWorkArea(settings)
	if area.Width <= 0 || area.Height <= 0 {
		return nil
	}
	return calculateWindowSyncLayoutRects(settings, windows, area)
}

func windowSyncProfileBoundsTargetFromCandidate(item WindowSyncCandidate, rect workAreaRect) (windowSyncProfileBoundsTarget, error) {
	profileId := strings.TrimSpace(item.ProfileId)
	if profileId == "" {
		return windowSyncProfileBoundsTarget{}, fmt.Errorf("profile id is required")
	}
	if !item.Running || !item.DebugReady || item.DebugPort <= 0 {
		return windowSyncProfileBoundsTarget{}, fmt.Errorf("实例未运行或调试端口未就绪")
	}
	return windowSyncProfileBoundsTarget{
		ProfileId:   profileId,
		ProfileName: item.ProfileName,
		DebugPort:   item.DebugPort,
		Pid:         item.Pid,
		Master:      item.Master,
		Rect:        rect,
	}, nil
}

func windowSyncProfileDisplayName(profileName string, profileId string) string {
	name := strings.TrimSpace(profileName)
	if name == "" {
		name = strings.TrimSpace(profileId)
	}
	if name == "" {
		return "未知窗口"
	}
	return name
}

func (a *App) windowSyncLayoutWorkArea(settings WindowSyncLayoutSettings) workAreaRect {
	scope := normalizeWindowSyncLayoutScope(settings.Scope)
	switch scope {
	case windowSyncLayoutScopeAllScreens:
		// Actual all-screen placement is calculated independently per display.
		if areas := a.windowSyncAllWorkAreas(); len(areas) > 0 {
			return areas[0]
		}
		return workAreaRect{}
	case windowSyncLayoutScopeToolbarScreen:
		if area, ok := a.windowSyncToolbarScreenWorkArea(); ok {
			return area
		}
	}
	if scope == windowSyncLayoutScopeAppScreen {
		if area, ok := a.windowSyncToolbarScreenWorkArea(); ok {
			return area
		}
	}
	if area, ok := a.windowSyncAppWindowWorkArea(); ok {
		return area
	}
	if x, y, ok := a.windowSyncAppWindowCenterPoint(); ok {
		return a.windowSyncWorkAreaForLogicalPoint(x, y)
	}
	if area, ok := a.windowSyncActiveBrowserWorkArea(); ok {
		return area
	}
	if x, y, ok := appWindowCenterPoint(); ok {
		return a.windowSyncLogicalRect(workAreaForPoint(x, y))
	}
	if areas := a.windowSyncAllWorkAreas(); len(areas) > 0 {
		return areas[0]
	}
	return workAreaRect{}
}

func (a *App) windowSyncToolbarScreenWorkArea() (workAreaRect, bool) {
	if area, ok := a.windowSyncToolbarWorkArea(); ok {
		return area, true
	}
	if x, y, ok := a.windowSyncToolbarCenterPoint(); ok {
		return a.windowSyncWorkAreaForLogicalPoint(x, y), true
	}
	return workAreaRect{}, false
}

func (a *App) windowSyncToolbarWorkArea() (workAreaRect, bool) {
	toolbar := a.currentWindowSyncToolbarAdapter()
	if toolbar == nil {
		return workAreaRect{}, false
	}
	left, top, width, height, ok := toolbar.WorkArea()
	if !ok || width <= 0 || height <= 0 {
		return workAreaRect{}, false
	}
	return workAreaRect{Left: left, Top: top, Width: width, Height: height}, true
}

func (a *App) windowSyncToolbarCenterPoint() (int, int, bool) {
	toolbar := a.currentWindowSyncToolbarAdapter()
	if toolbar == nil {
		return 0, 0, false
	}
	if positioned, ok := toolbar.(interface {
		CenterPoint() (int, int, bool)
	}); ok {
		return positioned.CenterPoint()
	}
	return 0, 0, false
}

func (a *App) windowSyncAppWindowWorkArea() (workAreaRect, bool) {
	if a == nil || a.ctx == nil {
		return workAreaRect{}, false
	}
	defer func() {
		_ = recover()
	}()
	left, top, width, height, ok := a.appRuntime().GetWindowWorkArea(a.ctx)
	if !ok || width <= 0 || height <= 0 {
		return workAreaRect{}, false
	}
	return workAreaRect{Left: left, Top: top, Width: width, Height: height}, true
}

func (a *App) windowSyncAppWindowCenterPoint() (int, int, bool) {
	if a == nil || a.ctx == nil {
		return 0, 0, false
	}
	defer func() {
		_ = recover()
	}()
	x, y := a.appRuntime().GetWindowPosition(a.ctx)
	width, height := a.appRuntime().GetWindowSize(a.ctx)
	if width <= 0 || height <= 0 {
		return 0, 0, false
	}
	return x + width/2, y + height/2, true
}

func (a *App) windowSyncActiveBrowserWorkArea() (workAreaRect, bool) {
	if a == nil {
		return workAreaRect{}, false
	}
	a.windowSyncMu.Lock()
	state := cloneWindowSyncState(a.windowSyncState)
	a.windowSyncMu.Unlock()
	if state == nil || len(state.Windows) == 0 {
		return workAreaRect{}, false
	}
	for _, window := range orderedWindowSyncWindows(state) {
		if area, ok := workAreaForPID(window.Pid); ok {
			return a.windowSyncLogicalRect(area), true
		}
	}
	return workAreaRect{}, false
}

func (a *App) applyWindowSyncProfileBoundsBatch(targets []windowSyncProfileBoundsTarget) []windowSyncProfileBoundsApplyResult {
	results := make([]windowSyncProfileBoundsApplyResult, len(targets))
	var wg sync.WaitGroup
	for index, target := range targets {
		wg.Add(1)
		go func(index int, target windowSyncProfileBoundsTarget) {
			defer wg.Done()
			results[index] = windowSyncProfileBoundsApplyResult{Target: target, Err: a.applyWindowSyncProfileBounds(target)}
		}(index, target)
	}
	wg.Wait()
	return results
}

func (a *App) applyWindowSyncProfileBounds(target windowSyncProfileBoundsTarget) error {
	// Wails lays out in DIPs. On Windows apply and verify in physical pixels,
	// avoiding Chromium's independently configured device scale factor.
	if nativeWindowSyncBoundsAvailable(target.Pid) {
		physical, ok := a.windowSyncPhysicalRect(target.Rect)
		if !ok {
			return fmt.Errorf("无法读取窗口所在显示器的缩放信息")
		}
		set, read, err := windowSyncNativeBoundsOperations(target.Pid, physical)
		if err != nil {
			return err
		}
		return applyAndVerifyWindowSyncBounds(physical, set, read, windowSyncBoundsSettleDelay)
	}
	windowID, err := a.windowSyncProfileWindowID(target.DebugPort)
	if err != nil {
		return err
	}
	err = applyAndVerifyWindowSyncBounds(target.Rect,
		func() error { return a.setWindowSyncProfileBoundsByCDP(target.DebugPort, windowID, target.Rect) },
		func() (workAreaRect, error) { return a.windowSyncProfileCurrentBounds(target.DebugPort, windowID) }, windowSyncBoundsSettleDelay)
	if err != nil && runtime.GOOS == "linux" && (os.Getenv("WAYLAND_DISPLAY") != "" || strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland")) {
		return fmt.Errorf("%w；Wayland 窗口管理器可能限制自动定位，可在 X11/XWayland 下重试", err)
	}
	return err
}

// A cross-DPI move can trigger an asynchronous resize. Correct it once after
// settling, then report a real failure instead of silently accepting bad bounds.
func applyAndVerifyWindowSyncBounds(expected workAreaRect, set func() error, read func() (workAreaRect, error), settle time.Duration) error {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if err := set(); err != nil {
			lastErr = err
			continue
		}
		stable := 0
		for poll := 0; poll < 6; poll++ {
			time.Sleep(settle)
			current, err := read()
			if err != nil {
				lastErr, stable = err, 0
			} else if windowSyncBoundsWithinTolerance(current, expected) {
				stable++
				if stable >= 2 {
					return nil
				}
			} else {
				stable = 0
				lastErr = fmt.Errorf("窗口位置或尺寸未生效（实际 %d,%d %dx%d，预期 %d,%d %dx%d）", current.Left, current.Top, current.Width, current.Height, expected.Left, expected.Top, expected.Width, expected.Height)
			}
		}
	}
	if lastErr == nil {
		return fmt.Errorf("窗口位置或尺寸尚未稳定")
	}
	return lastErr
}

func (a *App) windowSyncProfileWindowID(debugPort int) (int, error) {
	targetID, err := firstPageTargetID(debugPort)
	if err != nil {
		return 0, err
	}
	windowInfo, err := cdpBrowserCallResult(debugPort, "Browser.getWindowForTarget", map[string]any{"targetId": targetID})
	if err != nil {
		return 0, err
	}
	windowID, ok := numericResult(windowInfo["windowId"])
	if !ok {
		return 0, fmt.Errorf("无法获取浏览器窗口 ID")
	}
	return windowID, nil
}

func (a *App) setWindowSyncProfileBoundsByCDP(debugPort int, windowID int, rect workAreaRect) error {
	return restoreAndSetWindowSyncCDPBounds(func(method string, params map[string]any) (map[string]any, error) {
		return cdpBrowserCallResult(debugPort, method, params)
	}, windowID, rect, func() { time.Sleep(75 * time.Millisecond) })
}

func (a *App) windowSyncProfileCurrentBounds(debugPort int, windowID int) (workAreaRect, error) {
	windowInfo, err := cdpBrowserCallResult(debugPort, "Browser.getWindowBounds", map[string]any{"windowId": windowID})
	if err != nil {
		return workAreaRect{}, err
	}
	bounds, _ := windowInfo["bounds"].(map[string]any)
	if state, _ := bounds["windowState"].(string); state != "normal" {
		return workAreaRect{}, fmt.Errorf("窗口尚未恢复普通状态：%s", state)
	}
	left, leftOK := numericResult(bounds["left"])
	top, topOK := numericResult(bounds["top"])
	width, widthOK := numericResult(bounds["width"])
	height, heightOK := numericResult(bounds["height"])
	if !leftOK || !topOK || !widthOK || !heightOK {
		return workAreaRect{}, fmt.Errorf("无法读取浏览器窗口位置")
	}
	return workAreaRect{Left: left, Top: top, Width: width, Height: height}, nil
}

func windowSyncBoundsPayload(rect workAreaRect) map[string]any {
	return map[string]any{
		"left":   rect.Left,
		"top":    rect.Top,
		"width":  rect.Width,
		"height": rect.Height,
	}
}

func windowSyncBoundsWithinTolerance(current workAreaRect, expected workAreaRect) bool {
	return absInt(current.Left-expected.Left) <= windowSyncBoundsPositionTolerance &&
		absInt(current.Top-expected.Top) <= windowSyncBoundsPositionTolerance &&
		absInt(current.Width-expected.Width) <= windowSyncBoundsSizeTolerance &&
		absInt(current.Height-expected.Height) <= windowSyncBoundsSizeTolerance
}

func calculateWindowSyncLayoutRects(settings WindowSyncLayoutSettings, windows []WindowSyncCandidate, area workAreaRect) map[string]workAreaRect {
	settings = normalizeWindowSyncLayoutSettings(settings)
	rects := make(map[string]workAreaRect, len(windows))
	count := len(windows)
	if count == 0 {
		return rects
	}

	switch strings.ToLower(strings.TrimSpace(settings.Mode)) {
	case "stack":
		offset := 24
		width := maxInt(320, area.Width)
		height := maxInt(240, area.Height)
		for index, item := range windows {
			left := area.Left + index*offset
			top := area.Top + index*offset
			if left+width > area.Left+area.Width {
				left = area.Left
			}
			if top+height > area.Top+area.Height {
				top = area.Top
			}
			rects[item.ProfileId] = workAreaRect{
				Left:   left,
				Top:    top,
				Width:  width,
				Height: height,
			}
		}
	case "custom":
		perRow := maxInt(1, settings.PerRow)
		width := maxInt(320, settings.Width)
		height := maxInt(240, settings.Height)
		for index, item := range windows {
			col := index % perRow
			row := index / perRow
			rects[item.ProfileId] = workAreaRect{
				Left:   area.Left + col*(width+settings.GapX),
				Top:    area.Top + row*(height+settings.GapY),
				Width:  width,
				Height: height,
			}
		}
	default:
		positions := windowSyncGridSlotRects(count, area)
		for index, item := range windows {
			rects[item.ProfileId] = positions[index]
		}
	}
	return constrainWindowSyncRectsToArea(rects, area)
}

func windowSyncGridSlotRects(count int, area workAreaRect) []workAreaRect {
	if count <= 0 {
		return nil
	}
	gapX, gapY := 8, 8
	if count == 5 {
		return windowSyncFivePointSlotRects(area, gapX, gapY)
	}
	cols, rows := windowSyncGridDimensions(count, area)
	width := maxInt(160, (area.Width-gapX*(cols-1))/cols)
	height := maxInt(120, (area.Height-gapY*(rows-1))/rows)
	positions := make([]workAreaRect, 0, count)
	for index := 0; index < count; {
		row := index / cols
		itemsInRow := minInt(cols, count-index)
		rowOffset := (cols - itemsInRow) * (width + gapX) / 2
		for col := 0; col < itemsInRow; col++ {
			positions = append(positions, workAreaRect{
				Left:   area.Left + rowOffset + col*(width+gapX),
				Top:    area.Top + row*(height+gapY),
				Width:  width,
				Height: height,
			})
		}
		index += itemsInRow
	}
	return positions
}

func windowSyncFivePointSlotRects(area workAreaRect, gapX int, gapY int) []workAreaRect {
	cols, rows := 3, 3
	width := maxInt(160, (area.Width-gapX*(cols-1))/cols)
	height := maxInt(120, (area.Height-gapY*(rows-1))/rows)
	coords := [][2]int{
		{0, 0},
		{2, 0},
		{0, 2},
		{2, 2},
		{1, 1},
	}
	positions := make([]workAreaRect, 0, len(coords))
	for _, coord := range coords {
		positions = append(positions, workAreaRect{
			Left:   area.Left + coord[0]*(width+gapX),
			Top:    area.Top + coord[1]*(height+gapY),
			Width:  width,
			Height: height,
		})
	}
	return positions
}

func windowSyncGridDimensions(count int, area workAreaRect) (int, int) {
	if count <= 1 {
		return 1, 1
	}
	if count == 2 {
		if area.Height > area.Width {
			return 1, 2
		}
		return 2, 1
	}
	if count <= 4 {
		return 2, 2
	}
	return bestWindowSyncGrid(count, area)
}

func calculateWindowSyncLayoutRectsAcrossAreas(settings WindowSyncLayoutSettings, windows []WindowSyncCandidate, areas []workAreaRect) map[string]workAreaRect {
	areas = normalizedWindowSyncWorkAreas(areas)
	rects := make(map[string]workAreaRect, len(windows))
	if len(windows) == 0 {
		return rects
	}
	if len(areas) <= 1 {
		area := primaryWorkArea()
		if len(areas) == 1 {
			area = areas[0]
		}
		return calculateWindowSyncLayoutRects(settings, windows, area)
	}
	for areaIndex, group := range splitWindowSyncWindowsAcrossAreas(windows, len(areas)) {
		if len(group) == 0 {
			continue
		}
		groupRects := calculateWindowSyncLayoutRects(settings, group, areas[areaIndex])
		for profileId, rect := range groupRects {
			rects[profileId] = rect
		}
	}
	return rects
}

func normalizedWindowSyncWorkAreas(areas []workAreaRect) []workAreaRect {
	out := make([]workAreaRect, 0, len(areas))
	for _, area := range areas {
		if area.Width <= 0 || area.Height <= 0 {
			continue
		}
		out = append(out, area)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Left != out[j].Left {
			return out[i].Left < out[j].Left
		}
		return out[i].Top < out[j].Top
	})
	return out
}

func splitWindowSyncWindowsAcrossAreas(windows []WindowSyncCandidate, areaCount int) [][]WindowSyncCandidate {
	if areaCount <= 0 {
		return nil
	}
	groups := make([][]WindowSyncCandidate, areaCount)
	if len(windows) == 0 {
		return groups
	}
	for index, item := range windows {
		areaIndex := index * areaCount / len(windows)
		if areaIndex >= areaCount {
			areaIndex = areaCount - 1
		}
		groups[areaIndex] = append(groups[areaIndex], item)
	}
	return groups
}

func constrainWindowSyncRectsToArea(rects map[string]workAreaRect, area workAreaRect) map[string]workAreaRect {
	out := make(map[string]workAreaRect, len(rects))
	for profileId, rect := range rects {
		out[profileId] = constrainWindowSyncRectToArea(rect, area)
	}
	return out
}

func constrainWindowSyncRectToArea(rect workAreaRect, area workAreaRect) workAreaRect {
	if area.Width <= 0 || area.Height <= 0 {
		return rect
	}
	width := minInt(maxInt(1, rect.Width), area.Width)
	height := minInt(maxInt(1, rect.Height), area.Height)
	maxLeft := area.Left + area.Width - width
	maxTop := area.Top + area.Height - height
	left := maxInt(area.Left, minInt(rect.Left, maxLeft))
	top := maxInt(area.Top, minInt(rect.Top, maxTop))
	return workAreaRect{
		Left:   left,
		Top:    top,
		Width:  width,
		Height: height,
	}
}

func bestWindowSyncGrid(count int, area workAreaRect) (int, int) {
	if count <= 1 {
		return 1, 1
	}
	screenRatio := float64(maxInt(1, area.Width)) / float64(maxInt(1, area.Height))
	bestCols, bestRows := count, 1
	bestScore := math.MaxFloat64
	for cols := 1; cols <= count; cols++ {
		rows := int(math.Ceil(float64(count) / float64(cols)))
		cellRatio := (float64(area.Width) / float64(cols)) / (float64(area.Height) / float64(rows))
		score := math.Abs(math.Log(cellRatio))
		if cols < rows && screenRatio >= 1 {
			score += 0.2
		}
		if score < bestScore {
			bestScore = score
			bestCols = cols
			bestRows = rows
		}
	}
	return bestCols, bestRows
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func orderedWindowSyncWindows(state *WindowSyncState) []WindowSyncCandidate {
	if state == nil {
		return nil
	}
	windows := append([]WindowSyncCandidate{}, state.Windows...)
	sort.SliceStable(windows, func(i, j int) bool {
		if windows[i].ProfileId == state.MasterProfileId {
			return true
		}
		if windows[j].ProfileId == state.MasterProfileId {
			return false
		}
		return i < j
	})
	return windows
}

func (a *App) normalizedWindowSyncLayoutSettings(settings WindowSyncLayoutSettings) WindowSyncLayoutSettings {
	return normalizeWindowSyncLayoutSettings(settings)
}

func normalizeWindowSyncLayoutSettings(settings WindowSyncLayoutSettings) WindowSyncLayoutSettings {
	mode := strings.ToLower(strings.TrimSpace(settings.Mode))
	if mode != "grid" && mode != "stack" && mode != "custom" {
		mode = "grid"
	}
	out := WindowSyncLayoutSettings{
		Mode:      mode,
		Scope:     normalizeWindowSyncLayoutScope(settings.Scope),
		Width:     settings.Width,
		Height:    settings.Height,
		GapX:      maxInt(0, settings.GapX),
		GapY:      maxInt(0, settings.GapY),
		PerRow:    settings.PerRow,
		UpdatedAt: settings.UpdatedAt,
	}
	if out.Width <= 0 {
		out.Width = 1500
	}
	if out.Height <= 0 {
		out.Height = 500
	}
	if out.PerRow <= 0 {
		out.PerRow = 2
	}
	return out
}

func normalizeWindowSyncLayoutScope(scope string) string {
	value := strings.ToLower(strings.TrimSpace(scope))
	switch value {
	case windowSyncLayoutScopeToolbarScreen, "current-screen", "toolbar", "current":
		return windowSyncLayoutScopeToolbarScreen
	case windowSyncLayoutScopeAllScreens, "all", "all-screen":
		return windowSyncLayoutScopeAllScreens
	default:
		return windowSyncLayoutScopeAppScreen
	}
}

func defaultWindowSyncLayoutSettings() WindowSyncLayoutSettings {
	return WindowSyncLayoutSettings{
		Mode:   "grid",
		Scope:  windowSyncLayoutScopeAppScreen,
		Width:  1500,
		Height: 500,
		GapX:   10,
		GapY:   10,
		PerRow: 2,
	}
}
