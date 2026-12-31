package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// A saved boot entry contains configuration only, never a PID or authentication token.
type bootRecord struct {
	Port     int    `json:"port"`
	Root     string `json:"root"`
	Host     string `json:"host"`
	Title    string `json:"title"`
	Download bool   `json:"download"`
	Hidden   bool   `json:"hidden"`
}

func bootDir() (string, error) {
	d, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(d, "swipe", "boot"), nil
}
func bootFile(d string, p int) string { return filepath.Join(d, strconv.Itoa(p)+".json") }
func readBootRecords() ([]bootRecord, error) {
	d, e := bootDir()
	if e != nil {
		return nil, e
	}
	return readBootRecordsAt(d)
}
func readBootRecordsAt(d string) ([]bootRecord, error) {
	files, e := os.ReadDir(d)
	if os.IsNotExist(e) {
		return []bootRecord{}, nil
	}
	if e != nil {
		return nil, e
	}
	out := []bootRecord{}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		p, e := strconv.Atoi(strings.TrimSuffix(f.Name(), ".json"))
		if e != nil || p < 1 || p > 65535 {
			continue
		}
		b, e := os.ReadFile(filepath.Join(d, f.Name()))
		if e != nil {
			return nil, e
		}
		var r bootRecord
		if e = json.Unmarshal(b, &r); e != nil || r.Port != p || !filepath.IsAbs(r.Root) || r.Host == "" {
			return nil, fmt.Errorf("无效自启动配置：%s", f.Name())
		}
		if r.Title == "" {
			r.Title = filepath.Base(r.Root)
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Port < out[j].Port })
	return out, nil
}
func writeAtomic(path string, b []byte, mode os.FileMode) error {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".swipe-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if e = f.Chmod(mode); e != nil {
		f.Close()
		return e
	}
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func saveBootAt(d string, r bootRecord) error {
	b, e := json.MarshalIndent(r, "", "  ")
	if e != nil {
		return e
	}
	return writeAtomic(bootFile(d, r.Port), b, 0600)
}
func withBootLock(fn func(string) error) error {
	d, e := bootDir()
	if e != nil {
		return e
	}
	if e = os.MkdirAll(d, 0700); e != nil {
		return e
	}
	var lock *os.File
	for i := 0; i < 30; i++ {
		lock, e = tryPortLock(filepath.Join(d, "config.lock"))
		if e == nil {
			defer lock.Close()
			return fn(d)
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("无法锁定自启动配置：%w", e)
}
func recordFromService(s service) bootRecord {
	t := s.Title
	if t == "" {
		t = filepath.Base(s.Root)
	}
	return bootRecord{Port: s.Port, Root: s.Root, Host: s.Host, Title: t, Download: s.Download, Hidden: s.Hidden}
}
func (r bootRecord) matches(c config) bool {
	return r.Root == c.root && r.Host == c.host && r.Title == c.title && r.Download == c.download && r.Hidden == c.hidden
}
func (r bootRecord) service() service {
	return service{Port: r.Port, Root: r.Root, Host: r.Host, Title: r.Title, Download: r.Download, Hidden: r.Hidden, Background: true}
}
func (r bootRecord) args() []string {
	a := []string{"-d", "-p", strconv.Itoa(r.Port), "--host", r.Host, "-t", r.Title}
	if r.Download {
		a = append(a, "--download")
	}
	if r.Hidden {
		a = append(a, "--hidden")
	}
	return append(a, "--", r.Root)
}
func enableBoot(s service) error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	if strings.ContainsAny(exe, "\r\n\x00") {
		return errors.New("不支持含换行符的可执行文件路径")
	}
	return withBootLock(func(d string) error {
		r := recordFromService(s)
		path := bootFile(d, r.Port)
		previous, oldErr := os.ReadFile(path)
		if oldErr != nil && !os.IsNotExist(oldErr) {
			return oldErr
		}
		if e := saveBootAt(d, r); e != nil {
			return e
		}
		if e := installBootHook(exe); e != nil {
			if oldErr == nil {
				_ = writeAtomic(path, previous, 0600)
			} else {
				_ = os.Remove(path)
			}
			return fmt.Errorf("系统自启动注册失败：%w", e)
		}
		return nil
	})
}
func parseBootPort(args []string, command string) (int, error) {
	if len(args) != 1 {
		return 0, fmt.Errorf("用法：dir-serve %s <端口>", command)
	}
	p, e := strconv.Atoi(args[0])
	if e != nil || p < 1 || p > 65535 {
		return 0, errors.New("无效端口")
	}
	return p, nil
}
func bootCommand(args []string) error {
	p, e := parseBootPort(args, "boot")
	if e != nil {
		return e
	}
	ss, e := activeServices()
	if e != nil {
		return e
	}
	for _, s := range ss {
		if s.Port == p {
			if e = enableBoot(s); e != nil {
				return e
			}
			fmt.Printf("已设置开机登录启动：%d  %s\n", p, s.Root)
			return nil
		}
	}
	return fmt.Errorf("端口 %d 没有运行中的 dir-serve 服务；已保存的服务可用 dir-serve restore %d 启动", p, p)
}
func unbootCommand(args []string) error {
	p, e := parseBootPort(args, "unboot")
	if e != nil {
		return e
	}
	return withBootLock(func(d string) error {
		if e := os.Remove(bootFile(d, p)); e != nil {
			if os.IsNotExist(e) {
				return fmt.Errorf("端口 %d 未配置自启动", p)
			}
			return e
		}
		records, e := readBootRecordsAt(d)
		if e != nil {
			return e
		}
		if len(records) == 0 {
			if e = removeBootHook(); e != nil {
				return fmt.Errorf("自启动配置已取消，但系统入口清理失败：%w", e)
			}
		}
		fmt.Printf("已取消 %d 自启动（当前运行不受影响）\n", p)
		return nil
	})
}
func restoreCommand(args []string) error {
	p := 0
	var e error
	if len(args) > 0 {
		p, e = parseBootPort(args, "restore")
		if e != nil {
			return e
		}
	}
	records, e := readBootRecords()
	if e != nil {
		return e
	}
	var errs []error
	found := false
	for _, r := range records {
		if p != 0 && r.Port != p {
			continue
		}
		found = true
		ss, e := activeServices()
		if e != nil {
			return e
		}
		live := false
		for _, s := range ss {
			if s.Port == r.Port {
				live = true
				actual := recordFromService(s)
				if actual != r {
					errs = append(errs, fmt.Errorf("端口 %d 正被另一项 dir-serve 配置占用", r.Port))
				} else {
					fmt.Printf("%d 已运行，跳过\n", r.Port)
				}
				break
			}
		}
		if live {
			continue
		}
		if e = run(r.args()); e != nil {
			errs = append(errs, fmt.Errorf("恢复端口 %d：%w", r.Port, e))
		}
	}
	if !found && p != 0 {
		return fmt.Errorf("端口 %d 无自启动配置", p)
	}
	if !found {
		fmt.Println("没有配置自启动的 dir-serve 服务")
	}
	return errors.Join(errs...)
}

// Full paths are retained. Approximate terminal display widths for CJK and emoji.
func displayWidth(s string) int {
	n := 0
	for _, r := range s {
		if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || r == 0x200d {
			continue
		}
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) || (r >= 0xff01 && r <= 0xff60) || (r >= 0x1f300 && r <= 0x1faff) || (r >= 0x3000 && r <= 0x303f) {
			n += 2
		} else {
			n++
		}
	}
	return n
}
func cleanCell(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}
func renderTable(w io.Writer, rows [][]string) {
	if len(rows) == 0 {
		return
	}
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, v := range row {
			v = cleanCell(v)
			if n := displayWidth(v); n > widths[i] {
				widths[i] = n
			}
		}
	}
	for _, row := range rows {
		for i, v := range row {
			v = cleanCell(v)
			fmt.Fprint(w, v)
			if i < len(row)-1 {
				fmt.Fprint(w, strings.Repeat(" ", widths[i]-displayWidth(v)+2))
			}
		}
		fmt.Fprintln(w)
	}
}
func preferredURL(s service) string {
	urls := addresses(s)
	if len(urls) > 1 {
		return urls[1]
	}
	if len(urls) > 0 {
		return urls[0]
	}
	return "-"
}
func serviceRows(ss []service, records []bootRecord) [][]string {
	byPort := map[int]service{}
	for _, s := range ss {
		byPort[s.Port] = s
	}
	booted := map[int]bootRecord{}
	for _, r := range records {
		booted[r.Port] = r
		if _, ok := byPort[r.Port]; !ok {
			byPort[r.Port] = r.service()
		}
	}
	ports := []int{}
	for p := range byPort {
		ports = append(ports, p)
	}
	sort.Ints(ports)
	rows := [][]string{{"PORT", "STATUS", "BOOT", "PID", "TITLE", "PATH", "URL"}}
	for _, p := range ports {
		s := byPort[p]
		status, pid, boot := "stopped", "-", "off"
		if s.PID > 0 {
			status = "running"
			pid = strconv.Itoa(s.PID)
		}
		if _, ok := booted[p]; ok {
			boot = "on"
		}
		title := s.Title
		if title == "" {
			title = filepath.Base(s.Root)
		}
		rows = append(rows, []string{strconv.Itoa(p), status, boot, pid, title, s.Root, preferredURL(s)})
	}
	return rows
}
