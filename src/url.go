package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Retain the user's whitespace, order, spelling, duplicates and UTF-8 BOM.
// Only the generated value is replaced. Never serialize normalized rules back.
func withURL(src []byte, url string) ([]byte, error) {
	body := bytes.TrimPrefix(src, []byte("\xef\xbb\xbf"))
	offset := len(src) - len(body)
	dec := json.NewDecoder(bytes.NewReader(body))
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	open := offset + int(dec.InputOffset())
	quoted, _ := json.Marshal(url)
	begin, end := -1, -1
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var value json.RawMessage
		if err = dec.Decode(&value); err != nil {
			return nil, err
		}
		if strings.EqualFold(key.(string), "pac_url") {
			if begin >= 0 {
				return nil, errors.New("pac_url 只能出现一次")
			}
			end = offset + int(dec.InputOffset())
			begin = end - len(value)
		}
	}
	if begin < 0 {
		begin, end = open, open
		space := src[open : len(src)-len(bytes.TrimLeft(src[open:], " \r\n\t"))]
		quoted = []byte(fmt.Sprintf(`%s"pac_url": %s,`, space, quoted))
	}
	return bytes.Join([][]byte{src[:begin], quoted, src[end:]}, nil), nil
}

func syncURL(path string, src []byte, c config) error {
	if c.URL == pacURL(c.PACPort) {
		return nil
	}
	updated, err := withURL(src, pacURL(c.PACPort))
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".pac-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(updated)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	current, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(src, current) {
		return errors.New("配置已被修改，请保存后重试")
	}
	return os.Rename(f.Name(), path)
}
