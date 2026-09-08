package backend

import (
	"strings"
	"testing"
)

func TestRpaDesignerCurrentRowClickTargetRequiresLoopState(t *testing.T) {
	runCtx := &rpaDesignerRunContext{Variables: map[string]interface{}{}}
	if _, _, err := rpaDesignerCurrentRowClickTarget(runCtx, map[string]any{}); err == nil {
		t.Fatal("无循环状态时应报错")
	} else if !strings.Contains(err.Error(), "循环") {
		t.Fatalf("错误应说明需要循环上下文，实际=%v", err)
	}
}

func TestRpaDesignerCurrentRowClickTargetRequiresElementSelector(t *testing.T) {
	runCtx := &rpaDesignerRunContext{Variables: map[string]interface{}{
		"__lastLoopId": "loop-1",
		"__loops": map[string]interface{}{
			"loop-1": map[string]interface{}{"index": 1, "current": "plain text"},
		},
	}}
	if _, _, err := rpaDesignerCurrentRowClickTarget(runCtx, map[string]any{}); err == nil {
		t.Fatal("当前行没有元素选择器时应报错")
	} else if !strings.Contains(err.Error(), "loop-1") {
		t.Fatalf("错误应包含循环 ID，实际=%v", err)
	}
}

func TestRpaDesignerCurrentRowClickTargetOverridesSelectorAndMode(t *testing.T) {
	runCtx := &rpaDesignerRunContext{Variables: map[string]interface{}{
		"__lastLoopId": "loop-1",
		"__loops": map[string]interface{}{
			"loop-1": map[string]interface{}{
				"index": 2,
				"current": map[string]interface{}{
					"selector": "ul.list > li:nth-of-type(3) a.title",
					"text":     "第三个商品",
				},
			},
		},
	}}
	config := map[string]any{"clickMode": "current-row", "selector": "should-be-overridden", "openInNewTab": true}
	info, rowConfig, err := rpaDesignerCurrentRowClickTarget(runCtx, config)
	if err != nil {
		t.Fatalf("解析当前行目标失败: %v", err)
	}
	if info["loopId"] != "loop-1" || info["text"] != "第三个商品" {
		t.Fatalf("循环信息不完整: %#v", info)
	}
	if rowConfig["clickMode"] != "single" {
		t.Fatalf("点击模式应改写为 single，实际=%v", rowConfig["clickMode"])
	}
	if rowConfig["selector"] != "ul.list > li:nth-of-type(3) a.title" {
		t.Fatalf("选择器应来自当前行元素，实际=%v", rowConfig["selector"])
	}
	if rowConfig["findBy"] != "cssSelector" {
		t.Fatalf("findBy 应默认 cssSelector，实际=%v", rowConfig["findBy"])
	}
	if rowConfig["openInNewTab"] != true {
		t.Fatal("其余配置应保留")
	}
}
