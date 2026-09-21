//go:build windows

package main

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"testing"
	"time"
	"trace-browser/backend"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// Opt in on an interactive desktop after building frontend assets. This uses a
// separate process/profile and the actual React toolbar + protobuf handshake.
func TestWindowSyncToolbarNativePresentation(t *testing.T) {
	if os.Getenv("TRACE_TOOLBAR_VISUAL_CHILD") == "1" {
		runWindowSyncToolbarPresentation(t)
		return
	}
	if os.Getenv("TRACE_TOOLBAR_VISUAL_TEST") != "1" {
		t.Skip("set TRACE_TOOLBAR_VISUAL_TEST=1 on an interactive Windows desktop")
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, "-test.run=^TestWindowSyncToolbarNativePresentation$", "-test.v")
	cmd.Env = append(os.Environ(), "TRACE_TOOLBAR_VISUAL_CHILD=1", "TRACE_TOOLBAR_PROFILE="+t.TempDir())
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("native presentation failed: %v\n%s", err, output)
	}
	t.Log("Actual React toolbar: hidden startup, black/light alpha edges, expand/collapse passed; screenshots in frontend/test-results/window-sync-native")
}

func runWindowSyncToolbarPresentation(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ole := windows.NewLazySystemDLL("ole32.dll")
	ole.NewProc("CoInitializeEx").Call(0, 2)
	defer ole.NewProc("CoUninitialize").Call()
	model := &backend.App{}
	ipc, err := backend.NewWails3ProtoIPC(model, func() context.Context { return context.Background() })
	if err != nil {
		t.Fatal(err)
	}
	defer ipc.Close()
	app := application.New(application.Options{
		Name:              "Trace toolbar presentation test",
		Windows:           application.WindowsOptions{WebviewUserDataPath: os.Getenv("TRACE_TOOLBAR_PROFILE")},
		Assets:            application.AssetOptions{Handler: newSinglePageAssetHandler(assets), Middleware: nativeOptionalScriptMiddleware},
		RawMessageHandler: ipc.RawMessageHandler(),
	})
	adapter := &wails3WindowSyncToolbarAdapter{wailsApp: app, protoIPC: ipc}
	model.SetWindowSyncToolbarAdapter(adapter)
	backdrop := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "toolbar-test-background", Width: 960, Height: 210, X: 70, Y: 90, InitialPosition: application.WindowXY, Frameless: true, Hidden: true, AlwaysOnTop: true,
		HTML: `<html style="background:#080808"><body style="margin:0;height:100vh;background:#080808;color:white">Toolbar backdrop<script>setTimeout(()=>window.chrome.webview.postMessage('wails:runtime:ready'),50)</script></body></html>`,
	})
	results := make(chan error, 1)
	var once sync.Once
	backdrop.OnWindowEvent(events.Windows.WebViewNavigationCompleted, func(*application.WindowEvent) {
		once.Do(func() {
			backdrop.Show()
			go func() {
				defer app.Quit()
				results <- checkWindowSyncToolbarPresentation(adapter, backdrop)
			}()
		})
	})
	if err := app.Run(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-results:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("native presentation did not finish")
	}
}

