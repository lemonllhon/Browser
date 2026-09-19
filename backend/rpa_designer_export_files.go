package backend

import (
	"bytes"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Export append is a read/merge/replace operation. Serialize writers for the same
// path so concurrent workflow runs do not lose each other's records.
var rpaDesignerExportLocks = struct {
	sync.Mutex
	entries map[string]*rpaDesignerExportLock
}{entries: map[string]*rpaDesignerExportLock{}}

type rpaDesignerExportLock struct {
	mutex sync.Mutex
	users int
}

func rpaDesignerLockExportPath(path string) func() {
	key := filepath.Clean(path)
	if canonicalDir, err := filepath.EvalSymlinks(filepath.Dir(key)); err == nil {
		key = filepath.Join(canonicalDir, filepath.Base(key))
	}
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	rpaDesignerExportLocks.Lock()
	entry := rpaDesignerExportLocks.entries[key]
	if entry == nil {
		entry = &rpaDesignerExportLock{}
		rpaDesignerExportLocks.entries[key] = entry
	}
	entry.users++
	rpaDesignerExportLocks.Unlock()
	entry.mutex.Lock()
	return func() {
		entry.mutex.Unlock()
		rpaDesignerExportLocks.Lock()
		entry.users--
		if entry.users == 0 {
			delete(rpaDesignerExportLocks.entries, key)
		}
		rpaDesignerExportLocks.Unlock()
	}
}

func rpaDesignerWriteExportDataFile(data []byte, filename, contentType, onConflict, targetDir string, config map[string]any) (string, []byte, error) {
	mode := strings.TrimSpace(onConflict)
	if mode != "increment" && mode != "append" {
		path, err := rpaDesignerWriteBase64DownloadFileToDir(base64.StdEncoding.EncodeToString(data), filename, contentType, mode, targetDir)
		return path, data, err
	}
	target, err := rpaDesignerExportFileTarget(filename, contentType, targetDir)
	if err != nil {
		return "", nil, err
	}
	if mode == "increment" {
		path, err := rpaDesignerWriteNumberedExportFile(target, data)
		return path, data, err
	}
	unlock := rpaDesignerLockExportPath(target)
	defer unlock()
	existing, err := os.ReadFile(target)
	exists := err == nil
	if err != nil && !os.IsNotExist(err) {
		return "", nil, fmt.Errorf("读取追加导出文件失败: %w", err)
	}
	merged, err := rpaDesignerMergeExportData(existing, data, exists, contentType, config)
	if err != nil {
		return "", nil, err
	}
	if err := rpaDesignerReplaceExportFile(target, merged); err != nil {
		return "", nil, err
	}
	return target, merged, nil
}

func rpaDesignerExportFileTarget(filename, contentType, targetDir string) (string, error) {
	dir := strings.TrimSpace(targetDir)
	var err error
	if dir == "" {
		dir, err = rpaDesignerDownloadDir()
	} else {
		dir, err = filepath.Abs(dir)
		if err == nil {
			err = os.MkdirAll(dir, 0755)
		}
	}
	if err != nil {
		return "", fmt.Errorf("创建导出目录失败: %w", err)
	}
	filename = rpaDesignerSafeFilename(filename)
	if filename == "" {
		filename = fmt.Sprintf("rpa-export-%d", time.Now().UnixNano())
	}
	if filepath.Ext(filename) == "" {
		filename += rpaDesignerExtensionFromContentType(contentType, ".bin")
	}
	return filepath.Join(dir, filename), nil
}

func rpaDesignerWriteNumberedExportFile(target string, data []byte) (string, error) {
	ext := filepath.Ext(target)
	stem := strings.TrimSuffix(filepath.Base(target), ext)
	number, width := uint64(1), 2
	if dash := strings.LastIndexByte(stem, '-'); dash >= 0 && dash < len(stem)-1 {
		digits := stem[dash+1:]
		if strings.Trim(digits, "0123456789") == "" {
			parsed, err := strconv.ParseUint(digits, 10, 64)
			if err != nil {
				return "", fmt.Errorf("导出文件名中的序号超出范围: %w", err)
			}
			number, width, stem = parsed, max(2, len(digits)), stem[:dash]
		}
	}
	for {
		candidate := filepath.Join(filepath.Dir(target), fmt.Sprintf("%s-%0*d%s", stem, width, number, ext))
		file, err := os.OpenFile(candidate, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if os.IsExist(err) {
			if number == ^uint64(0) {
				return "", fmt.Errorf("导出文件序号已达到上限")
			}
			number++
			continue
		}
		if err != nil {
			return "", fmt.Errorf("创建编号导出文件失败: %w", err)
		}
		_, writeErr := file.Write(data)
		if writeErr == nil {
			writeErr = file.Sync()
		}
		if closeErr := file.Close(); writeErr == nil {
			writeErr = closeErr
		}
		if writeErr != nil {
			_ = os.Remove(candidate)
			return "", fmt.Errorf("写入编号导出文件失败: %w", writeErr)
		}
		return candidate, nil
	}
}

func rpaDesignerMergeExportData(existing, incoming []byte, exists bool, contentType string, config map[string]any) ([]byte, error) {
	switch strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0])) {
	case "application/json":
		newItems, err := rpaDesignerExportJSONItems(incoming)
		if err != nil {
			return nil, fmt.Errorf("追加导出的新内容不是有效 JSON: %w", err)
		}
		if !exists {
			return incoming, nil
		}
		oldItems, err := rpaDesignerExportJSONItems(existing)
		if err != nil {
			return nil, fmt.Errorf("已有导出文件不是有效 JSON，未修改原文件: %w", err)
		}
		return json.MarshalIndent(append(oldItems, newItems...), "", "  ")
	case "text/csv":
		return rpaDesignerMergeExportCSV(existing, incoming, exists, config)
	case "text/plain":
		if !exists || len(existing) == 0 {
			return incoming, nil
		}
		if len(incoming) == 0 {
			return existing, nil
		}
		separator := rpaDesignerDecodeExportTextEscapes(rpaDesignerConfigString(config, "rowSeparator", "\n"))
		if separator == "" {
			separator = "\n"
		}
		merged := append([]byte{}, existing...)
		if !bytes.HasSuffix(existing, []byte(separator)) && !bytes.HasPrefix(incoming, []byte(separator)) {
			merged = append(merged, separator...)
		}
		return append(merged, incoming...), nil
	default:
		return nil, fmt.Errorf("此导出格式不支持持续追加: %s", contentType)
	}
}

