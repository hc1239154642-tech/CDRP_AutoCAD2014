package main

import (
	"embed"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

//go:embed core.lsp l5_measure.lsp ui/index.html m06_layout_pdf.lsp m06_advanced_2018.lsp m06_frame_template.dxf m06_plot.cs xref_report.cs
var assets embed.FS
var htmlUI string

func init() {
	raw, e := assets.ReadFile("ui/index.html")
	if e != nil {
		panic(e)
	}
	htmlUI = string(raw)
}

func launchBrowser(url string) {
	if runtime.GOOS == "windows" {
		if e := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start(); e == nil {
			return
		}
		_ = exec.Command("cmd.exe", "/c", "start", "", url).Start()
	} else {
		_ = exec.Command("xdg-open", url).Start()
	}
}
func main() {
	coreBytes, e := assets.ReadFile("core.lsp")
	if e != nil {
		fatal(e)
		return
	}
	converted, e := toANSI(string(coreBytes))
	if e != nil {
		fatal(e)
		return
	}
	folder, e := os.MkdirTemp("", "CDRP2014_CORE_")
	if e != nil {
		fatal(e)
		return
	}
	defer os.RemoveAll(folder)
	core := filepath.Join(folder, "cdrp_2014_core.lsp")
	if e = os.WriteFile(core, converted, 0600); e != nil {
		fatal(e)
		return
	}
	l5Bytes, e := assets.ReadFile("l5_measure.lsp")
	if e != nil {
		fatal(e)
		return
	}
	l5Converted, e := toANSI(string(l5Bytes))
	if e != nil {
		fatal(e)
		return
	}
	l5core := filepath.Join(folder, "cdrp_l5_measure.lsp")
	if e = os.WriteFile(l5core, l5Converted, 0600); e != nil {
		fatal(e)
		return
	}
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		fatal(e)
		return
	}
	defer listener.Close()
	key := newToken()
	app := newAppServer(key, core)
	app.l5core = l5core
	server := http.Server{Handler: app.route(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}
	url := "http://" + listener.Addr().String() + "/"
	urlInfo := filepath.Join(os.TempDir(), "CDRP2014_OPEN_URL.txt")
	_ = os.WriteFile(urlInfo, []byte(url+"\r\n"), 0600)
	defer os.Remove(urlInfo)
	go launchBrowser(url)
	go func() { _ = server.Serve(listener) }()
	<-app.exitCh
	_ = server.Close()
}
func fatal(e error) {
	_ = os.WriteFile(filepath.Join(os.TempDir(), "CDRP2014_STARTUP_ERROR.txt"), []byte(strings.TrimSpace(fmt.Sprint(e))), 0600)
}
