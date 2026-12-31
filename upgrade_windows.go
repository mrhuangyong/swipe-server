//go:build windows

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Rename the running executable aside first, install the staged binary,
// then attempt to remove the backup. Roll back if the second rename fails.
func replaceUpgradeExecutable(stage, target string, out io.Writer) error {
	f, err := os.CreateTemp(filepath.Dir(target), ".swipe-previous-*.exe")
	if err != nil {
		return err
	}
	backup := f.Name()
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Remove(backup); err != nil {
		return err
	}
	if err = os.Rename(target, backup); err != nil {
		return fmt.Errorf("无法替换 Windows 程序；请先停止相关 dir-serve 服务后重试（原程序未修改）：%w", err)
	}
	if err = os.Rename(stage, target); err != nil {
		if rollback := os.Rename(backup, target); rollback != nil {
			return fmt.Errorf("更新失败，自动恢复也失败；原程序仍保存在 %s：%v（恢复错误：%v）", backup, err, rollback)
		}
		return fmt.Errorf("更新失败，已恢复原程序：%w", err)
	}
	if err = os.Remove(backup); err != nil {
		fmt.Fprintf(out, "旧程序已保留为 %s，关闭旧进程后可删除。\n", backup)
	}
	return nil
}
