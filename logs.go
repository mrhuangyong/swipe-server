package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Logs and their history stay in the user config directory, never in served files.
func archiveService(s service) {
	d, e := stateDir()
	if e != nil {
		return
	}
	if s.Ended.IsZero() {
		s.Ended = time.Now()
	}
	b, e := json.Marshal(s)
	if e == nil {
		_ = os.WriteFile(filepath.Join(d, s.ID+".history.json"), b, 0600)
	}
}

func findLog(port int) (service, bool, error) {
	d, e := stateDir()
	if e != nil {
		return service{}, false, e
	}
	files, e := os.ReadDir(d)
	if e != nil {
		return service{}, false, e
	}
	var best service
	active := false
	for _, f := range files {
		n := f.Name()
		if !strings.HasSuffix(n, ".json") {
			continue
		}
		b, e := os.ReadFile(filepath.Join(d, n))
		if e != nil {
			continue
		}
		var s service
		if json.Unmarshal(b, &s) != nil || s.Port != port {
			continue
		}
		id, e := hex.DecodeString(s.ID)
		if e != nil || len(id) != 24 {
			continue
		}
		if n != s.ID+".json" && n != s.ID+".history.json" {
			continue
		}
		s.Log = filepath.Join(d, s.ID+".log")
		if i, e := os.Stat(s.Log); e != nil || !i.Mode().IsRegular() {
			continue
		}
		live := n == s.ID+".json" && healthy(s)
		if best.ID == "" || live && !active || live == active && s.Started.After(best.Started) {
			best = s
			active = live
		}
	}
	if best.ID == "" {
		return best, false, fmt.Errorf("端口 %d 没有可查看的日志", port)
	}
	return best, active, nil
}

func logsCommand(args []string) error {
	follow := false
	lines := 100
	port := 0
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "-f", "--follow":
			follow = true
		case "-n":
			if i+1 == len(args) {
				return errors.New("-n 需要行数")
			}
			i++
			n, e := strconv.Atoi(args[i])
			if e != nil || n < 1 || n > 10000 {
				return errors.New("行数必须是 1–10000")
			}
			lines = n
		default:
			n, e := strconv.Atoi(a)
			if e != nil || n < 1 || n > 65535 || port != 0 {
				return errors.New("用法：dir-serve logs <端口> [-f] [-n 行数]")
			}
			port = n
		}
	}
	if port == 0 {
		ss, e := activeServices()
		if e != nil {
			return e
		}
		if len(ss) != 1 {
			return errors.New("请指定端口：dir-serve logs <端口> [-f]")
		}
		port = ss[0].Port
	}
	s, active, e := findLog(port)
	if e != nil {
		return e
	}
	f, e := os.Open(s.Log)
	if e != nil {
		return e
	}
	defer f.Close()
	if e = tail(f, lines, os.Stdout); e != nil {
		return e
	}
	if !follow || !active {
		return nil
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, terminationSignal())
	defer cancel()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	lastCheck := time.Now()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if _, e = io.Copy(os.Stdout, f); e != nil {
				return e
			}
			if time.Since(lastCheck) > time.Second {
				lastCheck = time.Now()
				if !healthy(s) {
					_, _ = io.Copy(os.Stdout, f)
					return nil
				}
			}
		}
	}
}

func tail(f *os.File, n int, out io.Writer) error {
	end, e := f.Seek(0, io.SeekEnd)
	if e != nil {
		return e
	}
	start := end - 8*1024*1024
	if start < 0 {
		start = 0
	}
	if _, e = f.Seek(start, io.SeekStart); e != nil {
		return e
	}
	b, e := io.ReadAll(io.LimitReader(f, end-start))
	if e != nil {
		return e
	}
	if start > 0 {
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			b = b[i+1:]
		}
	}
	if len(b) == 0 {
		return nil
	}
	b = bytes.TrimSuffix(b, []byte{'\n'})
	parts := bytes.Split(b, []byte{'\n'})
	if len(parts) > n {
		parts = parts[len(parts)-n:]
	}
	_, e = out.Write(append(bytes.Join(parts, []byte{'\n'}), '\n'))
	return e
}

type responseLog struct {
	http.ResponseWriter
	status int
	size   int64
}

func (w *responseLog) WriteHeader(code int) {
	if w.status != 0 {
		return
	}
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}
func (w *responseLog) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	n, e := w.ResponseWriter.Write(b)
	w.size += int64(n)
	return n, e
}
func (w *responseLog) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func accessLog(next http.Handler, logger *log.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_swipe/health" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		rw := &responseLog{ResponseWriter: w}
		next.ServeHTTP(rw, r)
		if rw.status == 0 {
			rw.status = 200
		}
		logger.Printf("HTTP %d %s %q bytes=%d duration=%s client=%q", rw.status, r.Method, r.URL.Path, rw.size, time.Since(start).Round(time.Millisecond), r.RemoteAddr)
	})
}
