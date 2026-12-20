package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

const (
	configName = "proxy_domains.json"
	pacPath    = "/translate.pac"
)

type config struct {
	URL       string   `json:"pac_url"`
	PACPort   int      `json:"pac_port"`
	ProxyPort int      `json:"proxy_port"`
	Domains   []string `json:"domains"`
}

func localAddr(port int) string { return fmt.Sprintf("127.0.0.1:%d", port) }
func pacURL(port int) string    { return "http://" + localAddr(port) + pacPath }

var label = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

func readConfig(path string) (config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return config{}, err
	}
	return parseConfig(data)
}

func parseConfig(data []byte) (config, error) {
	var c config
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return config{}, fmt.Errorf("请检查 JSON 格式及字段类型，%w", err)
	}
	if dec.Decode(new(any)) != io.EOF {
		return config{}, errors.New("JSON 对象后有多余内容")
	}
	if c.PACPort < 1 || c.PACPort > 65535 {
		return config{}, errors.New("pac_port 必须是 1 到 65535 之间的整数")
	}
	if c.ProxyPort < 1 || c.ProxyPort > 65535 {
		return config{}, errors.New("proxy_port 必须是 1 到 65535 之间的整数")
	}
	if c.PACPort == c.ProxyPort {
		return config{}, errors.New("pac_port 和 proxy_port 不能相同")
	}
	if c.Domains == nil {
		return config{}, errors.New("domains 必须是数组，全部直连请填 []")
	}
	seen := make(map[string]bool)
	domains := make([]string, 0, len(c.Domains))
	for i, raw := range c.Domains {
		d := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
		base := strings.TrimPrefix(d, "*.")
		if d != base && !strings.Contains(base, ".") {
			return config{}, fmt.Errorf("domains 第 %d 项请使用 *.example.com 这样的完整域名", i+1)
		}
		for _, part := range strings.Split(base, ".") {
			if len(d) > 253 || !label.MatchString(part) {
				return config{}, fmt.Errorf("domains 第 %d 项 %q 无效，请使用域名或 *.example.com", i+1, raw)
			}
		}
		if !seen[d] {
			seen[d] = true
			domains = append(domains, d)
		}
	}
	c.Domains = domains
	return c, nil
}

func (c config) pac() []byte {
	// Use ES3 string operations for compatibility with Windows PAC engines.
	domains, _ := json.Marshal(c.Domains)
	return fmt.Appendf(nil, `function FindProxyForURL(url, host) {
    host = host.toLowerCase().replace(/\.$/, "");
    var domains = %s;
    for (var i = 0; i < domains.length; i++) {
        var rule = domains[i];
        if (rule.charAt(0) === "*") {
            var suffix = rule.substring(1);
            if (host.length <= suffix.length || host.slice(-suffix.length) !== suffix) continue;
        } else if (host !== rule) {
            continue;
        }
        return "PROXY %s";
    }
    return "DIRECT";
}
`, domains, localAddr(c.ProxyPort))
}
