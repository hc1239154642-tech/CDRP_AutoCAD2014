package main

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// Existing-PDF cross-audit only. It cannot print, mutate DWGs, or approve provenance.
func (a *AppServer) apiM06CrossAudit(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	var req M06CrossRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if len(req.Sources) < 1 || len(req.Sources) > 100 ||
		len(req.PC3) > 255 || len(req.PlotStyle) > 255 ||
		strings.TrimSpace(req.OutputDir) == "" {
		jsonError(w, http.StatusBadRequest, "请选中 DWG、出图参数及已有 PDF 所在目录")
		return
	}

	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		jsonError(w, http.StatusConflict, "CAD 任务尚在执行，PDF 交叉校核暂不启动")
		return
	}
	audits := make([]L5MeasureAudit, 0, len(req.Sources))
	sources := make([]string, 0, len(req.Sources))
	seen := map[string]bool{}
	for _, selected := range req.Sources {
		file, ok := a.files[pathKey(selected)]
		if !ok || seen[pathKey(file)] {
			a.mu.Unlock()
			jsonError(w, http.StatusBadRequest, "DWG 不在导入清单中或重复")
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
			jsonError(w, http.StatusConflict, "DWG 当前打开或存在锁文件，不能使用缓存测量: "+audit.Source)
			return
		}
		hash, err := shaFile(audit.Source)
		if err != nil || !strings.EqualFold(hash, audit.SourceSHA256) {
			jsonError(w, http.StatusConflict, "DWG 已更改，请重新测量: "+audit.Source)
			return
		}
	}
	manifest := m06BuildManifest(audits, sources, req.M06FusionOptions)
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	report, err := m06CrossAudit(ctx, manifest, strings.TrimSpace(req.OutputDir))
	if err != nil {
		if ctx.Err() != nil {
			jsonError(w, http.StatusGatewayTimeout, "PDF 校核超时/中止")
			return
		}
		jsonError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	for _, audit := range audits {
		if err := checkNoDWGLock(audit.Source); err != nil {
			jsonError(w, http.StatusConflict, "PDF 校核期间 DWG 被打开，报告作废: "+audit.Source)
			return
		}
		hash, hashErr := shaFile(audit.Source)
		if hashErr != nil || !strings.EqualFold(hash, audit.SourceSHA256) {
			jsonError(w, http.StatusConflict, "PDF 校核完成后源 DWG 已变化，报告作废: "+audit.Source)
			return
		}
	}
	if report.Approved != 0 || report.PrintCalls != 0 {
		jsonError(w, http.StatusInternalServerError, "PDF 交叉校核意外返回审批/打印权限；报告已拒绝")
		return
	}
	jsonOut(w, report)
}
