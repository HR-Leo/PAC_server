package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	idClose = 2
	idState = 100 + iota
	idElapsed
	idURL
	idProxy
	idCount
	idNote
	idCopy
	idEdit
	idRefresh
	idRestart
	idStop
)

// A standard dialog template uses dialog units, so Windows scales the controls
// with the selected font. The template and all GDI resources live in the panel.
func panelTemplate() []byte {
	var b bytes.Buffer
	words := func(values ...uint16) {
		for _, v := range values {
			binary.Write(&b, binary.LittleEndian, v)
		}
	}
	text := func(s string) { u, _ := syscall.UTF16FromString(s); words(u...) }
	const (
		static = 0x82
		button = 0x80
		edit   = 0x81
		tab    = 0x10000
		line   = 0x10
	)
	items := []struct {
		class, id, x, y, w, h uint16
		style                 uint32
		title                 string
	}{
		{static, idState, 14, 12, 150, 15, 0, "PAC 服务运行中"},
		{static, idElapsed, 165, 13, 130, 13, 2, ""},
		{static, 0, 14, 32, 281, 1, line, ""},
		{static, 0, 14, 42, 130, 12, 0, "Windows 自动配置脚本地址"},
		{edit, idURL, 14, 57, 215, 16, tab | 0x800000 | 0x800 | 0x80, ""},
		{button, idCopy, 235, 55, 60, 20, tab, "复制地址"},
		{static, idProxy, 14, 84, 280, 13, 0, ""},
		{static, idCount, 14, 101, 280, 13, 0, ""},
		{static, idNote, 14, 120, 281, 27, 0x80, ""},
		{static, 0, 14, 153, 281, 1, line, ""},
		{button, idEdit, 14, 164, 54, 20, tab, "打开配置"},
		{button, idRefresh, 73, 164, 44, 20, tab, "刷新"},
		{button, idRestart, 122, 164, 54, 20, tab, "重启服务"},
		{button, idStop, 181, 164, 54, 20, tab, "停止服务"},
		{button, idClose, 241, 164, 54, 20, tab | 1, "关闭窗口"},
	}
	// WS_POPUP | WS_CAPTION | WS_SYSMENU | DS_CENTER | DS_SETFONT | DS_MODALFRAME
	words(0x08c0, 0x80c8, 0, 0, uint16(len(items)), 0, 0, 309, 196, 0, 0)
	text("本机 PAC 服务")
	words(10)
	text("Microsoft YaHei UI")
	for _, it := range items {
		for b.Len()%4 != 0 {
			b.WriteByte(0)
		}
		style := uint32(0x50000000) | it.style
		words(uint16(style), uint16(style>>16), 0, 0, it.x, it.y, it.w, it.h, it.id, 0xffff, it.class)
		text(it.title)
		words(0)
	}
	return b.Bytes()
}

var (
	setText   = user.NewProc("SetDlgItemTextW")
	endDialog = user.NewProc("EndDialog")
	getID     = user.NewProc("GetDlgCtrlID")
	setColor  = syscall.NewLazyDLL("gdi32.dll").NewProc("SetTextColor")
	setBkMode = syscall.NewLazyDLL("gdi32.dll").NewProc("SetBkMode")
	faceBrush = user.NewProc("GetSysColorBrush")
)

type panel struct {
	dir     string
	hwnd    uintptr
	state   status
	ask     *json.Encoder
	answer  *json.Decoder
	warning bool
}

