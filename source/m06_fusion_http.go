package main

import (
	"bytes"
	"net/http"
	"strings"
)

// M06 fusion is a read-only sheet manifest. It never invokes AutoCAD,
// modifies a DWG, or dispatches a print job.
func (a *AppServer) apiM06FusionPlan(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	if r.Method != "POST" {
		jsonError(w, 405, "POST only")
		return
	}
	var opts M06FusionOptions
	if !decodeBody(w, r, &opts) {
		return
	}
	if len(opts.Sources) == 0 || len(opts.Sources) > 100 {
		jsonError(w, 400, "必须选择 1—100 张已导入的 DWG")
		return
	}
	if len(opts.PC3) > 255 || len(opts.PlotStyle) > 255 {
		jsonError(w, 400, "PC3/CTB 名称太长")
		return
	}
	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		jsonError(w, 409, "当前有 CAD 任务运行，不执行预检")
		return
	}
	audits := make([]L5MeasureAudit, 0, len(opts.Sources))
	sources := make([]string, 0, len(opts.Sources))
	seen := map[string]bool{}
	for _, source := range opts.Sources {
		file, ok := a.files[pathKey(source)]
		if !ok || !strings.EqualFold(pathKey(source), pathKey(file)) || seen[pathKey(file)] {
			a.mu.Unlock()
			jsonError(w, 400, "请求中存在未导入或重复的 DWG 文件")
			return
		}
		seen[pathKey(file)] = true
		sources = append(sources, file)
		if audit, exists := a.l5Audits[pathKey(file)]; exists {
			audits = append(audits, audit)
		}
	}
	a.busy = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.busy = false
		a.mu.Unlock()
	}()
	for _, audit := range audits {
		if err := checkNoDWGLock(audit.Source); err != nil {
			jsonError(w, 409, "DWG 当前打开或存在锁文件，不能使用缓存测量: "+audit.Source)
			return
		}
		hash, err := shaFile(audit.Source)
		if err != nil || hash != audit.SourceSHA256 {
			jsonError(w, 409, "DWG 已改变或无法读取，必须重新测量: "+audit.Source)
			return
		}
	}
	report := m06BuildManifest(audits, sources, opts)
	for _, audit := range audits {
		if err := checkNoDWGLock(audit.Source); err != nil {
			jsonError(w, 409, "出图预检期间 DWG 被打开，报告作废: "+audit.Source)
			return
		}
		hash, err := shaFile(audit.Source)
		if err != nil || hash != audit.SourceSHA256 {
			jsonError(w, 409, "出图预检过程中源 DWG 变化，报告作废: "+audit.Source)
			return
		}
	}
	if r.URL.Query().Get("format") == "csv" {
		var out bytes.Buffer
		if err := m06WriteCSV(&out, report); err != nil {
			jsonError(w, 500, err.Error())
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="CDRP_M06_FUSION_READONLY.csv"`)
		w.Write([]byte{0xEF, 0xBB, 0xBF})
		w.Write(out.Bytes())
		return
	}
	jsonOut(w, report)
}
