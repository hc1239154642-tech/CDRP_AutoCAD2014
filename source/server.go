package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

type JobState struct {
	Phase       string      `json:"phase"`
	Progress    int         `json:"progress"`
	Total       int         `json:"total"`
	Current     string      `json:"current"`
	Error       string      `json:"error"`
	Token       string      `json:"token"`
	ScanToken   string      `json:"scan_token"`
	Previews    []Preview   `json:"previews"`
	Results     []ResultRow `json:"results"`
	Changed     int         `json:"changed"`
	Scanned     int         `json:"scanned"`
	Unsupported int         `json:"unsupported"`
	Xrefs       int         `json:"xrefs"`
	Warnings    int         `json:"warnings"`
}
type Preview struct {
	ModelFrames   []modelFrame    `json:"model_frames"`
	FrameError    string          `json:"frame_error"`
	PlotStyleMode string          `json:"plot_style_mode"`
	PlotLayouts   []string        `json:"plot_layouts"`
	Source        string          `json:"source"`
	Status        string          `json:"status"`
	ChangeCount   int             `json:"change_count"`
	Changes       []Change        `json:"changes"`
	Warnings      []string        `json:"warnings"`
	Xrefs         []Xref          `json:"xrefs"`
	Styles        []Style         `json:"styles"`
	Candidates    []FontCandidate `json:"candidates"`
	Unsupported   []string        `json:"unsupported"`
	Risks         []string        `json:"risks"`
}
type ResultRow struct {
	FrameChecksum string       `json:"-"`
	ModelFrames   []modelFrame `json:"model_frames,omitempty"`
	FrameError    string       `json:"frame_error,omitempty"`
	Source        string       `json:"source"`
	Status        string       `json:"status"`
	Output        string       `json:"output"`
	Count         int          `json:"count"`
	Note          string       `json:"note"`
}
type RequestPlan struct {
	Console   string     `json:"console"`
	Files     []string   `json:"files"`
	FontRules string     `json:"font_rules"`
	TextRules []TextRule `json:"text_rules"`
	Options   Options    `json:"options"`
}
type RequestApply struct {
	Token     string      `json:"token"`
	ScanToken string      `json:"scan_token"`
	Output    string      `json:"output"`
	Confirm   string      `json:"confirm"`
	Config    RequestPlan `json:"config"`
}
type AppServer struct {
	mu            sync.Mutex
	key           string
	core          string
	l5core        string
	l5Audits      map[string]L5MeasureAudit
	files         map[string]string
	plans         []Plan
	drawingScans  map[string]Scan
	nativePlot    nativePlotState
	plotCatalog   nativePlotState
	state         JobState
	busy          bool
	cancel        context.CancelFunc
	console       string
	expectedFrame string
	planSignature string
	exitCh        chan struct{}
}

