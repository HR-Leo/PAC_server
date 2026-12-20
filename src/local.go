package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"net/url"
	"strings"
	"sync"
	"time"
)

// One request per connection. Bound concurrent readers, header size and lifetime.
func (r *rules) serveLocal(ln net.Listener) error {
	slots := make(chan struct{}, 32)
	var active sync.WaitGroup
	defer active.Wait()
	for {
		slots <- struct{}{}
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		active.Add(1)
		go func() {
			defer active.Done()
			defer func() { <-slots }()
			defer conn.Close()
			if conn.SetDeadline(time.Now().Add(5*time.Second)) == nil {
				r.reply(conn)
			}
		}()
	}
}

// Only the local PAC endpoint is served. Never proxy requests or accept bodies.
func (r *rules) reply(conn io.ReadWriter) {
	in := textproto.NewReader(bufio.NewReader(io.LimitReader(conn, 32<<10)))
	line, err := in.ReadLine()
	if err != nil {
		return
	}
	method, rest, _ := strings.Cut(line, " ")
	target, version, _ := strings.Cut(rest, " ")
	u, parseErr := url.ParseRequestURI(target)
	headers, headerErr := in.ReadMIMEHeader()
	out := bufio.NewWriter(conn)
	defer out.Flush()
	reject := func(status string) {
		fmt.Fprintf(out, "HTTP/1.1 %s\r\nConnection: close\r\nContent-Length: 0\r\n\r\n", status)
	}
	if parseErr != nil || headerErr != nil || (version != "HTTP/1.1" && version != "HTTP/1.0") ||
		(version == "HTTP/1.1" && headers.Get("Host") == "") || len(headers["Host"]) > 1 ||
		len(headers["Transfer-Encoding"]) != 0 || len(headers["Content-Length"]) > 1 ||
		(len(headers["Content-Length"]) == 1 && headers.Get("Content-Length") != "0") {
		reject("400 Bad Request")
		return
	}
	if u.Path != pacPath || u.IsAbs() {
		reject("404 Not Found")
		return
	}
	if method != "GET" && method != "HEAD" {
		reject("405 Method Not Allowed\r\nAllow: GET, HEAD")
		return
	}
	script := r.current()
	fmt.Fprintf(out, "HTTP/1.1 200 OK\r\nContent-Type: application/x-ns-proxy-autoconfig\r\nCache-Control: no-store\r\nContent-Length: %d\r\nConnection: close\r\n\r\n", len(script))
	if method == "GET" {
		_, _ = out.Write(script)
	}
}
