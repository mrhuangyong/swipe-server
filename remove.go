package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

// Remove service registrations only. Served files and archived logs are
// deliberately untouched. The per-user boot hook is removed when no entries remain.
func removeServices(args []string) error {
	if len(args) != 1 {
		return errors.New("用法：dir-serve remove <端口> 或 dir-serve remove -a")
	}
	all := args[0] == "-a" || args[0] == "--all"
	port := 0
	if !all {
		var err error
		port, err = strconv.Atoi(args[0])
		if err != nil || port < 1 || port > 65535 {
			return errors.New("无效端口")
		}
	}
	return withBootLock(func(d string) error {
		records, err := readBootRecordsAt(d)
		if err != nil {
			return err
		}
		services, err := activeServices()
		if err != nil {
			return err
		}
		selected := func(p int) bool { return all || p == port }
		failed := map[int]bool{}
		removed := map[int]bool{}
		var errs []error
		for _, s := range services {
			if !selected(s.Port) {
				continue
			}
			if err := stopService(s); err != nil {
				failed[s.Port] = true
				errs = append(errs, err)
				continue
			}
			removed[s.Port] = true
		}
		// If a matching service is still active or was concurrently started,
		// retain its configuration and report rather than silently deleting it.
		live, err := activeServices()
		if err != nil {
			return errors.Join(append(errs, err)...)
		}
		for _, s := range live {
			if selected(s.Port) && !failed[s.Port] {
				failed[s.Port] = true
				errs = append(errs, fmt.Errorf("端口 %d 仍在运行，保留服务配置", s.Port))
				delete(removed, s.Port)
			}
		}
		for _, r := range records {
			if !selected(r.Port) || failed[r.Port] {
				continue
			}
			if err := os.Remove(bootFile(d, r.Port)); err != nil && !os.IsNotExist(err) {
				errs = append(errs, fmt.Errorf("无法删除端口 %d 自启动配置：%w", r.Port, err))
				continue
			}
			removed[r.Port] = true
		}
		remaining, err := readBootRecordsAt(d)
		if err != nil {
			errs = append(errs, err)
		} else if len(remaining) == 0 && (all || len(removed) > 0) {
			if err := removeBootHook(); err != nil {
				errs = append(errs, fmt.Errorf("自启动系统入口清理失败：%w", err))
			}
		}
		if len(removed) == 0 && len(errs) == 0 && !all {
			return fmt.Errorf("端口 %d 没有可删除的 dir-serve 服务", port)
		}
		if len(errs) == 0 {
			fmt.Printf("已停止并删除 %d 个服务；浏览文件和历史日志未修改。\n", len(removed))
		} else {
			fmt.Printf("已处理 %d 个服务，部分操作未完成。\n", len(removed))
		}
		return errors.Join(errs...)
	})
}