func newAppServer(key, core string) *AppServer {
	return &AppServer{key: key, core: core, files: map[string]string{}, l5Audits: map[string]L5MeasureAudit{}, exitCh: make(chan struct{}), state: JobState{Phase: "idle", Previews: []Preview{}, Results: []ResultRow{}}}
}
func (a *AppServer) route() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, strings.ReplaceAll(htmlUI, "__SESSION_KEY__", a.key))
	})
	mux.HandleFunc("/api/info", a.apiInfo)
	mux.HandleFunc("/api/add", a.apiAdd)
	mux.HandleFunc("/api/list", a.apiList)
	mux.HandleFunc("/api/delete", a.apiDelete)
	mux.HandleFunc("/api/dirs", a.apiDirs)
	mux.HandleFunc("/api/prepare", a.apiPrepare)
	mux.HandleFunc("/api/replan", a.apiReplan)
	mux.HandleFunc("/api/apply", a.apiApply)
	mux.HandleFunc("/api/status", a.apiStatus)
	mux.HandleFunc("/api/cancel", a.apiCancel)
	mux.HandleFunc("/api/export", a.apiExport)
	mux.HandleFunc("/api/m06-script", a.apiM06Script)
	mux.HandleFunc("/api/m06-frame", a.apiM06Frame)
	mux.HandleFunc("/api/m06-plot", a.apiM06Plot)
	mux.HandleFunc("/api/l5-measure", a.apiL5Measure)
	mux.HandleFunc("/api/m04-measured", a.apiM04Measured)
	mux.HandleFunc("/api/m04-align-preview", a.apiM04AlignPreview)
	mux.HandleFunc("/api/m06-fusion-plan", a.apiM06FusionPlan)
	mux.HandleFunc("/api/m06-cross-audit", a.apiM06CrossAudit)
	mux.HandleFunc("/api/m06-pdf-tool", a.apiM06PDFTool)
	mux.HandleFunc("/api/m06-pdf-process", a.apiM06PDFProcess)
	mux.HandleFunc("/api/exit", a.apiExit)
	return mux
}
func (a *AppServer) authorize(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("X-CDRP-Key") != a.key {
		http.Error(w, "Unauthorized", 401)
		return false
	}
	if r.Method != "POST" && r.Method != "GET" {
		http.Error(w, "Method not allowed", 405)
		return false
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	return true
}
func decodeBody(w http.ResponseWriter, r *http.Request, d any) bool {
	if r.Method != "POST" {
		http.Error(w, "POST required", 405)
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	if e := json.NewDecoder(r.Body).Decode(d); e != nil {
		jsonError(w, 400, "请求数据无效: "+e.Error())
		return false
	}
	return true
}
func jsonOut(w http.ResponseWriter, x any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(x)
}
func jsonError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
func newToken() string {
	b := make([]byte, 20)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func (a *AppServer) apiInfo(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	home, _ := os.UserHomeDir()
	console := ""
	for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
		if root == "" {
			continue
		}
		path := filepath.Join(root, "Autodesk", "AutoCAD 2014", "accoreconsole.exe")
		if _, e := os.Stat(path); e == nil {
			console = path
			break
		}
	}
	desktop := filepath.Join(home, "Desktop")
	output := filepath.Join(home, "Documents", "CDRP_OUTPUT")
	jsonOut(w, map[string]any{"console": console, "desktop": desktop, "output": output, "version": "0.1.4-EXE-TEST", "log_dir": taskLogRoot(), "os": runtime.GOOS, "python_required": false, "ansi_code_page": activeANSI(), "autocad_required": true})
}
func resolveShortcut(path string) (string, error) {
	if !strings.EqualFold(filepath.Ext(path), ".lnk") {
		return path, nil
	}
	if runtime.GOOS != "windows" {
		return "", errors.New("Windows 快捷方式只支持 Windows")
	}
	quote := strings.ReplaceAll(path, "'", "''")
	script := "[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false; $w=New-Object -ComObject WScript.Shell; $w.CreateShortcut('" + quote + "').TargetPath"
	u := utf16.Encode([]rune(script))
	buffer := make([]byte, 0, len(u)*2)
	for _, v := range u {
		buffer = append(buffer, byte(v), byte(v>>8))
	}
	arg := base64.StdEncoding.EncodeToString(buffer)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, e := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", arg).CombinedOutput()
	if e != nil {
		return "", fmt.Errorf("快捷方式读取失败: %s", trimStr(string(out), 200))
	}
	got := strings.TrimSpace(strings.TrimPrefix(string(out), "\xef\xbb\xbf"))
	if _, e = os.Stat(got); e != nil {
		return "", errors.New("快捷方式目标不存在: " + got)
	}
	return got, nil
}
func cleanUserPath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.Trim(p, "\"'")
	return os.ExpandEnv(p)
}
func (a *AppServer) apiAdd(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	var req struct {
		Path      string `json:"path"`
		Recursive bool   `json:"recursive"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	a.mu.Lock()
	busy := a.busy
	a.mu.Unlock()
	if busy {
		jsonError(w, 409, "任务进行中，暂不允许更改文件清单")
		return
	}
	p := cleanUserPath(req.Path)
	if p == "" {
		jsonError(w, 400, "请填写文件或文件夹路径")
		return
	}
	var e error
	p, e = resolveShortcut(p)
	if e != nil {
		jsonError(w, 400, e.Error())
		return
	}
	p, e = filepath.Abs(p)
	if e != nil {
		jsonError(w, 400, e.Error())
		return
	}
	st, e := os.Stat(p)
	if e != nil {
		jsonError(w, 400, "路径无效: "+e.Error())
		return
	}
	candidates := []string{}
	if st.IsDir() {
		candidates, e = discoverDWG(p, req.Recursive)
	} else if safeDWG(p) || verifiedCopyFilename.MatchString(filepath.Base(p)) {
		candidates = []string{p}
	} else {
		jsonError(w, 400, "请选择 DWG 文件或文件夹")
		return
	}
	if e != nil {
		jsonError(w, 400, e.Error())
		return
	}
	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		jsonError(w, 409, "扫描任务已开始，请结束任务后重新添加文件")
		return
	}
	for _, f := range candidates {
		a.files[pathKey(f)] = f
	}
	a.plans = nil
	a.planSignature = ""
	a.state.Token = ""
	a.state.ScanToken = ""
	a.drawingScans = nil
	total := len(a.files)
	a.mu.Unlock()
	jsonOut(w, map[string]any{"added": len(candidates), "total": total, "resolved": p})
}
func (a *AppServer) apiList(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	a.mu.Lock()
	list := make([]string, 0, len(a.files))
	for _, f := range a.files {
		list = append(list, f)
	}
	a.mu.Unlock()
	sort.Strings(list)
	jsonOut(w, map[string]any{"files": list})
}
func (a *AppServer) apiDelete(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	var req struct {
		Paths []string `json:"paths"`
		All   bool     `json:"all"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.busy {
		jsonError(w, 409, "任务运行中无法修改清单")
		return
	}
	if req.All {
		a.files = map[string]string{}
	} else {
		for _, p := range req.Paths {
			delete(a.files, pathKey(p))
		}
	}
	a.plans = nil
	a.planSignature = ""
	a.state.Token = ""
	a.state.ScanToken = ""
	a.drawingScans = nil
	jsonOut(w, map[string]any{"ok": true, "total": len(a.files)})
}
func (a *AppServer) apiDirs(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	p := cleanUserPath(r.URL.Query().Get("path"))
	if p == "" {
		p, _ = os.UserHomeDir()
	}
	p, e := filepath.Abs(p)
	if e != nil {
		jsonError(w, 400, e.Error())
		return
	}
	entries, e := os.ReadDir(p)
	if e != nil {
		jsonError(w, 400, "无法读取文件夹: "+e.Error())
		return
	}
	folders := []string{}
	shortcuts := []string{}
	drawings := []string{}
	for _, entry := range entries {
		if entry.IsDir() {
			folders = append(folders, entry.Name())
		}
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".lnk") {
			shortcuts = append(shortcuts, entry.Name())
		}
	}
	if r.URL.Query().Get("drawings") == "1" {
		for _, entry := range entries {
			if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".dwg") {
				drawings = append(drawings, entry.Name())
			}
		}
		sort.Strings(drawings)
	}
	sort.Strings(folders)
	sort.Strings(shortcuts)
	parent := filepath.Dir(p)
	jsonOut(w, map[string]any{"path": p, "parent": parent, "folders": folders, "shortcuts": shortcuts, "drawings": drawings})
}
func (a *AppServer) apiPrepare(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	var req RequestPlan
	if !decodeBody(w, r, &req) {
		return
	}
	if len(req.Files) == 0 || len(req.Files) > 50000 {
		jsonError(w, 400, "至少选择 1 张 DWG，最多 50000 张")
		return
	}
	if req.Options.XrefReport && (strings.TrimSpace(req.FontRules) != "" || len(req.TextRules) > 0 || req.Options.Width != 1 || req.Options.XrefOldPath != "" || req.Options.XrefSelector != "" || len(req.Options.XrefChoices) > 0) {
		jsonError(w, 400, "M04 扫描只读取外参，选择图框后请直接确认生成副本")
		return
	}
	fontRules, e := parseFontRules(req.FontRules)
	if e != nil {
		jsonError(w, 400, e.Error())
		return
	}
	if e = validateTextRules(req.TextRules); e != nil {
		jsonError(w, 400, e.Error())
		return
	}
	if strings.TrimSpace(req.Options.XrefOldPath) != "" && strings.TrimSpace(req.Options.ExpectedFrame) == "" {
		jsonError(w, 400, "指定图框 A 后必须指定图框 B 的完整路径")
		return
	}
	if req.Options.Width < .01 || req.Options.Width > 100 {
		jsonError(w, 400, "宽度系数倍率必须在 0.01 到 100 之间")
		return
	}
	if !strings.EqualFold(filepath.Base(req.Console), "accoreconsole.exe") {
		jsonError(w, 400, "请选择 AutoCAD 2014 的 accoreconsole.exe")
		return
	}
	if _, e = os.Stat(req.Console); e != nil {
		jsonError(w, 400, "找不到 Core Console: "+e.Error())
		return
	}
	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		jsonError(w, 409, "任务仍在运行")
		return
	}
	for _, p := range req.Files {
		if _, exists := a.files[pathKey(p)]; !exists {
			a.mu.Unlock()
			jsonError(w, 400, "文件不在已添加清单中: "+p)
			return
		}
	}
	signature, sigErr := planSignature(req)
	if sigErr != nil {
		a.mu.Unlock()
		jsonError(w, 400, sigErr.Error())
		return
	}
	a.planSignature = signature
	a.busy = true
	a.plans = nil
	a.drawingScans = nil
	a.expectedFrame = req.Options.ExpectedFrame
	a.console = req.Console
	a.state = JobState{Phase: "scanning", Total: len(req.Files), Previews: []Preview{}, Results: []ResultRow{}, Current: "准备扫描"}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.mu.Unlock()
	go a.doPrepare(ctx, req, fontRules)
	jsonOut(w, map[string]any{"started": true})
}
func (a *AppServer) doPrepare(ctx context.Context, req RequestPlan, fs []FontRule) {
	if req.Options.XrefReport || len(req.Options.XrefChoices) > 0 || req.Options.XrefOldPath != "" {
		jobCtx, cleanup, err := withXrefReport(ctx, req.Console, a.core)
		if err != nil {
			a.endJobFailure(err)
			return
		}
		defer cleanup()
		ctx = jobCtx
	}
	plans := []Plan{}
	views := []Preview{}
	failures := []ResultRow{}
	totalChanges, unsup, totalXrefs, warningCount := 0, 0, 0, 0
	for i, file := range req.Files {
		a.mu.Lock()
		a.state.Progress = i
		a.state.Current = file
		a.mu.Unlock()
		if e := ctx.Err(); e != nil {
			failures = append(failures, ResultRow{Source: file, Status: "CANCELED", Note: e.Error()})
			break
		}
		scan, e := scanFile(ctx, req.Console, file, a.core)
		if e != nil {
			failures = append(failures, ResultRow{Source: file, Status: "SCAN_FAILED", Note: e.Error()})
			views = append(views, Preview{Source: file, Status: "SCAN_FAILED", Warnings: []string{e.Error()}})
			continue
		}
		plan, e := makePlan(scan, fs, req.TextRules, req.Options)
		if e != nil {
			failures = append(failures, ResultRow{Source: file, Status: "PLAN_FAILED", Note: e.Error()})
			views = append(views, Preview{Source: file, Status: "PLAN_FAILED", Warnings: []string{e.Error()}})
			continue
		}
		plans = append(plans, plan)
		totalChanges += len(plan.Changes)
		unsup += len(scan.Unsupported)
		totalXrefs += len(scan.Xrefs)
		warningCount += len(plan.Warnings)
		status := "NO_CHANGE"
		if len(plan.Changes) > 0 {
			status = "PLANNED"
		}
		view := previewForPlan(plan, status, req.Options.ExpectedFrame)
		views = append(views, view)
	}
	a.mu.Lock()
	a.plans = plans
	a.state.Previews = views
	a.state.Results = failures
	a.state.Changed = totalChanges
	a.state.Unsupported = unsup
	a.state.Xrefs = totalXrefs
	a.state.Warnings = warningCount
	a.state.Scanned = len(plans)
	a.state.Progress = len(req.Files)
	a.state.Current = ""
	a.busy = false
	a.cancel = nil
	if ctx.Err() != nil {
		a.state.Phase = "canceled"
		a.state.Error = "任务已取消，不能执行未完成的预览"
		a.state.Token = ""
		a.plans = nil
	} else if len(plans) == 0 {
		a.state.Phase = "failed"
		a.state.Error = "所有 DWG 扫描失败，未生成修复计划"
	} else {
		a.state.Phase = "preview"
		if req.Options.XrefReport {
			a.drawingScans = make(map[string]Scan, len(plans))
			for _, plan := range plans {
				a.drawingScans[pathKey(plan.Scan.Source)] = plan.Scan
			}
			a.state.ScanToken = newToken()
			a.plans = nil
		} else {
			a.state.Token = newToken()
		}
	}
	a.mu.Unlock()
}
func previewForPlan(plan Plan, status, expectedFrame string) Preview {
	scan := plan.Scan
	return Preview{Source: scan.Source, Status: status, Changes: plan.Changes, ChangeCount: len(plan.Changes),
		Warnings: plan.Warnings, Xrefs: scan.Xrefs, Styles: scan.Styles, Candidates: scan.Candidates,
		Unsupported: scan.Unsupported, Risks: plotRisks(scan, expectedFrame),
		PlotStyleMode: scan.PlotStyleMode, PlotLayouts: scan.PlotLayouts, ModelFrames: scan.ModelFrames, FrameError: scan.FrameError}
}

