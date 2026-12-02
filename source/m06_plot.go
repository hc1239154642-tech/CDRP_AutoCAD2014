package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type plotMedia struct {
	Name   string  `json:"name"`
	Label  string  `json:"label"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type nativePlotState struct {
	Phase   string      `json:"phase"`
	Current string      `json:"current"`
	Error   string      `json:"error"`
	Devices []string    `json:"devices"`
	Styles  []string    `json:"styles"`
	Modes   []string    `json:"modes"`
	Media   []plotMedia `json:"media"`
	Results []ResultRow `json:"results"`
}

type nativePlotRequest struct {
	Action, Console, Output, Device, Media, Style, Scale string
	Files                                                []string
	styleModes                                           []string
}

var plotScalePattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?:[0-9]+(\.[0-9]+)?$`)

func (a *AppServer) apiM06Plot(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	if r.Method == http.MethodGet {
		a.mu.Lock()
		state := a.nativePlot
		a.mu.Unlock()
		jsonOut(w, state)
		return
	}
	var req nativePlotRequest
	if !decodeBody(w, r, &req) {
		return
	}
	req.Console = cleanUserPath(req.Console)
	req.Output = cleanUserPath(req.Output)
	if (req.Action != "catalog" && req.Action != "plot") || len(req.Files) == 0 || len(req.Files) > 50000 ||
		!filepath.IsAbs(req.Console) || !strings.EqualFold(filepath.Base(req.Console), "accoreconsole.exe") {
		jsonError(w, 400, "请选中 DWG 并指定 AutoCAD 2014 Core Console")
		return
	}
	if req.Action == "plot" {
		if !filepath.IsAbs(req.Output) || !strings.Contains(strings.ToLower(req.Device), "pdf") || req.Media == "" {
			jsonError(w, 400, "请选择 PDF 打印设备、纸张及输出目录")
			return
		}
		if req.Scale != "" && req.Scale != "fit" {
			if !plotScalePattern.MatchString(req.Scale) {
				jsonError(w, 400, "比例请输入 fit 或正数比值，例如 1:100")
				return
			}
			for _, term := range strings.Split(req.Scale, ":") {
				n, err := strconv.ParseFloat(term, 64)
				if err != nil || n <= 0 {
					jsonError(w, 400, "打印比例必须为正数")
					return
				}
			}
		}
	}
	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		jsonError(w, 409, "已有 CAD 任务运行")
		return
	}
	allowed := make(map[string]string, len(a.files))
	for key, path := range a.files {
		allowed[key] = path
	}
	for _, row := range a.state.Results {
		if row.Status == "XREF_LOAD_VERIFIED" && row.Output != "" {
			allowed[pathKey(row.Output)] = row.Output
		}
	}
	cachedModes := make(map[string]string)
	for key, scan := range a.drawingScans {
		cachedModes[key] = scan.PlotStyleMode
	}
	for _, row := range a.state.Results {
		if row.Status == "XREF_LOAD_VERIFIED" && row.Output != "" {
			cachedModes[pathKey(row.Output)] = cachedModes[pathKey(row.Source)]
		}
	}
	chosen := make([]string, 0, len(req.Files))
	seen := map[string]bool{}
	for _, file := range req.Files {
		key := pathKey(file)
		path, ok := allowed[key]
		if !ok {
			a.mu.Unlock()
			jsonError(w, 400, "图纸不在已导入清单或已验证副本中")
			return
		}
		if req.Action == "catalog" {
			mode := cachedModes[key]
			if mode != "ctb" && mode != "stb" {
				a.mu.Unlock()
				jsonError(w, 409, "请先统一扫描所选图纸，再读取打印设备："+filepath.Base(path))
				return
			}
			if !slices.Contains(req.styleModes, mode) {
				req.styleModes = append(req.styleModes, mode)
			}
		}
		if !seen[key] {
			chosen = append(chosen, path)
			seen[key] = true
		}
	}
	req.Files = chosen
	if req.Action == "catalog" {
		// Query the local driver once. Per-DWG style modes came from the shared scan.
		req.Files = chosen[:1]
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.busy = true
	a.nativePlot = nativePlotState{Phase: "running"}
	a.mu.Unlock()
	go a.runM06(ctx, req, cancel)
	jsonOut(w, map[string]bool{"started": true})
}