func rpaDesignerExportJSONItems(data []byte) ([]json.RawMessage, error) {
	var document json.RawMessage
	if err := json.Unmarshal(data, &document); err != nil {
		return nil, err
	}
	if len(document) > 0 && document[0] == '[' {
		items := []json.RawMessage{}
		if err := json.Unmarshal(document, &items); err != nil {
			return nil, err
		}
		return items, nil
	}
	return []json.RawMessage{document}, nil
}

func rpaDesignerMergeExportCSV(existing, incoming []byte, exists bool, config map[string]any) ([]byte, error) {
	delimiter := ','
	if runes := []rune(rpaDesignerConfigString(config, "csvDelimiter", ",")); len(runes) > 0 && runes[0] != '\r' && runes[0] != '\n' && runes[0] != '"' {
		delimiter = runes[0]
	}
	bom := []byte{0xEF, 0xBB, 0xBF}
	read := func(data []byte) ([][]string, error) {
		reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, bom)))
		reader.Comma = delimiter
		rows, err := reader.ReadAll()
		if err != nil {
			return nil, err
		}
		if len(rows) > 0 {
			seen := map[string]bool{}
			for _, header := range rows[0] {
				if seen[header] {
					return nil, fmt.Errorf("CSV 存在重复列名 %q，无法确定数据对应列", header)
				}
				seen[header] = true
			}
		}
		return rows, nil
	}
	newRows, err := read(incoming)
	if err != nil {
		return nil, fmt.Errorf("追加导出的新内容不是有效 CSV: %w", err)
	}
	if !exists {
		return incoming, nil
	}
	oldRows, err := read(existing)
	if err != nil {
		return nil, fmt.Errorf("已有导出文件不是有效 CSV，未修改原文件: %w", err)
	}
	if len(oldRows) == 0 {
		return incoming, nil
	}
	if len(newRows) == 0 {
		return existing, nil
	}
	headers := append([]string{}, oldRows[0]...)
	positions := map[string]int{}
	for index, header := range headers {
		positions[header] = index
	}
	for _, header := range newRows[0] {
		if _, ok := positions[header]; !ok {
			positions[header] = len(headers)
			headers = append(headers, header)
		}
	}
	var buffer bytes.Buffer
	if bytes.HasPrefix(existing, bom) {
		buffer.Write(bom)
	}
	writer := csv.NewWriter(&buffer)
	writer.Comma = delimiter
	if err := writer.Write(headers); err != nil {
		return nil, err
	}
	for _, source := range [][][]string{oldRows, newRows} {
		for _, sourceRow := range source[1:] {
			row := make([]string, len(headers))
			for index, value := range sourceRow {
				row[positions[source[0][index]]] = value
			}
			if err := writer.Write(row); err != nil {
				return nil, err
			}
		}
	}
	writer.Flush()
	return buffer.Bytes(), writer.Error()
}

func rpaDesignerReplaceExportFile(target string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(target), ".rpa-export-*")
	if err != nil {
		return fmt.Errorf("创建追加导出临时文件失败: %w", err)
	}
	temporary := file.Name()
	defer os.Remove(temporary)
	mode := os.FileMode(0644)
	if info, err := os.Stat(target); err == nil {
		mode = info.Mode().Perm()
	}
	if err = file.Chmod(mode); err == nil {
		_, err = file.Write(data)
	}
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("写入追加导出临时文件失败: %w", err)
	}
	// Go uses MoveFileEx(REPLACE_EXISTING) on Windows. Never delete the old
	// destination first: any replacement failure must leave its bytes intact.
	if err := os.Rename(temporary, target); err != nil {
		return fmt.Errorf("替换追加导出文件失败，原文件已保留: %w", err)
	}
	return nil
}
