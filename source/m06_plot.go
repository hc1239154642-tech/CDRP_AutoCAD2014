package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image/png"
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
	Pixels      bool    `json:"pixels,omitempty"`
	Name        string  `json:"name"`
	Label       string  `json:"label"`
	Width       float64 `json:"width"`
	Height      float64 `json:"height"`
	PrintWidth  float64 `json:"print_width,omitempty"`
	PrintHeight float64 `json:"print_height,omitempty"`
}

type nativePlotState struct {
	device, console   string
	Phase             string      `json:"phase"`
	Current           string      `json:"current"`
	Error             string      `json:"error"`
	Devices           []string    `json:"devices"`
	Styles            []string    `json:"styles"`
	Modes             []string    `json:"modes"`
	StyleModesPending bool        `json:"style_modes_pending,omitempty"`
	Media             []plotMedia `json:"media"`
	Results           []ResultRow `json:"results"`
}

type nativePlotRequest struct {
	Action, Console, Output, Device, Media, Style, Scale string
	Files                                                []string
	styleModes                                           []string
	styleModesPending                                    bool
	Scope, Unit                                          string
	FrameScales                                          map[string]map[int]string
	ExcludeFrames                                        map[string]map[int]bool
	framePlans                                           map[string]framePlotPlan
}

var plotScalePattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?:[0-9]+(\.[0-9]+)?$`)

func validPlotScale(scale string) bool {
	if scale == "fit" {
		return true
	}
	if !plotScalePattern.MatchString(scale) {
		return false
	}
	for _, term := range strings.Split(scale, ":") {
		n, err := strconv.ParseFloat(term, 64)
		if err != nil || n <= 0 {
			return false
		}
	}
	return true
}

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
	if (req.Action != "catalog" && req.Action != "plot" && req.Action != "preview") || len(req.Files) == 0 || len(req.Files) > 50000 ||
		!filepath.IsAbs(req.Console) || !strings.EqualFold(filepath.Base(req.Console), "accoreconsole.exe") {
		jsonError(w, 400, "请选中 DWG 并指定 AutoCAD 2014 Core Console")
		return
	}
	if req.Scope == "" {
		req.Scope = "layout"
	}
	switch req.Scope {
	case "layout", "model-pdf", "model-png":
	default:
		jsonError(w, 400, "未知出图模式")
		return
	}
	model := req.Scope != "layout"
	if req.Action == "plot" || req.Action == "preview" {
		device := strings.ToLower(req.Device)
		if (req.Action == "plot" && !filepath.IsAbs(req.Output)) ||
			(req.Scope == "model-png" && !strings.Contains(device, "png")) ||
			(req.Scope != "model-png" && !strings.Contains(device, "pdf")) ||
			(!model && req.Media == "") {
			jsonError(w, 400, "请选择匹配的输出设备、纸张及输出目录")
			return
		}
		if req.Scale == "" && model {
			req.Scale = "1:1"
		}
		if req.Scale != "" && !validPlotScale(req.Scale) {
			jsonError(w, 400, "比例请输入 fit 或正数比值，例如 1:100")
			return
		}
		for _, scales := range req.FrameScales {
			for _, scale := range scales {
				if !validPlotScale(scale) {
					jsonError(w, 400, "单框比例请输入 fit 或正数比值")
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
	sources := make(map[string]frameSource)
	if model && req.Action != "catalog" {
		if pathKey(a.plotCatalog.console) != pathKey(req.Console) || a.plotCatalog.device != req.Device {
			a.mu.Unlock()
			jsonError(w, 409, "请先读取所选设备的纸张列表")
			return
		}
		for key, scan := range a.drawingScans {
			sources[key] = frameSource{scan.ModelFrames, scan.Checksum, scan.FrameError}
		}
		for _, row := range a.state.Results {
			if row.Status == "XREF_LOAD_VERIFIED" && row.Output != "" {
				sources[pathKey(row.Output)] = frameSource{row.ModelFrames, row.FrameChecksum, row.FrameError}
			}
		}
		req.framePlans = make(map[string]framePlotPlan)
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
				req.styleModesPending = true
			} else if !slices.Contains(req.styleModes, mode) {
				req.styleModes = append(req.styleModes, mode)
			}
		}
		if !seen[key] {
			chosen = append(chosen, path)
			seen[key] = true
		}
	}
	if model && req.Action != "catalog" {
		var preview []framePlotPlan
		for _, path := range chosen {
			plan := buildFramePlotPlan(path, sources[pathKey(path)], a.plotCatalog.Media, req.Scale, req.Unit, req.Scope, req.FrameScales[path], req.ExcludeFrames[path])
			req.framePlans[path] = plan
			preview = append(preview, plan)
		}
		if req.Action == "preview" {
			a.mu.Unlock()
			jsonOut(w, preview)
			return
		}
	} else if req.Action == "preview" {
		a.mu.Unlock()
		jsonError(w, 400, "逐框预览适用于模型空间")
		return
	}
	req.Files = chosen
	if req.Action == "catalog" {
		// The catalog probe reads the first drawing's style mode directly.
		// Other selected drawings use the shared scan.
		req.styleModesPending = req.styleModesPending && len(chosen) > 1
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
	state := nativePlotState{Phase: "done", device: req.Device, console: req.Console}
	defer func() {
		cancel()
		a.mu.Lock()
		a.nativePlot = state
		if req.Action == "catalog" && state.Phase == "done" {
			a.plotCatalog = state
		}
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
			if len(state.Devices) == 0 {
				state.Phase = "failed"
				state.Error = "AutoCAD 未返回可用的打印设备或 PC3"
				break
			}
			filterPlotStyles(&state, req)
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
			case "PDF", "PNG":
				if value != filepath.Base(value) {
					messages = append(messages, "CAD 返回了无效文件名")
					continue
				}
				path := filepath.Join(output, value)
				if kind == "PDF" && strings.EqualFold(filepath.Ext(value), ".pdf") && validPlotPDF(path) ||
					kind == "PNG" && strings.EqualFold(filepath.Ext(value), ".png") && validPlotPNG(path) {
					row.Count++
				} else {
					messages = append(messages, "文件不完整或格式不符："+value)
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

func validPlotPNG(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 20_000_000 {
		return false
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return false
	}
	_, err = png.Decode(f)
	return err == nil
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

func filterPlotStyles(state *nativePlotState, req nativePlotRequest) {
	if len(req.styleModes) > 0 {
		state.Modes = req.styleModes
	}
	state.StyleModesPending = req.styleModesPending
	state.Styles = slices.DeleteFunc(state.Styles, func(style string) bool {
		return state.StyleModesPending || len(state.Modes) != 1 ||
			!strings.EqualFold(filepath.Ext(style), "."+state.Modes[0])
	})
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
		case (len(fields) == 5 || len(fields) == 6 || len(fields) == 8) && fields[0] == "MEDIA" && first:
			width, _ := strconv.ParseFloat(fields[3], 64)
			height, _ := strconv.ParseFloat(fields[4], 64)
			item := plotMedia{Name: decodeXrefField(fields[1]), Label: decodeXrefField(fields[2]), Width: width, Height: height, Pixels: len(fields) >= 6 && fields[5] == "PX"}
			if len(fields) == 8 {
				item.PrintWidth, _ = strconv.ParseFloat(fields[6], 64)
				item.PrintHeight, _ = strconv.ParseFloat(fields[7], 64)
			}
			state.Media = append(state.Media, item)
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
	framesPath := ""
	var frameNotes strings.Builder
	if req.Action == "plot" && req.Scope != "layout" {
		plan := req.framePlans[file]
		if plan.Error != "" {
			return "", errors.New(plan.Error)
		}
		if hash, err := shaFile(snapshot); err != nil || hash != plan.checksum {
			return "", errors.New("图纸与扫描记录不一致，请重新扫描")
		}
		var frameData strings.Builder
		for _, page := range plan.Pages {
			if page.Error != "" {
				fmt.Fprintf(&frameNotes, "ERROR\t图框 %d：%s\n", page.Index, page.Error)
				continue
			}
			fmt.Fprintf(&frameData, "%d\t%g\t%g\t%g\t%g\t%s\t%t\t%s\n",
				page.Index, page.MinX, page.MinY, page.MaxX, page.MaxY,
				base64.StdEncoding.EncodeToString([]byte(page.Media.Name)), page.Rotate, page.Scale)
		}
		if frameData.Len() == 0 {
			return frameNotes.String(), errors.New("没有可出图的图框")
		}
		framesPath = filepath.Join(task, "frames.tsv")
		if err := os.WriteFile(framesPath, []byte(frameData.String()), 0600); err != nil {
			return "", err
		}
	}
	prefix, err := xrefReaderExpression(core, task, dll, true)
	if err != nil {
		return "", err
	}
	command := "CDRP_M06_PLOT_CATALOG"
	if req.Action == "plot" {
		command = "CDRP_M06_LAYOUT_BATCH"
		if framesPath != "" {
			command = "CDRP_M06_MODEL_BATCH"
		}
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
		"CDRP_PLOT_FRAMES="+framesPath, "CDRP_PLOT_SCOPE="+req.Scope, "CDRP_PLOT_DEVICE="+req.Device, "CDRP_PLOT_MEDIA="+req.Media, "CDRP_PLOT_STYLE="+req.Style, "CDRP_PLOT_SCALE="+req.Scale)
	raw, err := cmd.CombinedOutput()
	_ = os.WriteFile(filepath.Join(task, "console.txt"), raw, 0600)
	content, readErr := os.ReadFile(report)
	result := frameNotes.String() + string(content)
	if err != nil || readErr != nil || !strings.HasSuffix(strings.TrimSpace(result), "\nCOMPLETE") {
		return result, fmt.Errorf("CAD 出图模块未完成，请查看日志 %s", task)
	}
	return result, nil
}
