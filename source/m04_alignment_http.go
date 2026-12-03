package main

import (
	"fmt"
	"net/http"
	"strings"
)

type M04MeasuredFile struct {
	Source       string   `json:"source"`
	SourceSHA256 string   `json:"source_sha256"`
	LocalBlocks  []string `json:"local_blocks"`
	FrameInserts []string `json:"frame_inserts"`
}

func (a *AppServer) apiM04Measured(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	if r.Method != "GET" {
		jsonError(w, 405, "GET only")
		return
	}
	a.mu.Lock()
	audits := make([]L5MeasureAudit, 0, len(a.l5Audits))
	for _, audit := range a.l5Audits {
		if _, ok := a.files[pathKey(audit.Source)]; ok {
			audits = append(audits, audit)
		}
	}
	a.mu.Unlock()

	values := make([]M04MeasuredFile, 0, len(audits))
	for _, audit := range audits {
		current, err := shaFile(audit.Source)
		if err != nil || current != audit.SourceSHA256 {
			continue
		}
		item := M04MeasuredFile{Source: audit.Source, SourceSHA256: audit.SourceSHA256, LocalBlocks: []string{}, FrameInserts: []string{}}
		for _, block := range audit.Blocks {
			if block.Status == "SINGLE_RECTANGLE_CANDIDATE_UNVERIFIED" {
				item.LocalBlocks = append(item.LocalBlocks, block.Name)
			}
		}
		for _, insert := range audit.Inserts {
			if insert.Owner == "MODEL" || insert.Owner == "PAPER" {
				item.FrameInserts = append(item.FrameInserts, fmt.Sprintf("%s | %s | %s", insert.Handle, insert.Block, insert.Owner))
			}
		}
		values = append(values, item)
	}
	jsonOut(w, map[string]any{"mode": "READ_ONLY_MEASUREMENT_CACHE", "items": values})
}

func (a *AppServer) apiM04AlignPreview(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	var req M04AlignRequest
	if !decodeBody(w, r, &req) {
		return
	}
	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		jsonError(w, 409, "当前正在执行 CAD 任务，不执行 M04 预览")
		return
	}
	source, sourceOK := a.files[pathKey(req.Source)]
	target, targetOK := a.files[pathKey(req.Target)]
	sa, saOK := a.l5Audits[pathKey(req.Source)]
	ta, taOK := a.l5Audits[pathKey(req.Target)]
	a.mu.Unlock()
	if !sourceOK || !targetOK || !saOK || !taOK || !strings.EqualFold(sa.Source, source) || !strings.EqualFold(ta.Source, target) {
		jsonError(w, 409, "源图/目标图均须先在本次程序会话中完成原生只读测量，并仍存在于导入清单")
		return
	}
	if pathKey(source) == pathKey(target) {
		jsonError(w, 400, "源图和目标图不能是同一张 DWG")
		return
	}
	if req.SourceHandle == "" || req.TargetBlock == "" {
		jsonError(w, 400, "缺少源 INSERT Handle 或目标块名")
		return
	}
	hs, err := shaFile(source)
	if err != nil || hs != sa.SourceSHA256 {
		jsonError(w, 409, "源 DWG 已变化或无法校验，必须重新测量")
		return
	}
	ht, err := shaFile(target)
	if err != nil || ht != ta.SourceSHA256 {
		jsonError(w, 409, "目标 DWG 已变化或无法校验，必须重新测量")
		return
	}
	proposal, err := m04Calculate(sa, ta, req)
	if err != nil {
		jsonError(w, 422, "M04 几何证据不充分: "+err.Error())
		return
	}
	hs2, e1 := shaFile(source)
	ht2, e2 := shaFile(target)
	if e1 != nil || e2 != nil || hs2 != hs || ht2 != ht {
		jsonError(w, 409, "对齐计算过程中 DWG 已变化，预览作废")
		return
	}
	if proposal.M04WriteAllowed || proposal.M06PrintAllowed {
		jsonError(w, 500, "M04 预览意外返回写入/打印权限；结果已拒绝")
		return
	}
	jsonOut(w, proposal)
}
