package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed web/dist
var webFiles embed.FS

const version = "0.3.0"

var buildVersion = version

const defaultPort = 8080

type service struct {
	Hidden     bool      `json:"hidden,omitempty"`
	ID         string    `json:"id"`
	PID        int       `json:"pid"`
	Port       int       `json:"port"`
	Root       string    `json:"root"`
	Host       string    `json:"host"`
	Started    time.Time `json:"started"`
	Log        string    `json:"log,omitempty"`
	Background bool      `json:"background,omitempty"`
	Ended      time.Time `json:"ended,omitempty"`
	Download   bool      `json:"download"`
	Title      string    `json:"title,omitempty"`
}
type entry struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Dir      bool   `json:"dir"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	MIME     string `json:"mime"`
	Kind     string `json:"kind"`
}
type listing struct {
	DownloadAllowed bool    `json:"downloadAllowed"`
	Title           string  `json:"title"`
	Directory       string  `json:"directory"`
	Name            string  `json:"name"`
	Entries         []entry `json:"entries"`
}
type config struct {
	root, host, id, title                            string
	port                                             int
	explicit, detach, hidden, worker, download, boot bool
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "dir-serve:", err)
		os.Exit(1)
	}
}
func usage() {
	fmt.Print(`dir-serve — local file browser (formerly Swipe)

  dir-serve [目录]            前台运行（默认当前目录）
  dir-serve -d [目录]         后台运行
  dir-serve --boot [目录]     后台运行并设置开机登录启动
  dir-serve boot 9000         给已有服务设置自启动
  dir-serve unboot 9000       取消自启动（不停止）
  dir-serve restore [端口]    启动已保存的自启动服务
  dir-serve -p 9000 [目录]    指定端口
  dir-serve -d --download    后台运行，允许下载（默认关闭）
  dir-serve -d -t "我的素材库"  设置网站名称
  dir-serve ls                查看服务及自启动状态
  dir-serve upgrade           检查并升级到最新版本
  dir-serve update            同 upgrade
  dir-serve stop 9000         停止指定端口
  dir-serve stop --all        停止全部服务（保留自启动）
  dir-serve remove <端口>     停止并删除指定服务及自启动配置
  dir-serve remove -a        停止并删除全部服务及自启动配置
  dir-serve logs 9000         查看指定服务最近日志
  dir-serve logs 9000 -f      实时跟踪日志

