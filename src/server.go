package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

type status struct {
	PAC, Proxy, Count, Wild int
	Started                 int64
	Warning, Failure        string
}

type rules struct {
	mu      sync.Mutex
	dir     string
	active  config
	script  []byte
	started time.Time
}

func (r *rules) apply(c config) {
	r.active, r.script, r.started = c, c.pac(), time.Now()
}

// Keep the old listener and rules until the entire new configuration is usable.
func (r *rules) restart(old net.Listener) (net.Listener, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	path := filepath.Join(r.dir, configName)
	src, err := os.ReadFile(path)
	if err != nil {
		return old, err
	}
	c, err := parseConfig(src)
	if err != nil {
		return old, err
	}
	next := old
	if old == nil || c.PACPort != r.active.PACPort {
		next, err = listen(c.PACPort)
		if err != nil {
			return old, fmt.Errorf("无法监听 %s，请检查端口是否被占用。%w", localAddr(c.PACPort), err)
		}
	}
	if err = syncURL(path, src, c); err != nil {
		if next != old {
			next.Close()
		}
		return old, fmt.Errorf("无法更新配置中的地址。%w", err)
	}
	r.apply(c)
	return next, nil
}

// Reload on demand, keeping the last valid rules throughout an incomplete edit.
func (r *rules) reload() string {
	c, err := readConfig(filepath.Join(r.dir, configName))
	if err != nil {
		return "继续使用上次有效配置。" + err.Error()
	}
	if c.PACPort != r.active.PACPort {
		return fmt.Sprintf("新端口 %d 尚未生效。请重启服务，再更新 Windows 脚本地址。", c.PACPort)
	}
	if c.ProxyPort != r.active.ProxyPort || !slices.Equal(c.Domains, r.active.Domains) {
		r.active, r.script = c, c.pac()
	}
	if c.URL != pacURL(c.PACPort) {
		return "配置中的 pac_url 已过期。重启服务可修正，当前地址见上方。"
	}
	return ""
}
func (r *rules) current() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reload()
	return r.script
}
func (r *rules) snapshot() status {
	r.mu.Lock()
	defer r.mu.Unlock()
	warning := r.reload()
	c := r.active
	s := status{PAC: c.PACPort, Proxy: c.ProxyPort, Count: len(c.Domains), Started: r.started.Unix(), Warning: warning}
	for _, d := range c.Domains {
		if d[0] == '*' {
			s.Wild++
		}
	}
	return s
}
