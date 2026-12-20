package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const valid = `{"pac_port":18799,"proxy_port":7899,"domains":[" EXAMPLE.com. ","example.com","a.b"]}`

func TestConfig(t *testing.T) {
	c, err := parseConfig([]byte("\xef\xbb\xbf" + valid))
	if err != nil || strings.Join(c.Domains, ",") != "example.com,a.b" {
		t.Fatalf("normalization: %+v %v", c, err)
	}
	for _, bad := range []string{
		"", "null", "[]", valid + "{}",
		strings.Replace(valid, "18799", "7899", 1),
		strings.Replace(valid, "18799", "0", 1),
		strings.Replace(valid, "7899", "65536", 1),
		strings.Replace(valid, "7899", `"7899"`, 1),
		strings.Replace(valid, "domains", "domain", 1),
		`{"pac_port":1,"proxy_port":2,"domains":null}`,
		`{"pac_port":1,"proxy_port":2}`,
	} {
		if _, err := parseConfig([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	for _, d := range []string{"", ".a", "a..b", "-abc", "x-.com", "*.com", "*", "**.x.com", "*.x.*.org", "a.*.com", "*example.org", "x:80", "https://x", strings.Repeat("x", 64), strings.Repeat("a.", 127) + "b"} {
		if _, err := parseConfig([]byte(strings.Replace(valid, "a.b", d, 1))); err == nil {
			t.Errorf("accepted domain %q", d)
		}
	}
}

func TestReload(t *testing.T) {
	dir := t.TempDir()
	save := func(s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, configName), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	firstConfig := strings.Replace(valid, "{", `{"pac_url":"http://127.0.0.1:18799/translate.pac",`, 1)
	save(firstConfig)
	c, err := parseConfig([]byte(firstConfig))
	if err != nil {
		t.Fatal(err)
	}
	r := &rules{dir: dir}
	r.apply(c)
	req := func(method, path string, status int) string {
		t.Helper()
		wire := bytes.NewBufferString(method + " " + path + " HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n")
		r.reply(wire)
		res, err := http.ReadResponse(bufio.NewReader(wire), &http.Request{Method: method})
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != status {
			t.Fatalf("got %d for %s %s", res.StatusCode, method, path)
		}
		if status == 200 && (res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("Content-Type") != "application/x-ns-proxy-autoconfig") {
			t.Fatal(res.Header)
		}
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	if a := r.snapshot(); a.Warning != "" || a.Count != 2 {
		t.Fatal(a)
	}
	first := req("GET", pacPath, 200)
	if !strings.Contains(first, "PROXY 127.0.0.1:7899") {
		t.Fatal(first)
	}
	if req("HEAD", pacPath, 200) != "" {
		t.Fatal("HEAD body")
	}
	req("GET", "/proxy_domains.json", 404)
	req("POST", pacPath, 405)
	for _, bad := range []string{"{", strings.Replace(valid, "18799", "19999", 1)} {
		save(bad)
		if req("GET", pacPath, 200) != first || r.snapshot().Warning == "" {
			t.Fatal("lost fallback")
		}
	}
	save(`{"pac_url":"http://127.0.0.1:18799/translate.pac","pac_port":18799,"proxy_port":8080,"domains":[]}`)
	next := req(http.MethodGet, pacPath, 200)
	if !strings.Contains(next, "var domains = [];") || !strings.Contains(next, "PROXY 127.0.0.1:8080") || r.snapshot().Warning != "" || r.snapshot().Count != 0 {
		t.Fatal(next, r.snapshot())
	}
}

func TestURLandConcurrentEdit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, configName)
	src := []byte("\xef\xbb\xbf{\r\n  " + valid[1:])
	c, err := parseConfig(src)
	if err != nil {
		t.Fatal(err)
	}
	save := func(data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	save(src)
	if err = syncURL(path, src, c); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(string(src), "{", "{\r\n  \"pac_url\": \"http://127.0.0.1:18799/translate.pac\",", 1)
	if string(got) != want {
		t.Fatalf("got %s", got)
	}
	newSrc := strings.Replace(want, `"pac_port":18799`, `"pac_port":18888`, 1)
	updated, err := withURL([]byte(newSrc), pacURL(18888))
	if err != nil || string(updated) != strings.ReplaceAll(want, "18799", "18888") {
		t.Fatal(err, string(updated))
	}
	if err = syncURL(path, src, c); err == nil {
		t.Fatal("overwrote a newer edit")
	}
	got, _ = os.ReadFile(path)
	if string(got) != want {
		t.Fatal("unexpected rewrite")
	}
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Fatal(files)
	}
}

func TestPortChange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, configName)
	freePort := func() int {
		ln, err := listen(0)
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		return ln.Addr().(*net.TCPAddr).Port
	}
	save := func(port int) {
		t.Helper()
		data := fmt.Sprintf(`{"pac_port":%d,"proxy_port":7899,"domains":["*.Example.com.","*.example.com","example.com"]}`, port)
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	first := freePort()
	save(first)
	r := rules{dir: dir}
	ln, err := r.restart(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if a := r.snapshot(); a.Wild != 1 || a.Count != 2 || a.Warning != "" {
		t.Fatal(a)
	}
	occupied, err := listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	save(occupied.Addr().(*net.TCPAddr).Port)
	if kept, err := r.restart(ln); err == nil || kept != ln || r.snapshot().PAC != first {
		t.Fatal("replaced live port on failure")
	}
	nextPort := freePort()
	save(nextPort)
	next, err := r.restart(ln)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if a := r.snapshot(); a.PAC != nextPort || a.Warning != "" {
		t.Fatal(a)
	}
}