func (a *AppServer) apiReplan(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	var req struct {
		ScanToken string      `json:"scan_token"`
		Config    RequestPlan `json:"config"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	config := req.Config
	if len(config.Files) == 0 || config.Options.XrefReport ||
		len(config.Options.XrefChoices) > 0 || config.Options.XrefOldPath != "" {
		jsonError(w, 400, "请选择图纸并填写文字或字体规则")
		return
	}
	fonts, err := parseFontRules(config.FontRules)
	if err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	if err = validateTextRules(config.TextRules); err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	signature, err := planSignature(config)
	if err != nil {
		jsonError(w, 400, err.Error())
		return
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.busy || req.ScanToken == "" || req.ScanToken != a.state.ScanToken ||
		pathKey(config.Console) != pathKey(a.console) {
		jsonError(w, 409, "没有匹配的图纸扫描结果，请先只读扫描")
		return
	}
	selected := make(map[string]Plan, len(config.Files))
	var plans []Plan
	total := 0
	for _, file := range config.Files {
		key := pathKey(file)
		if _, exists := selected[key]; exists {
			continue
		}
		scan, ok := a.drawingScans[key]
		if !ok {
			jsonError(w, 409, "所选图纸没有成功的扫描结果："+file)
			return
		}
		plan, err := makePlan(scan, fonts, config.TextRules, config.Options)
		if err != nil {
			jsonError(w, 400, file+"："+err.Error())
			return
		}
		selected[key] = plan
		plans = append(plans, plan)
		total += len(plan.Changes)
	}
	views := append([]Preview(nil), a.state.Previews...)
	for i, view := range views {
		key := pathKey(view.Source)
		if plan, ok := selected[key]; ok {
			status := "NO_CHANGE"
			if len(plan.Changes) > 0 {
				status = "PLANNED"
			}
			views[i] = previewForPlan(plan, status, config.Options.ExpectedFrame)
		} else if scan, ok := a.drawingScans[key]; ok {
			views[i] = previewForPlan(Plan{Scan: scan}, "NO_CHANGE", "")
		}
	}
	a.plans = plans
	a.planSignature = signature
	a.state.Previews = views
	a.state.Changed = total
	a.state.Phase = "preview"
	a.state.Token = newToken()
	a.state.Error = ""
	a.state.Current = ""
	jsonOut(w, map[string]bool{"started": true})
}

func (a *AppServer) apiApply(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	var req RequestApply
	if !decodeBody(w, r, &req) {
		return
	}
	if req.Confirm != "EXECUTE_COPIES" {
		jsonError(w, 400, "执行前必须确认只生成修复副本")
		return
	}
	outputInput := cleanUserPath(req.Output)
	if outputInput == "" {
		if !req.Config.Options.XrefReport {
			jsonError(w, 400, "请指定独立输出目录")
			return
		}
		outputInput = taskLogRoot()
	}
	output, e := filepath.Abs(outputInput)
	if e != nil {
		jsonError(w, 400, e.Error())
		return
	}
	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		jsonError(w, 409, "已有任务运行")
		return
	}
	var plans []Plan
	if req.Config.Options.XrefReport {
		if req.ScanToken == "" || req.ScanToken != a.state.ScanToken ||
			pathKey(req.Config.Console) != pathKey(a.console) {
			a.mu.Unlock()
			jsonError(w, 409, "没有匹配的 M04 扫描结果，请扫描所选图纸的外参")
			return
		}
		var err error
		plans, err = planScannedXrefs(req.Config, a.drawingScans)
		if err != nil {
			a.mu.Unlock()
			jsonError(w, 400, err.Error())
			return
		}
		a.expectedFrame = req.Config.Options.ExpectedFrame
		if strings.Contains(a.expectedFrame, "\n") {
			a.expectedFrame = ""
		}
	} else {
		actualSignature, errSign := planSignature(req.Config)
		if errSign != nil || actualSignature != a.planSignature {
			a.mu.Unlock()
			jsonError(w, 409, "文件选择或替换规则已变更，请重新扫描预览")
			return
		}
		if req.Token == "" || req.Token != a.state.Token || a.state.Phase != "preview" {
			a.mu.Unlock()
			jsonError(w, 409, "当前没有有效预览，请重新扫描")
			return
		}
		plans = append([]Plan(nil), a.plans...)
	}
	if len(plans) == 0 {
		a.mu.Unlock()
		jsonError(w, 400, "没有可执行计划")
		return
	}
	a.busy = true
	a.state.Phase = "applying"
	a.state.Total = len(plans)
	a.state.Progress = 0
	a.state.Current = "准备执行"
	a.state.Token = ""
	a.planSignature = ""
	a.plans = nil
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	console := a.console
	core := a.core
	a.mu.Unlock()
	go a.doApply(ctx, console, core, output, plans)
	jsonOut(w, map[string]any{"started": true, "output": output})
}

// Use only the first scan's verified catalog. applyPlan checks its source
// checksum immediately before writing and reopens the result after saving.
func planScannedXrefs(req RequestPlan, scans map[string]Scan) ([]Plan, error) {
	choices := req.Options.XrefChoices
	var targets []string
	seenTargets := make(map[string]bool)
	for _, line := range strings.Split(req.Options.ExpectedFrame, "\n") {
		target := cleanUserPath(line)
		if target == "" {
			continue
		}
		if !filepath.IsAbs(target) || !strings.EqualFold(filepath.Ext(target), ".dwg") {
			return nil, fmt.Errorf("新图框 B 必须使用完整 DWG 路径：%s", target)
		}
		if key := pathKey(target); !seenTargets[key] {
			seenTargets[key] = true
			targets = append(targets, target)
		}
	}
	if len(choices) == 0 || len(targets) == 0 {
		return nil, errors.New("请勾选已扫描的外参，并指定新图框 B 的完整 DWG 路径")
	}
	selected := make(map[string]bool, len(req.Files))
	for _, file := range req.Files {
		selected[pathKey(file)] = true
	}
	byDrawing := make(map[string][]XrefChoice)
	var order []string
	for _, choice := range choices {
		key := pathKey(choice.Source)
		if !selected[key] || !scans[key].XrefReported {
			return nil, fmt.Errorf("图纸没有有效的外参扫描记录：%s", choice.Source)
		}
		if len(byDrawing[key]) == 0 {
			order = append(order, key)
		}
		byDrawing[key] = append(byDrawing[key], choice)
	}
	plans := make([]Plan, 0, len(order))
	for _, key := range order {
		options := Options{Width: 1, ExpectedFrame: targets[0], FrameCandidates: targets, XrefReport: true, XrefChoices: byDrawing[key]}
		plan, err := makePlan(scans[key], nil, nil, options)
		if err != nil {
			return nil, fmt.Errorf("%s：%w", scans[key].Source, err)
		}
		plans = append(plans, plan)
	}
	return plans, nil
}

func (a *AppServer) endJobFailure(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.busy = false
	a.cancel = nil
	a.state.Phase = "failed"
	a.state.Current = ""
	a.state.Error = err.Error()
}

func (a *AppServer) doApply(ctx context.Context, console, core, out string, plans []Plan) {
	for _, p := range plans {
		if p.Scan.XrefReported && hasXrefChange(p.Changes) {
			jobCtx, cleanup, err := withXrefReport(ctx, console, core)
			if err != nil {
				a.endJobFailure(err)
				return
			}
			defer cleanup()
			ctx = jobCtx
			break
		}
	}
	a.mu.Lock()
	rows := append([]ResultRow(nil), a.state.Results...)
	a.mu.Unlock()
	for i, p := range plans {
		a.mu.Lock()
		a.state.Progress = i
		a.state.Current = p.Scan.Source
		a.mu.Unlock()
		if e := ctx.Err(); e != nil {
			rows = append(rows, ResultRow{Source: p.Scan.Source, Status: "CANCELED", Note: e.Error()})
			break
		}
		if len(p.Changes) == 0 {
			rows = append(rows, ResultRow{Source: p.Scan.Source, Status: "NO_CHANGE", Note: "没有需要修改的对象"})
			continue
		}
		dst, e := applyPlan(ctx, console, core, out, &p)
		if e != nil {
			rows = append(rows, ResultRow{Source: p.Scan.Source, Status: "NEEDS_REVIEW", Output: dst, Count: len(p.Changes), Note: e.Error()})
		} else if len(p.Changes) == 0 && len(p.SkippedXrefs) > 0 {
			rows = append(rows, ResultRow{Source: p.Scan.Source, Status: "NO_CHANGE", Note: "保留原参照路径：\n" + strings.Join(p.SkippedXrefs, "\n")})
		} else if p.Scan.XrefReported && hasXrefChange(p.Changes) {
			var verified []string
			for _, change := range p.Changes {
				if change.Kind == "XREF" {
					verified = append(verified, change.Name+" → "+change.New)
				}
			}
			note := "重开验证通过，Found At：\n" + strings.Join(verified, "\n")
			if len(p.SkippedXrefs) > 0 {
				note += "\n保留原参照路径：\n" + strings.Join(p.SkippedXrefs, "\n")
			}
			rows = append(rows, ResultRow{Source: p.Scan.Source, Status: "XREF_LOAD_VERIFIED", Output: dst, Count: len(p.Changes), Note: note, ModelFrames: p.VerifiedFrames, FrameError: p.FrameError, FrameChecksum: p.VerifiedChecksum})
		} else {
			rows = append(rows, ResultRow{Source: p.Scan.Source, Status: "POSTSCAN_PASSED_NOT_CAD_ACCEPTED", Output: dst, Count: len(p.Changes), Note: "已回读字段核对；仍需 AutoCAD 图形与打印实机复查"})
		}
	}
	os.MkdirAll(out, 0755)
	timestamp := time.Now().Format("20060102_150405")
	summary := filepath.Join(out, "CDRP_RESULTS_"+timestamp+".csv")
	csvRows := [][]string{}
	for _, row := range rows {
		csvRows = append(csvRows, []string{row.Source, row.Status, row.Output, fmt.Sprint(row.Count), row.Note})
	}
	e := saveSummaryCSV(summary, csvRows)
	a.mu.Lock()
	a.state.Phase = "done"
	if ctx.Err() != nil {
		a.state.Phase = "canceled"
	}
	a.state.Results = rows
	a.state.Progress = min(len(rows), len(plans))
	a.state.Current = "报告: " + summary
	if e != nil {
		a.state.Error = "CSV 报告保存失败: " + e.Error()
	}
	a.busy = false
	a.cancel = nil
	a.mu.Unlock()
}
func (a *AppServer) apiStatus(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	a.mu.Lock()
	state := a.state
	a.mu.Unlock()
	jsonOut(w, state)
}
func (a *AppServer) apiCancel(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	if r.Method != "POST" {
		http.Error(w, "POST only", 405)
		return
	}
	a.mu.Lock()
	if a.cancel != nil {
		a.cancel()
	}
	a.mu.Unlock()
	jsonOut(w, map[string]bool{"ok": true})
}
func (a *AppServer) apiExport(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	a.mu.Lock()
	views := append([]Preview(nil), a.state.Previews...)
	a.mu.Unlock()
	if len(views) == 0 {
		jsonError(w, 400, "请先执行扫描预览")
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="CDRP_M06_PREFLIGHT.csv"`)
	w.Write([]byte{0xef, 0xbb, 0xbf})
	writer := csv.NewWriter(w)
	writer.Write([]string{"DWG", "出图状态", "计划修改数", "XREF 数", "未支持对象数", "风险详情"})
	for _, v := range views {
		writer.Write([]string{v.Source, "PLOT_NOT_RELEASED", fmt.Sprint(v.ChangeCount), fmt.Sprint(len(v.Xrefs)), fmt.Sprint(len(v.Unsupported)), strings.Join(v.Risks, " | ")})
	}
	writer.Flush()
}
func (a *AppServer) apiExit(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	if r.Method != "POST" {
		http.Error(w, "POST only", 405)
		return
	}
	a.mu.Lock()
	busy := a.busy
	a.mu.Unlock()
	if busy {
		jsonError(w, 409, "任务执行中，请先取消任务")
		return
	}
	jsonOut(w, map[string]bool{"ok": true})
	go func() { time.Sleep(250 * time.Millisecond); close(a.exitCh) }()
}

