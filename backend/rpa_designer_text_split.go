package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

func rpaDesignerRunTextSplit(ctx context.Context, config map[string]any, runCtx *rpaDesignerRunContext) (map[string]interface{}, error) {
	config = cloneAnyMap(config)
	if rpaDesignerConfigString(config, "inputSource", "text") == "variable" {
		name := strings.TrimSpace(rpaDesignerConfigString(config, "inputVariableName", ""))
		path := name
		if !strings.HasPrefix(path, "variables.") && !strings.HasPrefix(path, "last.") {
			path = "variables." + path
		}
		value, ok := rpaDesignerLookupRunValue(path, runCtx)
		if name == "" || !ok {
			return nil, fmt.Errorf("文本拆分找不到输入变量：%s", name)
		}
		config["text"] = value
	}
	items, err := rpaDesignerSplitText(ctx, config)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(rpaDesignerConfigString(config, "variableName", "splitResult"))
	if !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`).MatchString(name) || strings.HasPrefix(name, "__") {
		return nil, fmt.Errorf("拆分结果变量名须以字母或下划线开头，仅包含字母、数字、下划线，且不能以 __ 开头")
	}
	return map[string]interface{}{"ok": true, "mode": rpaDesignerConfigString(config, "mode", "characters"), "items": items, "value": items, "count": len(items), "variableName": name, "variable:" + name: items}, nil
}

// Preview and execution share this implementation, including the RE2 regex dialect.
func rpaDesignerSplitText(ctx context.Context, config map[string]any) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var source string
	switch value := config["text"].(type) {
	case nil:
	case string:
		source = value
	case float64, int, int64, json.Number:
		source = fmt.Sprint(value)
	default:
		return nil, fmt.Errorf("文本拆分输入必须是文本或数字，不能是数组或对象")
	}
	if len(source) > 1024*1024 {
		return nil, fmt.Errorf("文本拆分输入不能超过 1 MB")
	}
	maxItems := rpaDesignerConfigInt(config, "maxItems", 10000)
	if maxItems < 1 || maxItems > 10000 {
		return nil, fmt.Errorf("最大结果数量须在 1 到 10000 之间")
	}
	mode := rpaDesignerConfigString(config, "mode", "characters")
	items := []string{}
	appendItem := func(item string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if rpaDesignerConfigBool(config, "trimItems", false) {
			item = strings.TrimSpace(item)
		}
		if item == "" && rpaDesignerConfigBool(config, "omitEmpty", true) {
			return nil
		}
		if len(items) >= maxItems {
			return fmt.Errorf("拆分结果超过最大数量 %d，请调整拆分规则或提高最大结果数量", maxItems)
		}
		items = append(items, item)
		return nil
	}
	var raw []string
	switch mode {
	case "characters", "fixed-length":
		size := 1
		if mode == "fixed-length" {
			size = rpaDesignerConfigInt(config, "chunkSize", 1)
			if size < 1 || size > 10000 {
				return nil, fmt.Errorf("每组字符数须在 1 到 10000 之间")
			}
		}
		start, count := 0, 0
		for offset, ch := range source {
			count++
			end := offset + utf8.RuneLen(ch)
			if count == size || end == len(source) {
				if err := appendItem(source[start:end]); err != nil {
					return nil, err
				}
				start, count = end, 0
			}
		}
	case "delimiter":
		separator := ","
		if value, exists := config["separator"]; exists {
			separator = stringFromAny(value)
		}
		if separator == "" {
			return nil, fmt.Errorf("分隔符不能为空；逐字符拆分请使用“逐字符”模式")
		}
		raw = strings.Split(source, separator)
	case "lines":
		raw = strings.Split(strings.ReplaceAll(strings.ReplaceAll(source, "\r\n", "\n"), "\r", "\n"), "\n")
	case "whitespace":
		raw = strings.Fields(source)
	case "regex-split", "regex-match":
		pattern := stringFromAny(config["pattern"])
		if pattern == "" {
			return nil, fmt.Errorf("正则表达式不能为空")
		}
		flags := rpaDesignerConfigString(config, "regexFlags", "")
		for _, flag := range flags {
			if !strings.ContainsRune("ims", flag) {
				return nil, fmt.Errorf("正则标记仅支持 i、m、s；提取模式默认提取全部匹配")
			}
		}
		if flags != "" {
			pattern = "(?" + flags + ")" + pattern
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return nil, fmt.Errorf("正则表达式无效（RE2，不支持前后查找和反向引用）：%w", err)
		}
		if mode == "regex-split" {
			raw = re.Split(source, -1)
		} else {
			group := rpaDesignerConfigInt(config, "captureGroup", 0)
			if group < 0 || group > re.NumSubexp() {
				return nil, fmt.Errorf("捕获组索引须在 0 到 %d 之间，0 表示完整匹配", re.NumSubexp())
			}
			for _, match := range re.FindAllStringSubmatch(source, -1) {
				raw = append(raw, match[group])
			}
		}
	default:
		return nil, fmt.Errorf("不支持的文本拆分模式：%s", mode)
	}
	for _, item := range raw {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := appendItem(item); err != nil {
			return nil, err
		}
	}
	return items, ctx.Err()
}
