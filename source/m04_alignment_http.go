package main

import (
	"fmt"
	"net/http"
	"strings"
)

type M04BlockOption struct {
	Name                string `json:"name"`
	Base                string `json:"base"`
	OutlineMin          string `json:"outline_min"`
	OutlineMax          string `json:"outline_max"`
	Status              string `json:"status"`
	RectangleCandidates int    `json:"rectangle_candidates"`
}
type M04InsertOption struct {
	Owner     string  `json:"owner"`
	Handle    string  `json:"handle"`
	Block     string  `json:"block"`
	OriginOCS string  `json:"origin_ocs"`
	ScaleX    float64 `json:"scale_x"`
	ScaleY    float64 `json:"scale_y"`
	ScaleZ    float64 `json:"scale_z"`
	Rotation  float64 `json:"rotation"`
	Normal    string  `json:"normal"`
	Status    string  `json:"status"`
}
type M04MeasuredFile struct {
	Source       string            `json:"source"`
	SourceSHA256 string            `json:"source_sha256"`
	Blocks       []M04BlockOption  `json:"blocks"`
	Inserts      []M04InsertOption `json:"inserts"`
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
		if err := checkNoDWGLock(audit.Source); err != nil {
			continue
		}
		current, err := shaFile(audit.Source)
		if err != nil || current != audit.SourceSHA256 {
			continue
		}
		item := M04MeasuredFile{Source: audit.Source, SourceSHA256: audit.SourceSHA256, Blocks: []M04BlockOption{}, Inserts: []M04InsertOption{}}
		for _, block := range audit.Blocks {
			item.Blocks = append(item.Blocks, M04BlockOption{block.Name, block.Base, block.OutlineMin, block.OutlineMax, block.Status, block.RectangleCandidates})
		}
		for _, insert := range audit.Inserts {
			if insert.Owner == "MODEL" || insert.Owner == "PAPER" {
				item.Inserts = append(item.Inserts, M04InsertOption{insert.Owner, insert.Handle, insert.Block, insert.OriginOCS, insert.ScaleX, insert.ScaleY, insert.ScaleZ, insert.Rotation, insert.Normal, insert.Status})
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
	a.busy = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.busy = false
		a.mu.Unlock()
	}()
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
	if err := checkNoDWGLock(source); err != nil {
		jsonError(w, 409, "源 DWG 当前打开或存在锁文件，无法保证磁盘版本与 CAD 文档一致: "+err.Error())
		return
	}
	if err := checkNoDWGLock(target); err != nil {
		jsonError(w, 409, "目标 DWG 当前打开或存在锁文件，无法保证磁盘版本与 CAD 文档一致: "+err.Error())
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
	if err := checkNoDWGLock(source); err != nil {
		jsonError(w, 409, "对齐计算期间源 DWG 被打开，预览作废")
		return
	}
	if err := checkNoDWGLock(target); err != nil {
		jsonError(w, 409, "对齐计算期间目标 DWG 被打开，预览作废")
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