func checkWindowSyncToolbarPresentation(adapter *wails3WindowSyncToolbarAdapter, backdrop application.Window) error {
	cfg := backend.WindowSyncToolbarConfig{Width: 300, Height: 44, X: 100, Y: 145}
	adapter.resetSize(300, 44)
	if err := adapter.showWithConfig(cfg); err != nil {
		return err
	}
	adapter.mu.Lock()
	bar := adapter.window
	adapter.mu.Unlock()
	deadline := time.Now().Add(10 * time.Second)
	for {
		adapter.mu.Lock()
		ready := adapter.ready
		adapter.mu.Unlock()
		if ready {
			break
		}
		if bar.IsVisible() {
			return fmt.Errorf("toolbar became visible before frontend paint acknowledgement")
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("frontend never acknowledged paint")
		}
		time.Sleep(5 * time.Millisecond)
	}
	backdrop.Show()
	bar.Show()
	application.InvokeSync(func() { toolbarSetWindowPos.Call(uintptr(bar.NativeWindow()), ^uintptr(0), 0, 0, 0, 0, 0x0013) })
	time.Sleep(180 * time.Millisecond)
	backdrop.ExecJS(`document.documentElement.style.background='#080808';document.body.style.background='#080808'`)
	output := "frontend/test-results/window-sync-native"
	if err := os.MkdirAll(output, 0755); err != nil {
		return err
	}
	for _, stage := range []struct {
		name, js string
		width    int
	}{
		{"black-collapsed", "", 300},
		{"black-expanded", `document.querySelector('[aria-label="展开工具"]').click()`, 880},
		{"black-recollapsed", `document.querySelector('[aria-label="收起工具"]').click()`, 300},
		{"light-collapsed", "", 300},
	} {
		if stage.name == "light-collapsed" {
			backdrop.ExecJS(`document.documentElement.style.background='#eeeeee';document.body.style.background='#eeeeee'`)
		}
		if stage.js != "" {
			bar.ExecJS(stage.js)
		}
		time.Sleep(500 * time.Millisecond)
		w, h := bar.Size()
		if w != stage.width || h != 44 {
			return fmt.Errorf("%s wrong size %d,%d", stage.name, w, h)
		}
		image, err := captureWindowSyncToolbar(bar)
		if err != nil {
			return err
		}
		f, err := os.Create(filepath.Join(output, stage.name+".png"))
		if err != nil {
			return err
		}
		err = png.Encode(f, image)
		f.Close()
		if err != nil {
			return err
		}
		bg := uint8(8)
		if stage.name == "light-collapsed" {
			bg = 238
		}
		if p := image.RGBAAt(0, 0); p.R != bg || p.G != bg || p.B != bg {
			return fmt.Errorf("%s: opaque native corner: %v", stage.name, p)
		}
		if bg == 8 {
			// A hard binary region has no intermediate coverage outside the border.
			// Real desktop capture must contain a run of distinct fractional-alpha shades.
			shades := map[uint8]bool{}
			for y := 0; y < image.Bounds().Dy()/2; y++ {
				for x := 0; x < image.Bounds().Dy()/2; x++ {
					p := image.RGBAAt(x, y)
					if p.R > 15 && p.R < 200 {
						shades[p.R] = true
					}
				}
			}
			if len(shades) < 10 {
				return fmt.Errorf("%s: only %d intermediate edge shades; antialiasing was clipped", stage.name, len(shades))
			}
		}
	}
	return nil
}

func captureWindowSyncToolbar(window application.Window) (*image.RGBA, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rect := w32.GetWindowRect(w32.HWND(uintptr(window.NativeWindow())))
	w, h := int(rect.Right-rect.Left), int(rect.Bottom-rect.Top)
	dc, _, _ := toolbarUser32.NewProc("GetDC").Call(0)
	defer toolbarUser32.NewProc("ReleaseDC").Call(0, dc)
	mem, _, _ := toolbarGDI32.NewProc("CreateCompatibleDC").Call(dc)
	defer toolbarGDI32.NewProc("DeleteDC").Call(mem)
	info := w32.BITMAPINFO{}
	info.BmiHeader.BiSize = 40
	info.BmiHeader.BiWidth = int32(w)
	info.BmiHeader.BiHeight = -int32(h)
	info.BmiHeader.BiPlanes = 1
	info.BmiHeader.BiBitCount = 32
	var bits unsafe.Pointer
	bitmap, _, err := toolbarGDI32.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 || bits == nil {
		return nil, fmt.Errorf("create capture bitmap: %w", err)
	}
	defer toolbarDeleteObject.Call(bitmap)
	old, _, _ := toolbarGDI32.NewProc("SelectObject").Call(mem, bitmap)
	ok, _, err := toolbarGDI32.NewProc("BitBlt").Call(mem, 0, 0, uintptr(w), uintptr(h), dc, uintptr(rect.Left), uintptr(rect.Top), 0x00CC0020|0x40000000)
	toolbarGDI32.NewProc("GdiFlush").Call()
	toolbarGDI32.NewProc("SelectObject").Call(mem, old)
	if ok == 0 {
		return nil, fmt.Errorf("capture desktop composition: %w", err)
	}
	pixels := append([]byte{}, unsafe.Slice((*byte)(bits), w*h*4)...)
	for i := 0; i < len(pixels); i += 4 {
		pixels[i], pixels[i+2] = pixels[i+2], pixels[i]
		pixels[i+3] = 255
	}
	return &image.RGBA{Pix: pixels, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}, nil
}
