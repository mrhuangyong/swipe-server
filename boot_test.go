package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestBootRecordRoundTrip(t *testing.T) {
	d := t.TempDir()
	r := bootRecord{Port: 19100, Root: filepath.Join(d, "测试目录"), Host: "127.0.0.1", Title: "素材库", Download: true, Hidden: true}
	if e := saveBootAt(d, r); e != nil {
		t.Fatal(e)
	}
	a, e := readBootRecordsAt(d)
	if e != nil || len(a) != 1 || a[0] != r {
		t.Fatalf("%+v %v", a, e)
	}
	if !r.matches(config{root: r.Root, host: r.Host, title: r.Title, download: true, hidden: true}) {
		t.Fatal("saved config differs")
	}
	if r.matches(config{root: r.Root, host: r.Host, title: r.Title, download: false, hidden: true}) {
		t.Fatal("download flag not considered")
	}
	if !strings.Contains(strings.Join(r.args(), " "), "--download --hidden --") {
		t.Fatal(r.args())
	}
}
func TestServiceRows(t *testing.T) {
	ss := []service{{Port: 9000, PID: 123, Root: filepath.Join(t.TempDir(), "素材"), Host: "127.0.0.1", Title: "素材库"}}
	records := []bootRecord{{Port: 9001, Root: filepath.Join(t.TempDir(), "剧本"), Host: "127.0.0.1", Title: "剧本"}, {Port: 9000, Root: ss[0].Root, Host: ss[0].Host, Title: ss[0].Title}}
	rows := serviceRows(ss, records)
	if len(rows) != 3 || rows[1][1] != "running" || rows[1][2] != "on" || rows[2][1] != "stopped" || rows[2][2] != "on" || rows[2][3] != "-" || rows[1][5] != ss[0].Root {
		t.Fatalf("%v", rows)
	}
	var b bytes.Buffer
	renderTable(&b, rows)
	if !strings.Contains(b.String(), "PATH") || !strings.Contains(b.String(), ss[0].Root) {
		t.Fatal(b.String())
	}
	if displayWidth("素材库") != 6 {
		t.Fatal("CJK display width")
	}
}
