//go:build !windows

package main

import (
	"fmt"
	"io"
	"os"
)

// Atomic same-directory rename does not stop running processes.
func replaceUpgradeExecutable(stage, target string, _ io.Writer) error {
	if err := os.Rename(stage, target); err != nil {
		return fmt.Errorf("无法替换程序（原程序保留）：%w", err)
	}
	return nil
}