func planSignature(config RequestPlan) (string, error) {
	// Stable JSON encoding of the entire scanned configuration, including selected files.
	bytes, err := json.Marshal(config)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(bytes)
	return hex.EncodeToString(hash[:]), nil
}

// An optional interactive AutoCAD full-GUI module. Never execute via Core Console.
func (a *AppServer) apiM06Script(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	if r.Method != "GET" {
		http.Error(w, "GET only", 405)
		return
	}
	var asset, filename string
	switch r.URL.Query().Get("mode") {
	case "", "layouts":
		asset, filename = "m06_layout_pdf.lsp", "CDRP_2014_M06_PLOT_LAYOUTS_TEST.lsp"
	case "advanced":
		asset, filename = "m06_advanced_2018.lsp", "CDRP_2018_M06_ADVANCED_TEST.lsp"
	default:
		jsonError(w, 400, "未知 M06 下载模式")
		return
	}
	data, e := assets.ReadFile(asset)
	if e != nil {
		jsonError(w, 500, "M06 源码未嵌入")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=us-ascii")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Write(data)
}

func (a *AppServer) apiM06Frame(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	base := r.URL.Query().Get("base")
	sizes := map[string][2]int{"A0": {1189, 841}, "A1": {841, 594}, "A2": {594, 420}, "A3": {420, 297}}
	size, known := sizes[base]
	quarters, err := strconv.Atoi(r.URL.Query().Get("quarters"))
	if !known || err != nil || quarters < 0 || quarters > 8 {
		jsonError(w, http.StatusBadRequest, "请选择 A0 至 A3 及 0 至 2 倍加长档位")
		return
	}
	length := float64(size[0]*(4+quarters)) / 4
	short := size[1]
	lengthText := strconv.FormatFloat(length, 'f', -1, 64)
	data, err := assets.ReadFile("m06_frame_template.dxf")
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "图框模板未嵌入")
		return
	}
	filename := fmt.Sprintf("CDRP_%s_%sx%dmm.dxf", base, lengthText, short)
	w.Header().Set("Content-Type", "application/dxf")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	fmt.Fprint(w, strings.NewReplacer("98765.125", lengthText, "87654.375", strconv.Itoa(short)).Replace(string(data)))
}
