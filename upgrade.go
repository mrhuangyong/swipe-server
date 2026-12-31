package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Production builds target the official repo; integration tests override
// these endpoints at build time in a separate test executable.
var upgradeReleaseAPI = "https://api.github.com/repos/mrhuangyong/swipe-server/releases/latest"
var upgradeReleaseBase = "https://github.com/mrhuangyong/swipe-server/releases/download"

const maxUpgradePackage = 128 << 20
const maxUpgradeMetadata = 1 << 20

var releaseVersionPattern = regexp.MustCompile("^v?([0-9]+)\\.([0-9]+)\\.([0-9]+)(?:-build\\.[0-9]+)?$")

func releaseVersion(tag string) ([3]int, error) {
	var result [3]int
	matches := releaseVersionPattern.FindStringSubmatch(tag)
	if matches == nil {
		return result, fmt.Errorf("不支持的版本号 %q", tag)
	}
	for i := range result {
		n, err := strconv.Atoi(matches[i+1])
		if err != nil {
			return result, err
		}
		result[i] = n
	}
	return result, nil
}

func compareReleaseVersions(a, b [3]int) int {
	for i := range a {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	return 0
}

func upgradeCommand(args []string) error {
	if len(args) != 0 {
		return errors.New("用法：dir-serve upgrade 或 dir-serve update")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	client := &http.Client{
		Timeout: 2 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("下载重定向次数过多")
			}
			if via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
				return errors.New("拒绝非 HTTPS 下载重定向")
			}
			return nil
		},
	}
	return upgradeExecutable(context.Background(), client, exe, buildVersion, os.Stdout)
}

func upgradeRequest(ctx context.Context, client *http.Client, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "dir-serve/"+buildVersion)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("下载失败：HTTP %d (%s)", resp.StatusCode, url)
	}
	return resp.Body, nil
}

