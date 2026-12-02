//go:build !windows

package main

import (
	"fmt"
	"os"
)

func reportPortableStartupError(root string, err error) {
	reportStartupError(fmt.Sprintf("无法在便携目录 %s 启动 Trace Browser：%v", root, err))
}

func reportStartupError(message string) {
	fmt.Fprintln(os.Stderr, message)
}
