package backend

import (
	"trace-browser/backend/internal/platform"
	"fmt"
	"strings"
)

// RpaDesignerExportDirectoryChoose 选择 export-data 节点的本地导出文件夹。
func (a *App) RpaDesignerExportDirectoryChoose() (map[string]interface{}, error) {
	if a.ctx == nil {
		return nil, fmt.Errorf("应用上下文未初始化")
	}
	path, err := a.appRuntime().OpenDirectoryDialog(a.ctx, platform.OpenDialogOptions{
		Title:                "选择导出数据文件夹",
		CanCreateDirectories: true,
	})
	if err != nil {
		return nil, fmt.Errorf("打开目录选择器失败: %w", err)
	}
	return map[string]interface{}{
		"cancelled": strings.TrimSpace(path) == "",
		"path":      path,
	}, nil
}