选项：-d, --boot, -p PORT, -t TITLE, --download, --host ADDRESS, --hidden, --help, --version
默认监听 0.0.0.0，默认端口 8080；默认端口被占用自动顺延。
仅在可信局域网共享文件；--host 127.0.0.1 限制本机访问。
`)
}
func run(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "ls":
			if len(args) != 1 {
				return errors.New("用法：dir-serve ls")
			}
			return listServices()
		case "stop":
			return stopServices(args[1:])
		case "remove":
			return removeServices(args[1:])
		case "logs":
			return logsCommand(args[1:])
		case "boot":
			return bootCommand(args[1:])
		case "unboot":
			return unbootCommand(args[1:])
		case "restore":
			return restoreCommand(args[1:])
		case "upgrade", "update":
			return upgradeCommand(args[1:])
		case "--version", "-v":
			fmt.Println(buildVersion)
			return nil
		case "--help", "-h", "help":
			usage()
			return nil
		}
	}
	c := config{port: defaultPort, host: "0.0.0.0"}
	f := flag.NewFlagSet("dir-serve", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.IntVar(&c.port, "p", defaultPort, "")
	f.StringVar(&c.host, "host", "0.0.0.0", "")
	f.BoolVar(&c.detach, "d", false, "")
	f.BoolVar(&c.boot, "boot", false, "")
	f.BoolVar(&c.hidden, "hidden", false, "")
	f.BoolVar(&c.download, "download", false, "")
	f.StringVar(&c.title, "t", "", "")
	f.BoolVar(&c.worker, "worker", false, "")
	f.StringVar(&c.id, "id", "", "")
	// flag package stops at first positional; accept flags before or after the directory.
	var opts, positions []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positions = append(positions, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") {
			opts = append(opts, a)
			if a == "-p" || a == "--p" || a == "--host" || a == "--id" || a == "-t" || a == "--t" {
				if i+1 >= len(args) {
					return fmt.Errorf("缺少 %s 参数", a)
				}
				i++
				opts = append(opts, args[i])
			}
		} else {
			positions = append(positions, a)
		}
	}
	if err := f.Parse(opts); err != nil {
		return err
	}
	f.Visit(func(x *flag.Flag) {
		if x.Name == "p" {
			c.explicit = true
		}
	})
	if len(positions) > 1 {
		return errors.New("只支持一个目录")
	}
	if c.host != "localhost" && net.ParseIP(c.host) == nil {
		return errors.New("--host 必须是 IP 地址或 localhost")
	}
	if c.port < 1 || c.port > 65535 {
		return errors.New("端口必须是 1–65535")
	}
	if len(positions) == 1 {
		c.root = positions[0]
	} else {
		c.root = "."
	}
	r, err := filepath.Abs(c.root)
	if err != nil {
		return err
	}
	r, err = filepath.EvalSymlinks(r)
	if err != nil {
		return err
	}
	st, err := os.Stat(r)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return errors.New("指定路径不是目录")
	}
	c.root = r
	if strings.TrimSpace(c.title) == "" {
		c.title = filepath.Base(c.root)
	}
	if c.id != "" {
		if b, err := hex.DecodeString(c.id); err != nil || len(b) != 24 {
			return errors.New("无效服务 ID")
		}
	}
	if c.id == "" {
		b := make([]byte, 24)
		if _, err := rand.Read(b); err != nil {
			return err
		}
		c.id = hex.EncodeToString(b)
	}
	if c.boot {
		c.detach = true
	}
	if c.detach && !c.worker {
		return spawn(c)
	}
	return serve(c)
}
func stateDir() (string, error) {
	d, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	d = filepath.Join(d, "swipe", "services")
	if err = os.MkdirAll(d, 0700); err != nil {
		return "", err
	}
	return d, nil
}
func servicePath(d, id string) string { return filepath.Join(d, id+".json") }
func storeService(s service) error {
	d, err := stateDir()
	if err != nil {
		return err
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(d, ".service-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), servicePath(d, s.ID))
}
func spawn(c config) error {
	d, err := stateDir()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	args := []string{"--worker", "--id", c.id, "--host", c.host}
	if c.explicit {
		args = append(args, "-p", strconv.Itoa(c.port))
	}
	if c.hidden {
		args = append(args, "--hidden")
	}
	if c.download {
		args = append(args, "--download")
	}
	if c.title != "" {
		args = append(args, "-t", c.title)
	}
	args = append(args, "--", c.root)
	lp := filepath.Join(d, c.id+".log")
	lf, err := os.OpenFile(lp, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	defer lf.Close()
	dev, err := os.Open(os.DevNull)
	if err != nil {
		return err
	}
	defer dev.Close()
	cmd := exec.Command(exe, args...)
	cmd.Stdout = lf
	cmd.Stderr = lf
	cmd.Stdin = dev
	detachProcess(cmd)
	if err = cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for i := 0; i < 100; i++ {
		select {
		case e := <-done:
			if e == nil {
				e = errors.New("服务提前退出")
			}
			b, _ := os.ReadFile(lp)
			return fmt.Errorf("%v\n%s", e, strings.TrimSpace(string(b)))
		case <-time.After(100 * time.Millisecond):
		}
		b, e := os.ReadFile(servicePath(d, c.id))
		if e == nil {
			var s service
			if json.Unmarshal(b, &s) == nil && healthy(s) {
				printService(s)
				if c.boot {
					if e := enableBoot(s); e != nil {
						return fmt.Errorf("服务已在端口 %d 运行，但自启动配置失败：%w", s.Port, e)
					}
					fmt.Printf("已设置开机登录启动：%d\n", s.Port)
				}
				return nil
			}
		}
	}
	_ = cmd.Process.Kill()
	return errors.New("后台服务启动超时，日志：" + lp)
}
func occupiedPort(p int) bool {
	hosts := []string{"127.0.0.1", "::1"}
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || strings.HasPrefix(i.Name, "utun") || strings.HasPrefix(i.Name, "awdl") || strings.HasPrefix(i.Name, "llw") {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			ip, _, err := net.ParseCIDR(a.String())
			if err == nil && !ip.IsLinkLocalUnicast() && !(ip.To4() != nil && ip.To4()[0] == 198 && (ip.To4()[1] == 18 || ip.To4()[1] == 19)) {
				hosts = append(hosts, ip.String())
			}
		}
	}
	for _, h := range hosts {
		c, e := net.DialTimeout("tcp", net.JoinHostPort(h, strconv.Itoa(p)), 40*time.Millisecond)
		if e == nil {
			c.Close()
			return true
		}
	}
	return false
}
func listen(c config) (net.Listener, int, *os.File, error) {
	d, e := stateDir()
	if e != nil {
		return nil, 0, nil, e
	}
	network := "tcp4"
	if ip := net.ParseIP(c.host); ip != nil && ip.To4() == nil {
		network = "tcp6"
	}
	records, e := readBootRecords()
	if e != nil {
		return nil, 0, nil, e
	}
	reserved := map[int]bootRecord{}
	for _, r := range records {
		reserved[r.Port] = r
	}
	for p := c.port; p <= 65535 && p < c.port+100; p++ {
		if r, ok := reserved[p]; ok && !r.matches(c) {
			if c.explicit {
				return nil, 0, nil, fmt.Errorf("端口 %d 已保留给自启动服务；请使用 dir-serve restore %d 或先 dir-serve unboot %d", p, p, p)
			}
			continue
		}
		lock, err := tryPortLock(filepath.Join(d, fmt.Sprintf("port-%d.lock", p)))
		if err != nil {
			if c.explicit {
				return nil, 0, nil, fmt.Errorf("端口 %d 已被占用或锁定: %w", p, err)
			}
			continue
		}
		if occupiedPort(p) {
			lock.Close()
			if c.explicit {
				return nil, 0, nil, fmt.Errorf("端口 %d 已被占用", p)
			}
			continue
		}
		l, err := net.Listen(network, net.JoinHostPort(c.host, strconv.Itoa(p)))
		if err == nil {
			return l, p, lock, nil
		}
		lock.Close()
		if c.explicit || !errors.Is(err, sysAddrInUse()) {
			return nil, 0, nil, err
		}
	}
	return nil, 0, nil, errors.New("没有可用端口")
}
func printService(s service) {
	fmt.Printf("dir-serve · %s\n目录: %s\n端口: %d\n", buildVersion, s.Root, s.Port)
	if s.Host == "0.0.0.0" || s.Host == "::" {
		fmt.Println("提示：局域网免密只读访问，请仅共享可信目录。")
	}
	for _, u := range addresses(s) {
		fmt.Println("  " + u)
	}
	if s.Title != "" {
		fmt.Println("网站: " + s.Title)
	}
	if s.Download {
		fmt.Println("下载: 开启")
	} else {
		fmt.Println("下载: 关闭")
	}
	if s.Background {
		fmt.Println("后台运行 · 停止: dir-serve stop " + strconv.Itoa(s.Port))
	} else {
		fmt.Println("Ctrl+C 停止")
	}
}
func addresses(s service) []string {
	p := strconv.Itoa(s.Port)
	if s.Host != "0.0.0.0" && s.Host != "::" && s.Host != "" {
		return []string{"http://" + net.JoinHostPort(s.Host, p) + "/"}
	}
	ipv6 := s.Host == "::"
	loop := "127.0.0.1"
	if ipv6 {
		loop = "::1"
	}
	out := []string{"http://" + net.JoinHostPort(loop, p) + "/"}
	var preferred, secondary []string
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		n := strings.ToLower(i.Name)
		virtual := false
		for _, prefix := range []string{"bridge", "docker", "veth", "vmnet", "vbox", "virbr", "utun", "awdl", "llw", "p2p"} {
			if strings.HasPrefix(n, prefix) {
				virtual = true
				break
			}
		}
		as, _ := i.Addrs()
		for _, a := range as {
			ip, _, e := net.ParseCIDR(a.String())
			if e != nil || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || (ip.To4() == nil) != ipv6 {
				continue
			}
			u := "http://" + net.JoinHostPort(ip.String(), p) + "/"
			if virtual {
				secondary = append(secondary, u)
			} else {
				preferred = append(preferred, u)
			}
		}
	}
	if len(preferred) > 0 {
		return append(out, preferred...)
	}
	return append(out, secondary...)
}
func localURL(s service) string {
	h := s.Host
	if h == "0.0.0.0" || h == "" {
		h = "127.0.0.1"
	} else if h == "::" {
		h = "::1"
	}
	return "http://" + net.JoinHostPort(h, strconv.Itoa(s.Port))
}
func control(s service, action string) bool {
	client := http.Client{Timeout: 800 * time.Millisecond, Transport: &http.Transport{Proxy: nil}}
	method := "GET"
	if action == "stop" {
		method = "POST"
	}
	r, e := http.NewRequest(method, localURL(s)+"/_swipe/"+action, nil)
	if e != nil {
		return false
	}
	r.Header.Set("Authorization", "Bearer "+s.ID)
	resp, e := client.Do(r)
	if e != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusNoContent
}
func healthy(s service) bool { return control(s, "health") }
func activeServices() ([]service, error) {
	d, e := stateDir()
	if e != nil {
		return nil, e
	}
	files, e := os.ReadDir(d)
	if e != nil {
		return nil, e
	}
	out := []service{}
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		p := filepath.Join(d, f.Name())
		b, e := os.ReadFile(p)
		if e != nil {
			continue
		}
		var s service
		if json.Unmarshal(b, &s) != nil || s.ID+".json" != f.Name() {
			continue
		}
		if healthy(s) {
			out = append(out, s)
		} else if time.Since(s.Started) > 3*time.Second {
			archiveService(s)
			_ = os.Remove(p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Port < out[j].Port })
	return out, nil
}
func listServices() error {
	ss, e := activeServices()
	if e != nil {
		return e
	}
	records, e := readBootRecords()
	if e != nil {
		return e
	}
	rows := serviceRows(ss, records)
	if len(rows) == 1 {
		fmt.Println("没有运行或配置自启动的 dir-serve 服务")
		return nil
	}
	renderTable(os.Stdout, rows)
	return nil
}
func stopService(s service) error {
	if !control(s, "stop") && healthy(s) {
		return fmt.Errorf("未能停止端口 %d", s.Port)
	}
	for i := 0; i < 30 && healthy(s); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if healthy(s) {
		return fmt.Errorf("端口 %d 尚未退出", s.Port)
	}
	if d, e := stateDir(); e == nil {
		for i := 0; i < 35; i++ {
			if _, e = os.Stat(servicePath(d, s.ID)); os.IsNotExist(e) {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	fmt.Printf("已停止 %d  %s\n", s.Port, s.Root)
	return nil
}
func stopServices(args []string) error {
	if len(args) != 1 {
		return errors.New("用法：dir-serve stop <端口> 或 dir-serve stop --all")
	}
	ss, e := activeServices()
	if e != nil {
		return e
	}
	all := args[0] == "--all"
	p := 0
	if !all {
		p, e = strconv.Atoi(args[0])
		if e != nil || p < 1 || p > 65535 {
			return errors.New("无效端口")
		}
	}
	n := 0
	for _, s := range ss {
		if all || s.Port == p {
			if e := stopService(s); e != nil {
				return e
			}
			n++
		}
	}
	if n == 0 {
		if all {
			fmt.Println("没有运行中的 dir-serve 服务")
			return nil
		}
		return fmt.Errorf("端口 %d 没有 dir-serve 服务", p)
	}
	return nil
}
func validPath(p string, hidden bool) bool {
	if p == "." || p == "" {
		return true
	}
	if !fs.ValidPath(p) || strings.Contains(p, "\\") || strings.ContainsRune(p, 0) {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if !hidden && strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}
func allowedPath(root *os.Root, p string, hidden bool) bool {
	if !validPath(p, hidden) {
		return false
	}
	if p == "" || p == "." {
		return true
	}
	d, e := os.UserConfigDir()
	if e == nil {
		protected := filepath.Join(d, "swipe")
		actual := filepath.Join(root.Name(), filepath.FromSlash(p))
		if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
			protected = strings.ToLower(protected)
			actual = strings.ToLower(actual)
		}
		rel, e := filepath.Rel(protected, actual)
		if e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return false
		}
	}
	q := ""
	for _, part := range strings.Split(p, "/") {
		if q == "" {
			q = part
		} else {
			q += "/" + part
		}
		info, e := root.Lstat(q)
		if e != nil || info.Mode()&fs.ModeSymlink != 0 {
			return false
		}
	}
	return true
}
func classify(name string) (string, string) {
	ext := strings.ToLower(filepath.Ext(name))
	m := mime.TypeByExtension(ext)
	kind := "other"
	switch ext {
	case ".md", ".markdown", ".mdx":
		kind = "markdown"
		m = "text/markdown; charset=utf-8"
	case ".pdf":
		kind = "pdf"
		m = "application/pdf"
	case ".html", ".htm", ".xhtml":
		kind = "html"
		m = "text/html; charset=utf-8"
	case ".json", ".jsonl", ".xml", ".yaml", ".yml", ".toml", ".ini", ".log", ".csv", ".tsv", ".js", ".ts", ".jsx", ".tsx", ".vue", ".css", ".go", ".py", ".rs", ".sh", ".java", ".c", ".cpp", ".h", ".sql", ".conf", ".txt", ".srt", ".vtt", ".ass", ".bat", ".ps1", ".rb", ".php", ".swift", ".kt", ".dockerfile":
		kind = "text"
		if m == "" {
			m = "text/plain; charset=utf-8"
		}
	case ".mp4", ".m4v", ".mov", ".webm", ".ogv", ".mkv", ".avi":
		kind = "video"
		if m == "" {
			m = "video/" + strings.TrimPrefix(ext, ".")
		}
	case ".mp3", ".wav", ".ogg", ".m4a", ".aac", ".flac", ".opus":
		kind = "audio"
		if m == "" {
			m = "audio/" + strings.TrimPrefix(ext, ".")
		}
	}
	if kind == "other" {
		switch {
		case strings.HasPrefix(m, "image/"):
			kind = "image"
		case strings.HasPrefix(m, "video/"):
			kind = "video"
		case strings.HasPrefix(m, "audio/"):
			kind = "audio"
		case strings.HasPrefix(m, "text/"):
			kind = "text"
		}
	}
	if m == "" {
		m = "application/octet-stream"
	}
	return m, kind
}
func entryFor(p string, i fs.FileInfo) entry {
	m, k := classify(i.Name())
	if i.IsDir() {
		m = ""
		k = "folder"
	}
	return entry{Name: i.Name(), Path: p, Dir: i.IsDir(), Size: i.Size(), Modified: i.ModTime().UnixMilli(), MIME: m, Kind: k}
}
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}
func listHandler(root *os.Root, hidden, download bool, name, title string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query().Get("dir")
		if p == "" {
			p = "."
		}
		if !allowedPath(root, p, hidden) {
			http.Error(w, "无效目录", 400)
			return
		}
		f := root.FS()
		items := []entry{}
		recursive := r.URL.Query().Get("recursive") == "1"
		ds, e := fs.ReadDir(f, p)
		if e != nil {
			http.Error(w, "目录不可访问", 404)
			return
		}
		for _, d := range ds {
			n := d.Name()
			if !hidden && strings.HasPrefix(n, ".") || d.Type()&fs.ModeSymlink != 0 {
				continue
			}
			i, e := d.Info()
			if e != nil || !i.IsDir() && !i.Mode().IsRegular() {
				continue
			}
			q := n
			if p != "." {
				q = p + "/" + n
			}
			if !allowedPath(root, q, hidden) {
				continue
			}
			if !recursive || i.IsDir() {
				items = append(items, entryFor(q, i))
			}
		}
		if recursive {
			e = fs.WalkDir(f, p, func(q string, d fs.DirEntry, e error) error {
				if e != nil {
					return nil
				}
				if q == p {
					return nil
				}
				if !allowedPath(root, q, hidden) {
					if d.IsDir() {
						return fs.SkipDir
					}
					return nil
				}
				if !hidden && strings.HasPrefix(d.Name(), ".") {
					if d.IsDir() {
						return fs.SkipDir
					}
					return nil
				}
				if d.Type()&fs.ModeSymlink != 0 || d.IsDir() {
					return nil
				}
				if len(items) >= 20000 {
					return errors.New("目录文件过多，请关闭包含子目录")
				}
				i, e := d.Info()
				if e == nil && i.Mode().IsRegular() {
					items = append(items, entryFor(q, i))
				}
				return nil
			})
			if e != nil {
				http.Error(w, e.Error(), 422)
				return
			}
		}
		if p == "." {
			p = ""
		}
		writeJSON(w, listing{Directory: p, Name: name, Entries: items, DownloadAllowed: download, Title: title})
	}
}
func fileHandler(root *os.Root, hidden, downloadAllowed bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/file/")
		if !allowedPath(root, p, hidden) || p == "" || p == "." {
			http.Error(w, "禁止访问", 403)
			return
		}
		f, e := root.Open(p)
		if e != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		i, e := f.Stat()
		if e != nil || !i.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		m, k := classify(p)
		if !downloadAllowed && (r.URL.Query().Has("download") || k == "other") {
			http.Error(w, "下载未启用", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", m)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, max-age=0, must-revalidate")
		if r.URL.Query().Get("download") == "1" || k == "other" {
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": i.Name()}))
		}
		if k == "html" || strings.Contains(m, "svg") {
			w.Header().Set("Content-Security-Policy", "sandbox allow-same-origin; default-src 'none'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; font-src 'self' data:; media-src 'self'; base-uri 'none'; form-action 'none'")
		}
		http.ServeContent(w, r, i.Name(), i.ModTime(), f)
	}
}
func serve(c config) error {
	root, e := os.OpenRoot(c.root)
	if e != nil {
		return e
	}
	defer root.Close()
	l, p, portLock, e := listen(c)
	if e != nil {
		return e
	}
	defer l.Close()
	defer portLock.Close()
	d, e := stateDir()
	if e != nil {
		return e
	}
	s := service{ID: c.id, PID: os.Getpid(), Port: p, Root: c.root, Host: c.host, Started: time.Now(), Background: c.worker, Download: c.download, Title: c.title, Hidden: c.hidden, Log: filepath.Join(d, c.id+".log")}
	var writer io.Writer = os.Stderr
	if !c.worker {
		f, e := os.OpenFile(s.Log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if e != nil {
			return e
		}
		defer f.Close()
		writer = io.MultiWriter(os.Stderr, f)
	}
	logger := log.New(writer, "", log.LstdFlags)
	sub, e := fs.Sub(webFiles, "web/dist")
	if e != nil {
		return e
	}
	mux := http.NewServeMux()
	srv := &http.Server{Handler: nil, ReadHeaderTimeout: 8 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1 << 20}
	stop := make(chan struct{}, 1)
	auth := func(r *http.Request) bool {
		return subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+c.id)) == 1
	}
	mux.HandleFunc("/_swipe/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || !auth(r) {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(204)
	})
	mux.HandleFunc("/_swipe/stop", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || !auth(r) {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(204)
		select {
		case stop <- struct{}{}:
		default:
		}
	})
	mux.HandleFunc("/api/list", listHandler(root, c.hidden, c.download, filepath.Base(c.root), c.title))
	mux.HandleFunc("/file/", fileHandler(root, c.hidden, c.download))
	mux.Handle("/", http.FileServer(http.FS(sub)))
	srv.Handler = accessLog(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.Method != "GET" && r.Method != "HEAD" && r.URL.Path != "/_swipe/stop" {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "只读服务", 405)
			return
		}
		mux.ServeHTTP(w, r)
	}), logger)
	if e = storeService(s); e != nil {
		return e
	}
	defer os.Remove(servicePath(d, c.id))
	defer func() { logger.Printf("STOP port=%d", p); archiveService(s) }()
	if !c.worker {
		printService(s)
	}
	logger.Printf("START port=%d host=%s root=%q background=%t", p, c.host, c.root, c.worker)
	signalCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, terminationSignal())
	defer cancel()
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		select {
		case <-signalCtx.Done():
		case <-stop:
		}
		ctx, c := context.WithTimeout(context.Background(), 3*time.Second)
		defer c()
		if e := srv.Shutdown(ctx); e != nil {
			_ = srv.Close()
		}
	}()
	e = srv.Serve(l)
	if errors.Is(e, http.ErrServerClosed) {
		<-shutdownDone
		return nil
	}
	return e
}