func (a *AppServer) runM06(ctx context.Context, req nativePlotRequest, cancel context.CancelFunc) {
	state := nativePlotState{Phase: "done"}
	defer func() {
		cancel()
		a.mu.Lock()
		a.nativePlot = state
		a.busy = false
		a.cancel = nil
		a.mu.Unlock()
	}()
	dll, cleanup, err := buildCADModule(ctx, req.Console, a.core, "m06_plot.cs")
	if err != nil {
		state.Phase = "failed"
		state.Error = err.Error()
		return
	}
	defer cleanup()
	if req.Action == "plot" {
		if err = os.MkdirAll(req.Output, 0755); err != nil {
			state.Phase = "failed"
			state.Error = err.Error()
			return
		}
	}
	for index, file := range req.Files {
		if ctx.Err() != nil {
			state.Phase = "canceled"
			break
		}
		a.mu.Lock()
		a.nativePlot.Current = fmt.Sprintf("%d/%d %s", index+1, len(req.Files), filepath.Base(file))
		a.mu.Unlock()
		output := ""
		if req.Action == "plot" {
			output, err = os.MkdirTemp(req.Output, "M06_")
			if err != nil {
				state.Results = append(state.Results, ResultRow{Source: file, Status: "PLOT_FAILED", Note: err.Error()})
				continue
			}
		}
		drawingRequest := req
		if req.Action == "catalog" && index > 0 {
			drawingRequest.Device = ""
		}
		raw, err := runM06Console(ctx, drawingRequest, file, dll, a.core, output)
		if ctx.Err() != nil {
			state.Phase = "canceled"
			break
		}
		if req.Action == "catalog" {
			if err == nil {
				err = mergePlotCatalog(&state, raw, index == 0)
			}
			if err != nil {
				state.Phase = "failed"
				state.Error = filepath.Base(file) + "：" + err.Error()
				break
			}
			state.Modes = req.styleModes
			state.Styles = slices.DeleteFunc(state.Styles, func(style string) bool {
				return len(state.Modes) != 1 || !strings.EqualFold(filepath.Ext(style), "."+state.Modes[0])
			})
			continue
		}
		row := ResultRow{Source: file, Output: output, Status: "PLOT_FAILED"}
		var messages []string
		if err != nil {
			messages = append(messages, err.Error())
		}
		for _, line := range strings.Split(raw, "\n") {
			kind, value, ok := strings.Cut(strings.TrimRight(line, "\r"), "\t")
			if !ok {
				continue
			}
			switch kind {
			case "ERROR":
				messages = append(messages, value)
			case "PDF":
				if value == filepath.Base(value) && strings.EqualFold(filepath.Ext(value), ".pdf") && validPlotPDF(filepath.Join(output, value)) {
					row.Count++
				} else {
					messages = append(messages, "PDF 不完整或文件头无效："+value)
				}
			}
		}
		if row.Count > 0 && len(messages) == 0 {
			row.Status = "PLOT_DONE"
		}
		if row.Count > 0 && len(messages) > 0 {
			row.Status = "PLOT_PARTIAL"
		}
		row.Note = strings.Join(messages, "\n")
		state.Results = append(state.Results, row)
	}
}

func validPlotPDF(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 12 {
		return false
	}
	var header [5]byte
	if _, err = io.ReadFull(f, header[:]); err != nil || string(header[:]) != "%PDF-" {
		return false
	}
	tail := make([]byte, min(info.Size(), 4096))
	if _, err = f.ReadAt(tail, info.Size()-int64(len(tail))); err != nil {
		return false
	}
	return bytes.HasSuffix(bytes.TrimSpace(tail), []byte("%%EOF"))
}

func mergePlotCatalog(state *nativePlotState, raw string, first bool) error {
	var styles []string
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Split(strings.TrimRight(line, "\r"), "\t")
		switch {
		case len(fields) == 2 && fields[0] == "ERROR":
			return errors.New(fields[1])
		case len(fields) == 2 && fields[0] == "DEVICE" && first:
			state.Devices = append(state.Devices, decodeXrefField(fields[1]))
		case len(fields) == 2 && fields[0] == "STYLE_MODE":
			if !slices.Contains(state.Modes, fields[1]) {
				state.Modes = append(state.Modes, fields[1])
			}
		case len(fields) == 2 && fields[0] == "STYLE":
			styles = append(styles, decodeXrefField(fields[1]))
		case len(fields) == 5 && fields[0] == "MEDIA" && first:
			width, _ := strconv.ParseFloat(fields[3], 64)
			height, _ := strconv.ParseFloat(fields[4], 64)
			state.Media = append(state.Media, plotMedia{decodeXrefField(fields[1]), decodeXrefField(fields[2]), width, height})
		}
	}
	if first {
		state.Styles = styles
	} else {
		state.Styles = slices.DeleteFunc(state.Styles, func(style string) bool { return !slices.Contains(styles, style) })
	}
	return nil
}

func runM06Console(parent context.Context, req nativePlotRequest, file, dll, core, output string) (string, error) {
	task, err := os.MkdirTemp(taskLogRoot(), "m06_")
	if err != nil {
		return "", err
	}
	stem := filepath.Join(filepath.Dir(file), ".CDRP_SCAN_"+newToken())
	snapshot := stem + ".dwg"
	if err = copyFile(file, snapshot); err != nil {
		return "", err
	}
	defer func() {
		for _, ext := range []string{".dwg", ".dwl", ".dwl2", ".bak"} {
			_ = os.Remove(stem + ext)
		}
	}()
	prefix, err := xrefReaderExpression(core, task, dll, true)
	if err != nil {
		return "", err
	}
	command := "CDRP_M06_PLOT_CATALOG"
	if req.Action == "plot" {
		command = "CDRP_M06_LAYOUT_BATCH"
	}
	run := prefix + command + "\n(setvar \"TRUSTEDPATHS\" cdrp:trusted)\n_.QUIT\n_Y\n"
	script, err := toANSI(run)
	if err != nil {
		return "", err
	}
	path := filepath.Join(task, "run.scr")
	if err = os.WriteFile(path, script, 0600); err != nil {
		return "", err
	}
	report := filepath.Join(task, "plot.tsv")
	ctx, cancel := context.WithTimeout(parent, 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, req.Console, "/i", snapshot, "/s", path, "/readonly")
	cmd.Dir = filepath.Dir(file)
	cmd.Env = append(os.Environ(), "CDRP_PLOT_REPORT="+report, "CDRP_PLOT_OUTPUT="+output,
		"CDRP_PLOT_DEVICE="+req.Device, "CDRP_PLOT_MEDIA="+req.Media, "CDRP_PLOT_STYLE="+req.Style, "CDRP_PLOT_SCALE="+req.Scale)
	raw, err := cmd.CombinedOutput()
	_ = os.WriteFile(filepath.Join(task, "console.txt"), raw, 0600)
	content, readErr := os.ReadFile(report)
	result := string(content)
	if err != nil || readErr != nil || !strings.HasSuffix(strings.TrimSpace(result), "\nCOMPLETE") {
		return result, fmt.Errorf("CAD 出图模块未完成，请查看日志 %s", task)
	}
	return result, nil
}
