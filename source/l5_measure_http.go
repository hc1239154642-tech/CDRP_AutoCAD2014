package main

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// apiL5Measure performs a single read-only L5 pass against an exclusive,
// hash-verified sibling snapshot. It never grants M04 write or M06 print rights.
func (a *AppServer) apiL5Measure(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	var req struct {
		Console string `json:"console"`
		Source  string `json:"source"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	source := strings.Trim(strings.TrimSpace(req.Source), "\"'")
	console := strings.Trim(strings.TrimSpace(req.Console), "\"'")
	if source == "" || console == "" {
		jsonError(w, http.StatusBadRequest, "必须指定已导入的 DWG 和 AutoCAD Core Console 完整路径")
		return
	}
	sourceAbs, err := filepath.Abs(source)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "DWG 路径无效: "+err.Error())
		return
	}
	consoleAbs, err := filepath.Abs(console)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "Core Console 路径无效: "+err.Error())
		return
	}
	if !strings.EqualFold(filepath.Base(consoleAbs), "accoreconsole.exe") {
		jsonError(w, http.StatusBadRequest, "L5 只接受 AutoCAD 安装目录中的 accoreconsole.exe，不会直接启动 acad.exe")
		return
	}
	consoleInfo, err := os.Stat(consoleAbs)
	if err != nil || !consoleInfo.Mode().IsRegular() {
		jsonError(w, http.StatusBadRequest, "找不到有效的 accoreconsole.exe")
		return
	}

	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		jsonError(w, http.StatusConflict, "另一个 CAD 任务正在运行；请先完成或取消")
		return
	}
	file, ok := a.files[pathKey(sourceAbs)]
	core := a.l5core
	if !ok || pathKey(file) != pathKey(sourceAbs) {
		a.mu.Unlock()
		jsonError(w, http.StatusBadRequest, "仅允许测量已经导入清单的 DWG")
		return
	}
	if core == "" {
		a.mu.Unlock()
		jsonError(w, http.StatusServiceUnavailable, "当前程序没有嵌入 L5 测量核心；未执行")
		return
	}
	coreInfo, err := os.Stat(core)
	if err != nil || !coreInfo.Mode().IsRegular() {
		a.mu.Unlock()
		jsonError(w, http.StatusServiceUnavailable, "L5 测量核心文件缺失或无效；未执行")
		return
	}
	if _, exists := a.l5Audits[pathKey(file)]; !exists && len(a.l5Audits) >= 20 {
		a.mu.Unlock()
		jsonError(w, http.StatusTooManyRequests, "本次会话只保留 20 份测量证据；请重启程序后继续，避免覆盖既有证据")
		return
	}
	a.busy = true
	a.mu.Unlock()

	defer func() {
		a.mu.Lock()
		a.busy = false
		a.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(r.Context(), 195*time.Second)
	defer cancel()
	audit, err := measureFile(ctx, consoleAbs, file, core)
	if err != nil {
		jsonError(w, http.StatusUnprocessableEntity, "L5 只读测量失败（没有生成可用几何证据）: "+err.Error())
		return
	}
	if audit.GeometryApproved || audit.M04WriteAllowed || audit.M06PrintAllowed {
		jsonError(w, http.StatusInternalServerError, "L5 只读测量返回了越权能力标志；结果已拒绝")
		return
	}
	if current, hashErr := shaFile(file); hashErr != nil || current != audit.SourceSHA256 {
		jsonError(w, http.StatusConflict, "测量完成后原 DWG 已变化或无法复核；本次测量证据已丢弃")
		return
	}
	a.mu.Lock()
	if a.l5Audits == nil {
		a.l5Audits = map[string]L5MeasureAudit{}
	}
	a.l5Audits[pathKey(file)] = audit
	a.mu.Unlock()
	jsonOut(w, audit)
}