func upgradeRead(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	body, err := upgradeRequest(ctx, client, url)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	b, err := io.ReadAll(io.LimitReader(body, maxUpgradeMetadata+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxUpgradeMetadata {
		return nil, errors.New("发行版元数据过大")
	}
	return b, nil
}

func upgradeChecksum(manifest []byte, asset string) (string, error) {
	var expected string
	for _, line := range strings.Split(string(manifest), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || strings.TrimPrefix(fields[1], "*") != asset {
			continue
		}
		b, err := hex.DecodeString(fields[0])
		if err != nil || len(b) != sha256.Size || expected != "" {
			return "", fmt.Errorf("无效或重复的 SHA-256 校验值：%s", asset)
		}
		expected = strings.ToLower(fields[0])
	}
	if expected == "" {
		return "", fmt.Errorf("缺少 SHA-256 校验值：%s", asset)
	}
	return expected, nil
}

func upgradeDownload(ctx context.Context, client *http.Client, url, archive, expected string) error {
	body, err := upgradeRequest(ctx, client, url)
	if err != nil {
		return err
	}
	defer body.Close()
	out, err := os.OpenFile(archive, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(out, h), io.LimitReader(body, maxUpgradePackage+1))
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if n == 0 || n > maxUpgradePackage {
		return errors.New("发行包大小无效")
	}
	if hex.EncodeToString(h.Sum(nil)) != expected {
		return errors.New("SHA-256 校验失败，原程序未修改")
	}
	return nil
}

// Extract only the executable, never arbitrary archive paths or symlinks.
func upgradeExtract(archive, exeName string, dst io.Writer, isZip bool) error {
	found := false
	copyEntry := func(r io.Reader, size int64) error {
		if found || size <= 0 || size > maxUpgradePackage {
			return errors.New("发行包可执行文件重复或大小无效")
		}
		found = true
		n, err := io.Copy(dst, io.LimitReader(r, maxUpgradePackage+1))
		if err != nil {
			return err
		}
		if n != size {
			return errors.New("发行包可执行文件不完整")
		}
		return nil
	}
	if isZip {
		z, err := zip.OpenReader(archive)
		if err != nil {
			return err
		}
		defer z.Close()
		for _, f := range z.File {
			if f.Name != exeName {
				continue
			}
			if !f.Mode().IsRegular() || f.UncompressedSize64 > maxUpgradePackage {
				return errors.New("无效的 ZIP 可执行文件")
			}
			r, err := f.Open()
			if err != nil {
				return err
			}
			err = copyEntry(r, int64(f.UncompressedSize64))
			r.Close()
			if err != nil {
				return err
			}
		}
	} else {
		f, err := os.Open(archive)
		if err != nil {
			return err
		}
		defer f.Close()
		g, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		defer g.Close()
		t := tar.NewReader(g)
		for {
			h, err := t.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return err
			}
			if h.Name != exeName {
				continue
			}
			if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeRegA {
				return errors.New("无效的 TAR 可执行文件")
			}
			if err = copyEntry(t, h.Size); err != nil {
				return err
			}
		}
	}
	if !found {
		return errors.New("发行包中未找到 dir-serve 可执行文件")
	}
	return nil
}

func upgradeExecutable(ctx context.Context, client *http.Client, target, current string, out io.Writer) error {
	target, alias := pairedUpgradePaths(target)
	fmt.Fprintf(out, "当前版本：v%s，正在检查 GitHub 最新版本...\n", current)
	raw, err := upgradeRead(ctx, client, upgradeReleaseAPI)
	if err != nil {
		return fmt.Errorf("检查更新失败：%w", err)
	}
	var release struct {
		Tag        string "json:\"tag_name\""
		Draft      bool   "json:\"draft\""
		Prerelease bool   "json:\"prerelease\""
	}
	if err = json.Unmarshal(raw, &release); err != nil {
		return err
	}
	if release.Draft || release.Prerelease || !strings.HasPrefix(release.Tag, "v") {
		return errors.New("GitHub 未返回有效的稳定发行版")
	}
	remote, err := releaseVersion(release.Tag)
	if err != nil {
		return err
	}
	local, err := releaseVersion(current)
	if err != nil {
		return err
	}
	switch compareReleaseVersions(local, remote) {
	case 0:
		fmt.Fprintf(out, "已是最新版本（%s）。\n", release.Tag)
		return nil
	case 1:
		fmt.Fprintf(out, "本机版本比已发布的 %s 更新，无需降级。\n", release.Tag)
		return nil
	}
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		return errors.New("仅支持 x64 和 ARM64 自更新")
	}
	isZip := runtime.GOOS == "windows"
	exeName, ext := "swipe", ".tar.gz"
	if isZip {
		exeName, ext = "swipe.exe", ".zip"
	}
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && !isZip {
		return errors.New("当前系统不支持自更新")
	}
	// Serialize updates per executable, not per shared service registry.
	dir := filepath.Dir(target)
	lock, err := tryPortLock(filepath.Join(dir, "."+filepath.Base(target)+".upgrade.lock"))
	if err != nil {
		return fmt.Errorf("无法取得更新锁（检查安装目录权限或其他更新进程）：%w", err)
	}
	defer lock.Close()
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("当前可执行文件不是普通文件")
	}
	diskVersion, err := exec.CommandContext(ctx, target, "--version").Output()
	if err != nil {
		return fmt.Errorf("无法检查磁盘上的当前程序：%w", err)
	}
	disk, err := releaseVersion(strings.TrimSpace(string(diskVersion)))
	if err != nil {
		return err
	}
	if compareReleaseVersions(disk, remote) >= 0 {
		fmt.Fprintln(out, "磁盘上的程序已是最新版本或更新版本。")
		return nil
	}
	asset := "swipe-" + runtime.GOOS + "-" + runtime.GOARCH + ext
	base := strings.TrimRight(upgradeReleaseBase, "/") + "/" + release.Tag + "/"
	fmt.Fprintf(out, "发现 %s，正在下载 %s...\n", release.Tag, asset)
	manifest, err := upgradeRead(ctx, client, base+"SHA256SUMS")
	if err != nil {
		return err
	}
	expected, err := upgradeChecksum(manifest, asset)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "swipe-upgrade-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	archive := filepath.Join(tmp, asset)
	if err = upgradeDownload(ctx, client, base+asset, archive, expected); err != nil {
		return err
	}
	fmt.Fprintln(out, "SHA-256 校验通过。")
	pattern := ".swipe-upgrade-*"
	if isZip {
		pattern += ".exe"
	}
	stage, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return err
	}
	defer os.Remove(stage.Name())
	extractErr := upgradeExtract(archive, exeName, stage, isZip)
	closeErr := stage.Close()
	if extractErr != nil {
		return extractErr
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Chmod(stage.Name(), info.Mode().Perm()); err != nil {
		return err
	}
	checkCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	ver, err := exec.CommandContext(checkCtx, stage.Name(), "--version").Output()
	if err != nil {
		return fmt.Errorf("新程序无法运行，原程序未修改：%w", err)
	}
	installed, err := releaseVersion(strings.TrimSpace(string(ver)))
	if err != nil || compareReleaseVersions(installed, remote) != 0 {
		return errors.New("发行包实际版本与 GitHub tag 不一致，原程序未修改")
	}
	aliasStage := ""
	if alias != "" {
		aliasStage, err = prepareUpgradeAlias(stage.Name(), alias)
		if err != nil {
			return fmt.Errorf("无法准备兼容命令更新，原程序未修改：%w", err)
		}
		defer os.Remove(aliasStage)
	}
	if err = replaceUpgradeExecutable(stage.Name(), target, out); err != nil {
		return err
	}
	if aliasStage != "" {
		if err = replaceUpgradeExecutable(aliasStage, alias, out); err != nil {
			return fmt.Errorf("dir-serve 已更新，但旧 swipe 别名更新失败；请重跑安装器：%w", err)
		}
	}
	fmt.Fprintf(out, "升级成功：v%s → %s\n", current, release.Tag)
	fmt.Fprintln(out, "已运行的服务不会自动重启；重新启动相应服务后使用新版。")
	return nil
}
