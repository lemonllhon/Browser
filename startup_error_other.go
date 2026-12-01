//go:build !windows

package main

import (
	"fmt"
	"os"
)

func reportPortableStartupError(root string, err error) {
	fmt.Fprintf(os.Stderr, "无法在便携目录 %s 启动 Trace Browser：%v\n", root, err)
}