func (p *panel) label(id uintptr, s string) {
	ptr, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", "�"))
	setText.Call(p.hwnd, id, uintptr(unsafe.Pointer(ptr)))
}
func (p *panel) elapsed() {
	d := time.Now().Unix() - p.state.Started
	if d < 0 {
		d = 0
	}
	p.label(idElapsed, fmt.Sprintf("已运行  %02d:%02d:%02d", d/3600, d/60%60, d%60))
}
func (p *panel) request(op string) error {
	if err := p.ask.Encode(op); err != nil {
		return err
	}
	return p.answer.Decode(&p.state)
}
func (p *panel) update() {
	s := p.state
	p.elapsed()
	p.label(idURL, pacURL(s.PAC))
	p.label(idCount, fmt.Sprintf("域名规则     %d 条    ·    精确匹配 %d 条    ·    泛域名 %d 条", s.Count, s.Count-s.Wild, s.Wild))
	p.warning = s.Warning != ""
	if p.warning {
		p.label(idNote, s.Warning)
	} else {
		p.label(idNote, "关闭窗口后服务继续运行。编辑配置后，点“刷新”检查规则。")
	}
	addr := localAddr(s.Proxy)
	msg := "端口未连通"
	if conn, err := net.DialTimeout("tcp4", addr, 350*time.Millisecond); err == nil {
		conn.Close()
		msg = "端口可连接"
	}
	p.label(idProxy, fmt.Sprintf("本机代理     %s    ·    %s", addr, msg))
}
func (p *panel) refresh(op string) {
	last := p.state.PAC
	if err := p.request(op); err != nil {
		endDialog.Call(p.hwnd, 0)
		return
	}
	p.update()
	if op == "restart" {
		switch {
		case p.state.Failure != "":
			dialog(p.hwnd, "重启失败，原服务继续运行。\n"+p.state.Failure, 0x10)
		case last != p.state.PAC:
			p.label(idNote, "已切换端口。请复制新地址，更新 Windows 的脚本地址。")
		default:
			p.label(idNote, "服务已重启，已重新加载全部配置。")
		}
	}
}
func (p *panel) action(id uintptr) {
	switch id {
	case idClose:
		endDialog.Call(p.hwnd, 0)
	case idEdit:
		cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "notepad.exe"), filepath.Join(p.dir, configName))
		if err := cmd.Start(); err != nil {
			dialog(p.hwnd, err.Error(), 0x10)
		} else {
			cmd.Process.Release()
		}
	case idCopy:
		cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "clip.exe"))
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
		cmd.Stdin = strings.NewReader(pacURL(p.state.PAC))
		if err := cmd.Run(); err != nil {
			dialog(p.hwnd, "复制失败，请手动选择地址复制。", 0x10)
		} else {
			p.label(idCopy, "已复制")
			user.NewProc("SetTimer").Call(p.hwnd, 2, 1800, 0)
		}
	case idRefresh:
		p.refresh("status")
	case idRestart:
		p.refresh("restart")
	case idStop:
		if dialog(p.hwnd, "确定停止本机 PAC 服务？\n停止后，Windows 将无法从此地址获取新规则。", 0x04|0x30|0x100) == 6 {
			if err := p.ask.Encode("stop"); err != nil {
				dialog(p.hwnd, err.Error(), 0x10)
			}
			endDialog.Call(p.hwnd, 0)
		}
	}
}
func (p *panel) callback(hwnd, msg, w, l uintptr) uintptr {
	switch msg {
	case 0x110: // WM_INITDIALOG
		p.hwnd = hwnd
		p.update()
		user.NewProc("SetTimer").Call(hwnd, 1, 1000, 0)
		closeBtn, _, _ := user.NewProc("GetDlgItem").Call(hwnd, idClose)
		user.NewProc("SetFocus").Call(closeBtn)
		return 0
	case 0x111: // WM_COMMAND
		if w>>16 == 0 {
			p.action(w & 0xffff)
		}
		return 1
	case 0x113: // WM_TIMER
		if w == 1 {
			p.elapsed()
		} else {
			p.label(idCopy, "复制地址")
			user.NewProc("KillTimer").Call(hwnd, 2)
		}
		return 1
	case 0x10:
		endDialog.Call(hwnd, 0)
		return 1
	case 0x138: // WM_CTLCOLORSTATIC
		id, _, _ := getID.Call(l)
		if id == idState || id == idNote {
			color := uintptr(0x655443)
			if id == idState {
				color = 0x446b06
			} else if p.warning {
				color = 0x0038aa
			}
			setColor.Call(w, color)
			setBkMode.Call(w, 1)
			brush, _, _ := faceBrush.Call(15)
			return brush
		}
	}
	return 0
}
func manage(dir string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if typ, err := syscall.GetFileType(syscall.Stdin); err != nil || typ != syscall.FILE_TYPE_PIPE {
		return errors.New("无效的管理连接")
	}
	p := panel{dir: dir, ask: json.NewEncoder(os.Stdout), answer: json.NewDecoder(os.Stdin)}
	if err := p.request("status"); err != nil {
		return err
	}
	user.NewProc("SetProcessDPIAware").Call()
	instance, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	tmpl := panelTemplate()
	result, _, err := user.NewProc("DialogBoxIndirectParamW").Call(instance, uintptr(unsafe.Pointer(&tmpl[0])), 0, syscall.NewCallback(p.callback), 0)
	runtime.KeepAlive(tmpl)
	if int32(result) == -1 {
		return err
	}
	return nil
}
