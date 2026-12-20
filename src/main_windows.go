package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	kernel      = syscall.NewLazyDLL("kernel32.dll")
	createEvent = kernel.NewProc("CreateEventW")
	setEvent    = kernel.NewProc("SetEvent")
	waitEvents  = kernel.NewProc("WaitForMultipleObjects")
	user        = syscall.NewLazyDLL("user32.dll")
	messageBox  = user.NewProc("MessageBoxW")
)

func namedEvent(dir, suffix string, manual uintptr) (syscall.Handle, bool, error) {
	hash := fnv.New64a()
	hash.Write([]byte(strings.ToLower(filepath.Clean(dir))))
	name, _ := syscall.UTF16PtrFromString(fmt.Sprintf(`Local\PAC_Server_%x%s`, hash.Sum64(), suffix))
	h, _, err := createEvent.Call(0, manual, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return 0, false, err
	}
	return syscall.Handle(h), err == syscall.ERROR_ALREADY_EXISTS, nil
}
func signalEvent(h syscall.Handle) error {
	if ok, _, err := setEvent.Call(uintptr(h)); ok == 0 {
		return err
	}
	return nil
}
func dialog(owner uintptr, text string, style uintptr) uintptr {
	title, _ := syscall.UTF16PtrFromString("本机 PAC 服务")
	msg, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(text, "\x00", "�"))
	result, _, _ := messageBox.Call(owner, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), style)
	return result
}
func listen(port int) (net.Listener, error) {
	lc := net.ListenConfig{Control: func(_, _ string, raw syscall.RawConn) error {
		// Winsock defines SO_EXCLUSIVEADDRUSE as the complement of SO_REUSEADDR.
		var setErr error
		err := raw.Control(func(fd uintptr) {
			setErr = syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, ^syscall.SO_REUSEADDR, 1)
		})
		if err != nil {
			return err
		}
		return setErr
	}}
	return lc.Listen(context.Background(), "tcp4", localAddr(port))
}

// The panel is a short-lived child. Only its inherited pipes carry commands,
// so the HTTP endpoint never provides management operations.
type request struct {
	op     string
	result chan status
}

func panelSession(ctx context.Context, requests chan<- request) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, exe, "--panel")
	send, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer send.Close()
	recv, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	defer recv.Close()
	if err = cmd.Start(); err != nil {
		return err
	}
	dec, enc := json.NewDecoder(recv), json.NewEncoder(send)
	for {
		var op string
		if dec.Decode(&op) != nil {
			break
		}
		q := request{op, make(chan status, 1)}
		select {
		case requests <- q:
		case <-ctx.Done():
			return cmd.Wait()
		}
		select {
		case state := <-q.result:
			if enc.Encode(state) != nil {
				send.Close()
				return cmd.Wait()
			}
		case <-ctx.Done():
			return cmd.Wait()
		}
	}
	send.Close()
	return cmd.Wait()
}

func serve(dir string, stop, show syscall.Handle) error {
	r := &rules{dir: dir}
	ln, err := r.restart(nil)
	if err != nil {
		return fmt.Errorf("%s\n%w", filepath.Join(dir, configName), err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	type exit struct {
		listener net.Listener
		err      error
	}
	exits := make(chan exit)
	start := func(l net.Listener) {
		go func() {
			err := r.serveLocal(l)
			select {
			case exits <- exit{l, err}:
			case <-ctx.Done():
			}
		}()
	}
	start(ln)
	events := make(chan int, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		handles := [2]syscall.Handle{stop, show}
		for {
			n, _, _ := waitEvents.Call(2, uintptr(unsafe.Pointer(&handles[0])), 0, syscall.INFINITE)
			select {
			case events <- int(n):
			case <-ctx.Done():
				return
			}
			if n != 1 {
				return
			}
		}
	}()
	requests := make(chan request)
	var panelDone chan error
	defer func() {
		cancel()
		ln.Close()
		signalEvent(stop)
		<-finished
		if panelDone != nil {
			<-panelDone
		}
	}()
	for {
		select {
		case n := <-events:
			if n == 0 {
				return nil
			}
			if n != 1 {
				return errors.New("无法读取服务控制事件")
			}
			if panelDone == nil {
				panelDone = make(chan error, 1)
				go func(out chan error) { out <- panelSession(ctx, requests) }(panelDone)
			}
		case err := <-panelDone:
			panelDone = nil
			if err != nil {
				go dialog(0, "打开管理窗口失败。"+err.Error(), 0x10)
			}
		case q := <-requests:
			if q.op == "stop" {
				return nil
			}
			var failed string
			if q.op == "restart" {
				next, err := r.restart(ln)
				if err != nil {
					failed = err.Error()
				} else if next != ln {
					old := ln
					ln = next
					start(ln)
					old.Close()
				}
			}
			s := r.snapshot()
			s.Failure = failed
			q.result <- s
		case x := <-exits:
			if x.listener == ln {
				return x.err
			}
		}
	}
}

func run(dir, mode string) error {
	if mode == "--panel" {
		return manage(dir)
	}
	// Open the panel event first so two simultaneous launches cannot lose a signal.
	show, _, err := namedEvent(dir, "_show", 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(show)
	stop, running, err := namedEvent(dir, "", 1)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(stop)
	if running {
		switch mode {
		case "--stop":
			return signalEvent(stop)
		case "":
			return signalEvent(show)
		}
		return nil
	}
	if mode == "--stop" {
		return nil
	}
	return serve(dir, stop, show)
}
func main() {
	mode := ""
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	if len(os.Args) > 2 || (mode != "" && mode != "--quiet" && mode != "--stop" && mode != "--panel") {
		os.Exit(2)
	}
	exe, err := os.Executable()
	if err == nil {
		err = run(filepath.Dir(exe), mode)
	}
	if err != nil {
		if mode != "--quiet" && mode != "--panel" {
			dialog(0, err.Error(), 0x10)
		}
		os.Exit(1)
	}
}
