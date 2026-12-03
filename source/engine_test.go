package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFontRules(t *testing.T) {
	cases := []struct {
		s       string
		count   int
		wantErr bool
	}{
		{"MAIN:hztxt.shx=txt.shx\nBIG:hzbig.shx=gbcbig.shx", 2, false},
		{"#comment\n\nANY:old.shx=new.shx", 1, false},
		{"old.shx=new.ttf", 0, true},
		{"old.shx", 0, true},
		{"=target.shx", 0, true},
		{"old.shx=txt.shx\nold.shx=other.shx", 0, true},
	}
	for _, c := range cases {
		r, e := parseFontRules(c.s)
		if (e != nil) != c.wantErr || (!c.wantErr && len(r) != c.count) {
			t.Errorf("font %q got %d %v", c.s, len(r), e)
		}
	}
}
func TestTextRulesValidation(t *testing.T) {
	cases := []struct {
		rs  []TextRule
		err bool
	}{{[]TextRule{{"a", "b"}}, false}, {[]TextRule{{"", "x"}}, true}, {[]TextRule{{"a", "b"}, {"a", "c"}}, true}, {[]TextRule{{"a\r", "b"}}, true}, {[]TextRule{{"a", "b\t"}}, true}, {[]TextRule{{"第一行\n第二行", "一\n二"}}, false}}
	for i, c := range cases {
		e := validateTextRules(c.rs)
		if (e != nil) != c.err {
			t.Errorf("case %d %v", i, e)
		}
	}
}
func TestReplaceOnceDoesNotCascade(t *testing.T) {
	rs := []TextRule{{"施工图初版", "正式版"}, {"正式版", "最终版"}}
	got := replaceOnce("施工图初版", rs)
	if got != "正式版" {
		t.Fatal(got)
	}
}
func TestReplaceOnceLongestFirst(t *testing.T) {
	got := replaceOnce("AB", []TextRule{{"A", "a"}, {"AB", "b"}})
	if got != "b" {
		t.Fatal(got)
	}
}
func TestParseScan(t *testing.T) {
	raw := "STYLE\tS1\thztxt.shx\t\tMISSING_SHX\tNONE\tLOCAL\nXREF\tFRAME\t..\\\\图框\\\\A.dwg\tDIRECT\t4\nTEXT\tMODEL\t01\tTEXT\t旧项目\t1.000000000000\tTEXT\nUNSUPPORTED\tMODEL\t02\tAEC_OBJECT\nRESULT\tSCANNED\n"
	s, e := parseScan("sample.dwg", raw, "hash")
	if e != nil {
		t.Fatal(e)
	}
	if len(s.Styles) != 1 || len(s.Xrefs) != 1 || len(s.Texts) != 1 || len(s.Unsupported) != 1 {
		t.Fatalf("bad scan %+v", s)
	}
	if s.Texts[0].Text != "旧项目" {
		t.Fatal(s.Texts[0])
	}
}
func TestScanRequiresResult(t *testing.T) {
	if _, e := parseScan("x.dwg", "STYLE\tS\tF\t\tFOUND\tNONE\tLOCAL\n", "h"); e == nil {
		t.Fatal("accepted incomplete scan")
	}
}
func TestUnescapePath(t *testing.T) {
	x := unesc(`C:\\drawings\\a.dwg`)
	if x != `C:\drawings\a.dwg` {
		t.Fatal(x)
	}
}
func TestSimultaneousChangesAndWidth(t *testing.T) {
	s := Scan{Styles: []Style{}, Texts: []TextObject{{Owner: "MODEL", Handle: "A1", Kind: "TEXT", Text: "旧项目", Width: "0.800000000000"}}, Xrefs: []Xref{}}
	p, e := makePlan(s, nil, []TextRule{{"旧项目", "新项目"}}, Options{OnlyMissing: true, Model: true, Paper: true, Blocks: true, Width: 1.2})
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Changes) != 1 || p.Changes[0].New != "新项目" || p.Changes[0].NewWidth != "0.960000000000" {
		t.Fatalf("changes %+v", p.Changes)
	}
}
func TestNoBlockAttributeWhenDisabled(t *testing.T) {
	s := Scan{Texts: []TextObject{{Owner: "MODEL", Handle: "A1", Kind: "ATTRIB", Text: "旧", Width: ""}, {Owner: "BLOCK:myblock", Handle: "A2", Kind: "TEXT", Text: "旧"}, {Owner: "MODEL", Handle: "A3", Kind: "TEXT", Text: "旧"}}}
	p, _ := makePlan(s, nil, []TextRule{{"旧", "新"}}, Options{Model: true, Paper: true, Blocks: false, Width: 1})
	if len(p.Changes) != 1 || p.Changes[0].Name != "A3" {
		t.Fatalf("leaked block change %+v", p.Changes)
	}
}
func TestMtextNewline(t *testing.T) {
	s := Scan{Texts: []TextObject{{Owner: "MODEL", Handle: "A1", Kind: "MTEXT", Text: "旧"}}}
	p, e := makePlan(s, nil, []TextRule{{"旧", "第一行\n第二行"}}, Options{Model: true, Width: 1})
	if e != nil || len(p.Changes) != 1 || p.Changes[0].New != `第一行\P第二行` {
		t.Fatalf("%v %+v", e, p.Changes)
	}
}
func TestTextNewlineSkipped(t *testing.T) {
	s := Scan{Texts: []TextObject{{Owner: "MODEL", Handle: "A1", Kind: "TEXT", Text: "旧"}}}
	p, _ := makePlan(s, nil, []TextRule{{"旧", "甲\n乙"}}, Options{Model: true, Width: 1})
	if len(p.Changes) > 0 {
		t.Fatal("TEXT newlines accepted")
	}
}
func TestFormatMtextSkipped(t *testing.T) {
	s := Scan{Texts: []TextObject{{Owner: "MODEL", Handle: "A1", Kind: "MTEXT", Text: `{\fArial;旧}`}}}
	p, _ := makePlan(s, nil, []TextRule{{"旧", "新"}}, Options{Model: true, Width: 1})
	if len(p.Changes) > 0 {
		t.Fatal("formatting stripped")
	}
}
func TestFontAmbiguity(t *testing.T) {
	s := Scan{Styles: []Style{{Name: "A", Main: `C:\fonts\foo.shx`, MainStatus: "MISSING_SHX", Dependency: "LOCAL"}, {Name: "B", Main: `D:\fonts\foo.shx`, MainStatus: "MISSING_SHX", Dependency: "LOCAL"}}}
	f, _ := parseFontRules("foo.shx=txt.shx")
	p, _ := makePlan(s, f, nil, Options{Width: 1})
	if len(p.Changes) != 0 || len(p.Warnings) == 0 {
		t.Fatalf("ambiguous font was modified %+v", p)
	}
}
func TestFontExactMatch(t *testing.T) {
	s := Scan{Styles: []Style{{Name: "A", Main: `C:\fonts\foo.shx`, MainStatus: "MISSING_SHX", Dependency: "LOCAL"}, {Name: "B", Main: `D:\fonts\foo.shx`, MainStatus: "MISSING_SHX", Dependency: "LOCAL"}}}
	f, _ := parseFontRules(`MAIN:C:\fonts\foo.shx=txt.shx`)
	p, _ := makePlan(s, f, nil, Options{Width: 1})
	if len(p.Changes) != 1 || p.Changes[0].Name != "A" {
		t.Fatalf("got %+v", p.Changes)
	}
}
func TestRelativeXrefUsesSiblingCopy(t *testing.T) {
	cases := []struct {
		x       string
		sibling bool
	}{
		{`..\图框\frame.dwg`, true}, {`图框.dwg`, true}, {"", true},
		{`C:\project\frame.dwg`, false}, {`D:/p/frame.dwg`, false},
	}
	for _, c := range cases {
		// Windows-style absolute paths are only absolute when compiled on Windows.
		if len(c.x) > 1 && c.x[1] == ':' && filepath.Separator != '\\' {
			continue
		}
		got := requiresSiblingCopy(Plan{Scan: Scan{Xrefs: []Xref{{SavedPath: c.x}}}})
		if got != c.sibling {
			t.Errorf("%q: got sibling=%v", c.x, got)
		}
	}
}
func TestSiblingOutputPreservesSourceAndDirectory(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "structure.dwg")
	os.WriteFile(src, []byte("ORIGINAL"), 0600)
	p, err := siblingOutputPath(src)
	if err != nil || filepath.Dir(p) != root || p == src {
		t.Fatalf("%s %v", p, err)
	}
	if err := copyFile(src, p); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(root, "structure_修复_0002.bak")
	if err := os.WriteFile(backup, []byte("PREVIOUS"), 0600); err != nil {
		t.Fatal(err)
	}
	second, err := siblingOutputPath(src)
	if err != nil || filepath.Base(second) != "structure_修复_0003.dwg" {
		t.Fatalf("collision: %s", second)
	}
	b, _ := os.ReadFile(src)
	if string(b) != "ORIGINAL" {
		t.Fatalf("source changed")
	}
}
func TestExactXrefMatching(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "host.dwg")
	saved := `..\frames\old.dwg`
	resolved := filepath.Clean(filepath.Join(root, "..", "frames", "old.dwg"))
	if !xrefMatch(saved, saved, source) {
		t.Fatal("saved path not matched")
	}
	if !xrefMatch(saved, resolved, source) {
		t.Fatal("resolved old path not matched")
	}
	if xrefMatch(saved, `old.dwg`, source) {
		t.Fatal("ambiguous basename accepted")
	}
	if xrefMatch(saved, `other.dwg`, source) {
		t.Fatal("incorrect path matched")
	}
}
func TestXrefPlanAndVerification(t *testing.T) {
	root := t.TempDir()
	b := filepath.Join(root, "图框B.dwg")
	os.WriteFile(b, []byte("AC1027not-an-actual-dwg-in-test"), 0600)
	old := `..\外参\图框A.dwg`
	scan := Scan{Source: filepath.Join(root, "host.dwg"), Styles: []Style{}, Texts: []TextObject{},
		Xrefs: []Xref{{Name: "SHEET", SavedPath: old, Kind: "DIRECT", Flags: "4"},
			{Name: "SITE", SavedPath: `..\site\site.dwg`, Kind: "DIRECT", Flags: "4"}}}
	p, err := makePlan(scan, nil, nil, Options{Width: 1, XrefOldPath: old, ExpectedFrame: b})
	if err != nil || len(p.Changes) != 1 || p.Changes[0].Kind != "XREF" || p.Changes[0].New != b {
		t.Fatalf("plan=%+v err=%v", p, err)
	}
	post := scan
	post.Xrefs = []Xref{{Name: "SHEET", SavedPath: b, Kind: "DIRECT", Flags: "4"}, scan.Xrefs[1]}
	if fail := verifyPlan(p, post); len(fail) > 0 {
		t.Fatalf("false verification failure: %v", fail)
	}
	post.Xrefs[1].SavedPath = "tampered.dwg"
	if len(verifyPlan(p, post)) == 0 {
		t.Fatal("unexpected changes not detected")
	}
	expr, err := makeExpression("APPLY", "C:/test/core.lsp", "C:/log.tsv", p.Changes)
	if err != nil || !strings.Contains(expr, "'((\"SHEET\" \"DIRECT\"") {
		t.Fatalf("xref rules missing: %s %v", expr, err)
	}
}
func TestXrefMissingAndNewerThan2014Reject(t *testing.T) {
	root := t.TempDir()
	b := filepath.Join(root, "B.dwg")
	os.WriteFile(b, []byte("AC1032binary"), 0600)
	s := Scan{Source: filepath.Join(root, "host.dwg"), Xrefs: []Xref{{Name: "FRAME", SavedPath: "A.dwg", Kind: "DIRECT"}}}
	_, err := makePlan(s, nil, nil, Options{Width: 1, XrefOldPath: "A.dwg", ExpectedFrame: b})
	if err == nil {
		t.Fatal("2018 DWG as target should fail for 2014")
	}
	os.Remove(b)
	_, err = makePlan(s, nil, nil, Options{Width: 1, XrefOldPath: "A.dwg", ExpectedFrame: b})
	if err == nil {
		t.Fatal("missing B should fail")
	}
}
func TestVerifyNoOtherObjectsChanged(t *testing.T) {
	old := Scan{Styles: []Style{{Name: "a", Main: "old.shx", Big: ""}}, Texts: []TextObject{{Handle: "A", Kind: "TEXT", Text: "old"}, {Handle: "B", Kind: "TEXT", Text: "keep"}}, Xrefs: []Xref{{Name: "X", SavedPath: "A.dwg"}}}
	p := Plan{Scan: old, Changes: []Change{{Kind: "TEXT", Name: "A", Original: "old", New: "new", Role: "TEXT"}}}
	post := old
	post.Texts = []TextObject{{Handle: "A", Kind: "TEXT", Text: "new"}, {Handle: "B", Kind: "TEXT", Text: "tampered"}}
	if len(verifyPlan(p, post)) == 0 {
		t.Fatal("non-target changed unnoticed")
	}
}
func TestVerifyXrefUnchanged(t *testing.T) {
	old := Scan{Xrefs: []Xref{{Name: "Frame", SavedPath: "A.dwg"}}}
	p := Plan{Scan: old}
	post := Scan{Xrefs: []Xref{{Name: "Frame", SavedPath: "B.dwg"}}}
	if len(verifyPlan(p, post)) == 0 {
		t.Fatal("xref mutation unnoticed")
	}
}
func TestNoOverwriteOutputPath(t *testing.T) {
	root := t.TempDir()
	orig := filepath.Join(root, "a.dwg")
	os.WriteFile(orig, []byte("OLD"), 0600)
	p, e := safeOutputPath(filepath.Join(root, "output"), orig)
	if e != nil {
		t.Fatal(e)
	}
	os.WriteFile(p, []byte("PREVIOUS"), 0600)
	next, e := safeOutputPath(filepath.Join(root, "output"), orig)
	if e != nil || p == next {
		t.Fatalf("overwrites previous %s %s", p, next)
	}
}
func TestDiscoverRecursiveAndExcludeCopies(t *testing.T) {
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, "sub"), 0700)
	os.WriteFile(filepath.Join(root, "a.dwg"), []byte("a"), 0600)
	os.WriteFile(filepath.Join(root, "sub", "b.DWG"), []byte("b"), 0600)
	for _, name := range []string{"a_CDRP_FIXED.dwg", "a_修复.dwg", "a_待复核_0002.DWG", ".CDRP_SCAN_orphan.dwg"} {
		os.WriteFile(filepath.Join(root, name), []byte("x"), 0600)
	}
	a, _ := discoverDWG(root, true)
	b, _ := discoverDWG(root, false)
	if len(a) != 2 || len(b) != 1 {
		t.Fatalf("%v %v", a, b)
	}
}
func TestPlanSignature(t *testing.T) {
	a := RequestPlan{Console: "C", Files: []string{"A"}, Options: Options{Width: 1}}
	b := a
	b.Options.Width = 1.1
	x, _ := planSignature(a)
	y, _ := planSignature(b)
	if x == y {
		t.Fatal("changed rules retained signature")
	}
}
func TestHTTPAPIRequiresToken(t *testing.T) {
	app := newAppServer("secret", "core.lsp")
	srv := httptest.NewServer(app.route())
	defer srv.Close()
	res, e := http.Get(srv.URL + "/api/info")
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	if res.StatusCode != 401 {
		t.Fatalf("unauthorized info %d", res.StatusCode)
	}
}
func TestHTTPFilesAddAndDeleteDoesNotDeleteDisk(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "原图.dwg")
	os.WriteFile(file, []byte("realdata"), 0600)
	app := newAppServer("secret", "core.lsp")
	srv := httptest.NewServer(app.route())
	defer srv.Close()
	send := func(path string, data any) map[string]any {
		b, _ := json.Marshal(data)
		req, _ := http.NewRequest("POST", srv.URL+path, strings.NewReader(string(b)))
		req.Header.Set("X-CDRP-Key", "secret")
		req.Header.Set("Content-Type", "application/json")
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			t.Fatalf("status %d %s", resp.StatusCode, raw)
		}
		var m map[string]any
		json.Unmarshal(raw, &m)
		return m
	}
	send("/api/add", map[string]any{"path": file, "recursive": false})
	if len(app.files) != 1 {
		t.Fatal("file not added")
	}
	send("/api/delete", map[string]any{"paths": []string{file}})
	if len(app.files) != 0 {
		t.Fatal("file not removed")
	}
	if _, e := os.Stat(file); e != nil {
		t.Fatal("deleted actual source file")
	}
}

func fakeConsole(t *testing.T, folder string) string {
	t.Helper()
	if _, e := exec.LookPath("python3"); e != nil {
		t.Skip("Python mock unavailable")
	}
	path := filepath.Join(folder, "accoreconsole.exe")
	script := `#!/usr/bin/env python3
import pathlib,sys,re
args=sys.argv[1:]
scr=pathlib.Path(args[args.index('/s')+1]).read_text(encoding='utf8')
job_file=re.search(r'\(load "([^"]+)"\)',scr).group(1)
job=pathlib.Path(job_file).read_text(encoding='utf8')
mode,report=re.search(r'\(cdrp:run "([^"]+)" "([^"]+)"',job).groups()
dwg=pathlib.Path(args[args.index('/i')+1])
source=dwg.read_text(encoding='utf8')
if mode=='APPLY':
    replacement=re.search(r'\("A1" "TEXT" "([^"]+)" "([^"]+)"',job)
    if not replacement: sys.exit(2)
    old,new=replacement.groups()
    if source!=old: sys.exit(3)
    dwg.write_text(new,encoding='utf8')
    pathlib.Path(report).write_text('SAVED\tCOMMAND_COMPLETED\nRESULT\tAPPLIED\n',encoding='utf8')
else:
    pathlib.Path(report).write_text('STYLE\tSTANDARD\ttxt.shx\t\tFOUND\tNONE\tLOCAL\n'+'TEXT\tMODEL\tA1\tTEXT\t'+source+'\t1.000000000000\tTEXT\n'+'RESULT\tSCANNED\n',encoding='utf8')
`
	if e := os.WriteFile(path, []byte(script), 0755); e != nil {
		t.Fatal(e)
	}
	return path
}
func requireGBKACP936(t *testing.T) {
	t.Helper()
	if codePage := activeANSI(); codePage != 936 {
		t.Skipf("mock CAD success-path requires Windows ANSI code page 936; runner ACP=%d. Fail-closed ACP guard remains active and real AutoCAD host acceptance is separate.", codePage)
	}
}

func TestMockCoreConsoleCopyAndVerify(t *testing.T) {
	requireGBKACP936(t)
	root := t.TempDir()
	console := fakeConsole(t, root)
	source := filepath.Join(root, "source.dwg")
	os.WriteFile(source, []byte("OLD"), 0600)
	scan, e := scanFile(context.Background(), console, source, "core.lsp")
	if e != nil {
		t.Fatal(e)
	}
	if len(scan.Texts) != 1 || scan.Texts[0].Text != "OLD" {
		t.Fatal(scan.Texts)
	}
	plan, e := makePlan(scan, nil, []TextRule{{"OLD", "NEW"}}, Options{Model: true, Paper: true, Blocks: true, Width: 1})
	if e != nil {
		t.Fatal(e)
	}
	if len(plan.Changes) != 1 {
		t.Fatal(plan)
	}
	dest, e := applyPlan(context.Background(), console, "core.lsp", filepath.Join(root, "output"), &plan)
	if e != nil {
		t.Fatal(e)
	}
	original, _ := os.ReadFile(source)
	newBytes, _ := os.ReadFile(dest)
	if string(original) != "OLD" || string(newBytes) != "NEW" {
		t.Fatalf("source=%s copy=%s", original, newBytes)
	}
}
func TestMockBrowserAPIEndToEnd(t *testing.T) {
	requireGBKACP936(t)
	root := t.TempDir()
	console := fakeConsole(t, root)
	source := filepath.Join(root, "source.dwg")
	os.WriteFile(source, []byte("OLD"), 0600)
	app := newAppServer("secret", "core.lsp")
	srv := httptest.NewServer(app.route())
	defer srv.Close()
	send := func(path string, data any) (int, []byte) {
		b, _ := json.Marshal(data)
		req, _ := http.NewRequest("POST", srv.URL+path, strings.NewReader(string(b)))
		req.Header.Set("X-CDRP-Key", "secret")
		req.Header.Set("Content-Type", "application/json")
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, raw
	}
	status := func() JobState {
		req, _ := http.NewRequest("GET", srv.URL+"/api/status", nil)
		req.Header.Set("X-CDRP-Key", "secret")
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		var st JobState
		json.NewDecoder(resp.Body).Decode(&st)
		return st
	}
	if n, b := send("/api/add", map[string]any{"path": source, "recursive": false}); n != 200 {
		t.Fatalf("add %d %s", n, b)
	}
	planConfig := RequestPlan{Console: console, Files: []string{source}, TextRules: []TextRule{{"OLD", "NEW"}}, Options: Options{Model: true, Paper: true, Blocks: true, Width: 1}}
	if n, b := send("/api/prepare", planConfig); n != 200 {
		t.Fatalf("prepare %d %s", n, b)
	}
	var pre JobState
	for i := 0; i < 100; i++ {
		pre = status()
		if pre.Phase == "preview" || pre.Phase == "failed" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if pre.Phase != "preview" || pre.Changed != 1 {
		t.Fatalf("pre=%+v", pre)
	}
	changed := planConfig
	changed.Options.Width = 2
	if n, _ := send("/api/apply", RequestApply{Token: pre.Token, Output: filepath.Join(root, "out"), Confirm: "EXECUTE_COPIES", Config: changed}); n != 409 {
		t.Fatalf("stale settings accepted: %d", n)
	}
	if n, b := send("/api/apply", RequestApply{Token: pre.Token, Output: filepath.Join(root, "out"), Confirm: "EXECUTE_COPIES", Config: planConfig}); n != 200 {
		t.Fatalf("apply %d %s", n, b)
	}
	var done JobState
	for i := 0; i < 100; i++ {
		done = status()
		if done.Phase == "done" || done.Phase == "failed" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if done.Phase != "done" || len(done.Results) != 1 || done.Results[0].Status != "POSTSCAN_PASSED_NOT_CAD_ACCEPTED" {
		t.Fatalf("done=%+v", done)
	}
	a, _ := os.ReadFile(source)
	b, _ := os.ReadFile(done.Results[0].Output)
	if string(a) != "OLD" || string(b) != "NEW" {
		t.Fatalf("output was not isolated: %q / %q", a, b)
	}
}

func TestInsertionTransformsGuard(t *testing.T) {
	old := Scan{Inserts: []InsertInfo{{Owner: "MODEL", Handle: "10", Name: "XFRAME", Position: "100,200,0", ScaleX: "1", ScaleY: "1", ScaleZ: "1", Rotation: "0"}}}
	p := Plan{Scan: old}
	post := old
	post.Inserts = []InsertInfo{{Owner: "MODEL", Handle: "10", Name: "XFRAME", Position: "101,200,0", ScaleX: "1", ScaleY: "1", ScaleZ: "1", Rotation: "0"}}
	if len(verifyPlan(p, post)) == 0 {
		t.Fatal("XREF insert moved but verification passed")
	}
}
func TestXrefRepathNotChangeOtherXrefsOrPlacement(t *testing.T) {
	old := Scan{Xrefs: []Xref{{Name: "FR", SavedPath: "A.dwg", Kind: "DIRECT", Flags: "36"},
		{Name: "OTHER", SavedPath: "b.dwg", Kind: "DIRECT", Flags: "4"}},
		Inserts: []InsertInfo{{Owner: "PAPER", Handle: "11", Name: "FR", Position: "1,2,0", ScaleX: "1", ScaleY: "1", ScaleZ: "1", Rotation: "0"}}}
	p := Plan{Scan: old, Changes: []Change{{Kind: "XREF", Name: "FR", Role: "DIRECT", Original: "A.dwg", New: "C:/new/B.dwg"}}}
	post := old
	post.Xrefs = []Xref{{Name: "FR", SavedPath: "C:/new/B.dwg", Kind: "DIRECT", Flags: "4"}, old.Xrefs[1]}
	if fail := verifyPlan(p, post); len(fail) != 0 {
		t.Fatalf("legitimate path edit failed: %v", fail)
	}
	post.Inserts = []InsertInfo{{Owner: "PAPER", Handle: "11", Name: "FR", Position: "1,2,0", ScaleX: "1.5", ScaleY: "1", ScaleZ: "1", Rotation: "0"}}
	if fail := verifyPlan(p, post); len(fail) == 0 {
		t.Fatal("scaled instance not detected")
	}
}

func TestXrefNestedMustNotRepath(t *testing.T) {
	root := t.TempDir()
	b := filepath.Join(root, "B.dwg")
	os.WriteFile(b, []byte("AC1027dummy"), 0600)
	s := Scan{Source: filepath.Join(root, "host.dwg"), Xrefs: []Xref{{Name: "MOTHER|CHILD", SavedPath: "A.dwg", Kind: "NESTED", Flags: "4"}}}
	p, err := makePlan(s, nil, nil, Options{Width: 1, XrefOldPath: "A.dwg", ExpectedFrame: b})
	if err != nil || len(p.Changes) > 0 || len(p.Warnings) == 0 {
		t.Fatalf("nested change %+v %v", p, err)
	}
}
func TestXrefSelfReferenceProhibited(t *testing.T) {
	root := t.TempDir()
	host := filepath.Join(root, "host.dwg")
	os.WriteFile(host, []byte("AC1027dummy"), 0600)
	s := Scan{Source: host, Xrefs: []Xref{{Name: "FRAME", SavedPath: "A.dwg", Kind: "DIRECT", Flags: "4"}}}
	_, err := makePlan(s, nil, nil, Options{Width: 1, XrefOldPath: "A.dwg", ExpectedFrame: host})
	if err == nil {
		t.Fatal("self-referential XREF target allowed")
	}
}
func TestM06DownloadIsAuthProtectedAndAscii(t *testing.T) {
	app := newAppServer("secret", "core.lsp")
	srv := httptest.NewServer(app.route())
	defer srv.Close()
	r, _ := http.Get(srv.URL + "/api/m06-script")
	r.Body.Close()
	if r.StatusCode != 401 {
		t.Fatalf("anonymous access %d", r.StatusCode)
	}
	req, _ := http.NewRequest("GET", srv.URL+"/api/m06-script", nil)
	req.Header.Set("X-CDRP-Key", "secret")
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	data, _ := io.ReadAll(r.Body)
	if r.StatusCode != 200 || !strings.Contains(string(data), "CDRP_PLOT_LAYOUTS") {
		t.Fatalf("bad M06 download: %d", r.StatusCode)
	}
	for _, b := range data {
		if b > 127 {
			t.Fatal("M06 AutoCAD2014 LISP is not ASCII-safe")
		}
	}
}

func TestM06AdvancedDownloadIsGuarded(t *testing.T) {
	handler := newAppServer("secret", "core.lsp").route()
	for _, tc := range []struct {
		mode, key string
		status    int
	}{
		{"advanced", "", http.StatusUnauthorized},
		{"unknown", "secret", http.StatusBadRequest},
		{"advanced", "secret", http.StatusOK},
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/m06-script?mode="+tc.mode, nil)
		req.Header.Set("X-CDRP-Key", tc.key)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Fatalf("%s: got %d, want %d", tc.mode, rec.Code, tc.status)
		}
		if rec.Code == http.StatusOK {
			body := rec.Body.String()
			guard, startup := strings.Index(body, `(getvar "ACADVER")`), strings.Index(body, "(vl-load-com)")
			if guard < 0 || startup <= guard || !strings.Contains(body, "c:CDRP_M06_ADVANCED") ||
				!strings.Contains(rec.Header().Get("Content-Disposition"), "CDRP_2018_M06_ADVANCED_TEST.lsp") {
				t.Fatal("advanced download lacks host guard or command entry point")
			}
		}
	}
}

// Regression for the actual 7/7 SCAN_FAILED incident: AutoCAD may touch the
// drawing passed to Core Console even during a nominally read-only scan.
// The program must scan a disposable snapshot and leave the original pristine.
func TestReadOnlyScanUsesDisposableSnapshot(t *testing.T) {
	requireGBKACP936(t)
	root := t.TempDir()
	t.Setenv("CDRP_LOG_DIR", filepath.Join(root, "logs"))
	console := fakeConsole(t, root)
	mock, err := os.ReadFile(console)
	if err != nil {
		t.Fatal(err)
	}
	snippet := "source=dwg.read_text(encoding='utf8')"
	if !strings.Contains(string(mock), snippet) {
		t.Fatal("fake console signature changed")
	}
	changed := strings.Replace(string(mock), snippet, snippet+"\nif '/readonly' in args: dwg.write_text('ALTERED-BY-CAD',encoding='utf8')", 1)
	if err = os.WriteFile(console, []byte(changed), 0755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "original.dwg")
	if err = os.WriteFile(source, []byte("OLD"), 0600); err != nil {
		t.Fatal(err)
	}
	scan, err := scanFile(context.Background(), console, source, "core.lsp")
	if err != nil {
		t.Fatalf("snapshot scan must not fail: %v", err)
	}
	if scan.Source != source || len(scan.Texts) != 1 || scan.Texts[0].Text != "OLD" {
		t.Fatalf("unexpected %+v", scan)
	}
	original, err := os.ReadFile(source)
	if err != nil || string(original) != "OLD" {
		t.Fatalf("original modified: %q %v", original, err)
	}
	jobs, err := os.ReadDir(filepath.Join(root, "logs"))
	if err != nil || len(jobs) != 1 {
		t.Fatalf("persistent logs missing %v %v", jobs, err)
	}
	logdir := filepath.Join(root, "logs", jobs[0].Name())
	for _, name := range []string{"result.tsv", "console.txt", "run.scr", "job.lsp"} {
		if _, err := os.Stat(filepath.Join(logdir, name)); err != nil {
			t.Fatalf("missing persistent log %s: %v", name, err)
		}
	}
}

func TestParseDetectedFontCandidates(t *testing.T) {
	raw := "STYLE\tS\tmissing.shx\t\tMISSING_SHX\tNONE\tLOCAL\nFONT_AVAILABLE\ttxt.shx\tC:\\\\Autodesk\\\\Fonts\\\\txt.shx\nRESULT\tSCANNED\n"
	scan, err := parseScan("source.dwg", raw, "abc")
	if err != nil || len(scan.Candidates) != 1 || scan.Candidates[0].Name != "txt.shx" {
		t.Fatalf("%+v %v", scan, err)
	}
}

func TestXrefChoicesPerDwgAndExactSavedPath(t *testing.T) {
	root := t.TempDir()
	frame := filepath.Join(root, "B.dwg")
	if err := os.WriteFile(frame, []byte("AC1027test"), 0600); err != nil {
		t.Fatal(err)
	}
	source1 := filepath.Join(root, "drawing1.dwg")
	source2 := filepath.Join(root, "drawing2.dwg")
	old := `..\old\A.dwg`
	selectA := XrefChoice{Source: source1, Name: "FRAME", SavedPath: old}
	opts := Options{Width: 1, ExpectedFrame: frame, XrefChoices: []XrefChoice{selectA}}
	scan1 := Scan{Source: source1, Xrefs: []Xref{{Name: "FRAME", SavedPath: old, Kind: "DIRECT", Flags: "4"}, {Name: "OTHER", SavedPath: "site.dwg", Kind: "DIRECT", Flags: "4"}}}
	p, err := makePlan(scan1, nil, nil, opts)
	if err != nil || len(p.Changes) != 1 || p.Changes[0].Name != "FRAME" {
		t.Fatalf("unexpected changes %+v %v", p.Changes, err)
	}
	scan2 := Scan{Source: source2, Xrefs: []Xref{{Name: "FRAME", SavedPath: old, Kind: "DIRECT", Flags: "4"}}}
	p2, err := makePlan(scan2, nil, nil, opts)
	if err != nil || len(p2.Changes) != 0 {
		t.Fatalf("selected wrong DWG %+v %v", p2.Changes, err)
	}
	opts.XrefChoices = []XrefChoice{{Source: source1, Name: "FRAME", SavedPath: "stale-path.dwg"}}
	p3, err := makePlan(scan1, nil, nil, opts)
	if err != nil || len(p3.Changes) != 0 || len(p3.Warnings) == 0 {
		t.Fatalf("stale saved path accepted %+v %v", p3, err)
	}
}

func TestM06ExtendedFrameDownload(t *testing.T) {
	handler := newAppServer("secret", "core.lsp").route()
	for _, test := range []struct {
		query, key, filename, long, short string
		status                            int
	}{
		{"base=A2&quarters=1", "", "", "", "", 401},
		{"base=A4&quarters=2", "secret", "", "", "", 400},
		{"base=A2&quarters=9", "secret", "", "", "", 400},
		{"base=A0&quarters=8", "secret", "CDRP_A0_3567x841mm.dxf", "3567", "841", 200},
		{"base=A1&quarters=5", "secret", "CDRP_A1_1892.25x594mm.dxf", "1892.25", "594", 200},
		{"base=A2&quarters=2", "secret", "CDRP_A2_891x420mm.dxf", "891", "420", 200},
		{"base=A3&quarters=1", "secret", "CDRP_A3_525x297mm.dxf", "525", "297", 200},
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/m06-frame?"+test.query, nil)
		req.Header.Set("X-CDRP-Key", test.key)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != test.status {
			t.Fatalf("%s: status %d, want %d", test.query, rec.Code, test.status)
		}
		if test.status != 200 {
			continue
		}
		body := strings.ReplaceAll(rec.Body.String(), "\r\n", "\n")
		if !strings.Contains(rec.Header().Get("Content-Disposition"), test.filename) ||
			strings.Count(body, "\n 10\n"+test.long+"\n") < 2 ||
			strings.Count(body, "\n 20\n"+test.short+"\n") < 2 {
			t.Fatalf("%s: wrong frame name or geometry", test.query)
		}
	}
}

func TestM06CatalogUsesCommonStylesAndDeviceDimensions(t *testing.T) {
	state := nativePlotState{}
	first := "DEVICE\tRFdHIFRvIFBERi5wYzM=\nSTYLE_MODE\tctb\nSTYLE\tbW9uby5jdGI=\nMEDIA\tQTI=\tQTI=\t420\t891\nCOMPLETE"
	if err := mergePlotCatalog(&state, first, true); err != nil {
		t.Fatal(err)
	}
	if len(state.Media) != 1 || state.Media[0].Width != 420 || state.Media[0].Height != 891 || len(state.Styles) != 1 {
		t.Fatalf("unexpected catalog: %+v", state)
	}
	if err := mergePlotCatalog(&state, "STYLE_MODE\tstb\nSTYLE\tbW9uby5zdGI=\nCOMPLETE", false); err != nil {
		t.Fatal(err)
	}
	if len(state.Devices) != 1 || len(state.Media) != 1 || len(state.Styles) != 0 || len(state.Modes) != 2 {
		t.Fatalf("unexpected mixed style catalog: %+v", state)
	}
}

func TestM06CatalogKeepsMediaWithPendingStyleModes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		request nativePlotRequest
		styles  []string
	}{
		{"single probed drawing", nativePlotRequest{}, []string{"mono.ctb"}},
		{"mixed modes", nativePlotRequest{styleModes: []string{"ctb", "stb"}}, nil},
		{"pending drawings", nativePlotRequest{styleModesPending: true}, nil},
		{"known style mode", nativePlotRequest{styleModes: []string{"stb"}}, []string{"mono.stb"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := nativePlotState{
				Devices: []string{"DWG To PDF.pc3"},
				Media:   []plotMedia{{Name: "A2", Width: 594, Height: 420}},
				Modes:   []string{"ctb"},
				Styles:  []string{"mono.ctb", "mono.stb"},
			}
			filterPlotStyles(&state, tc.request)
			if !slices.Equal(state.Styles, tc.styles) || state.StyleModesPending != tc.request.styleModesPending ||
				len(state.Devices) != 1 || len(state.Media) != 1 {
				t.Fatalf("unexpected catalog: %+v", state)
			}
		})
	}
}

func TestSharedScanCanReplanWithoutCoreConsole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drawing.dwg")
	app := newAppServer("secret", "core.lsp")
	app.console = filepath.Join(filepath.Dir(path), "accoreconsole.exe")
	app.state.ScanToken = "scan"
	raw := "PLOT_MODE\tctb\nPLOT_LAYOUT\tA2\nTEXT\tMODEL\tAB\tTEXT\tOLD\t1\tTEXT\nRESULT\tSCANNED\n"
	scan, err := parseScan(path, raw, "source-checksum")
	if err != nil {
		t.Fatal(err)
	}
	app.drawingScans = map[string]Scan{pathKey(path): scan}
	app.state.Previews = []Preview{{Source: path}}
	body, err := json.Marshal(map[string]any{"scan_token": "scan", "config": RequestPlan{
		Console: app.console, Files: []string{path}, Options: Options{Width: 1, Model: true},
		TextRules: []TextRule{{Old: "OLD", New: "NEW"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/replan", strings.NewReader(string(body)))
	req.Header.Set("X-CDRP-Key", "secret")
	rec := httptest.NewRecorder()
	app.route().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || app.state.Token == "" || app.state.ScanToken != "scan" ||
		app.state.Changed != 1 || app.plans[0].Scan.Checksum != "source-checksum" ||
		app.state.Previews[0].PlotStyleMode != "ctb" || app.state.Previews[0].PlotLayouts[0] != "A2" {
		t.Fatalf("replan: %d %s %+v", rec.Code, rec.Body, app.state)
	}
}

func TestFontTargetsDistinguishSameBasenameInDifferentFolders(t *testing.T) {
	old, target := "C:/old/font.shx", "C:/new/font.shx"
	scan := Scan{Styles: []Style{{Name: "MAIN", Main: old, MainStatus: "MISSING_SHX", Dependency: "LOCAL"}}}
	plan, err := makePlan(scan, []FontRule{{Role: "MAIN", Source: old, Target: target}}, nil, Options{Width: 1, OnlyMissing: true})
	if err != nil || len(plan.Changes) != 1 {
		t.Fatalf("plan=%+v error=%v", plan, err)
	}
	if len(verifyPlan(plan, scan)) == 0 {
		t.Fatal("wrong same-basename font accepted")
	}
	post := scan
	post.Styles = append([]Style(nil), scan.Styles...)
	post.Styles[0].Main = target
	if fail := verifyPlan(plan, post); len(fail) != 0 {
		t.Fatal(fail)
	}
}

func TestM06FramesScanReport(t *testing.T) {
	report := "FRAME\t10\tXREF\tQTI=\t0\t0\t594\t420\tMillimeters\n" +
		"FRAME\t11\tPOLYLINE\t\t0\t0\t594\t420\tMillimeters\n" +
		"FRAME\t20\tPOLYLINE\t\t1000\t0\t2039.5\t420\tMillimeters\n" +
		"FRAME\t30\tBLOCK\t\tNaN\t0\t100\t100\tMillimeters\nCOMPLETE"
	raw, err := mergeXrefReport("RESULT\tSCANNED", report)
	if err != nil {
		t.Fatal(err)
	}
	scan, err := parseScan("host.dwg", raw, "checksum")
	if err != nil || len(scan.ModelFrames) != 2 {
		t.Fatalf("frames=%+v error=%v", scan.ModelFrames, err)
	}
	if scan.ModelFrames[0].Paper != "A2" || scan.ModelFrames[1].Paper != "A2+0.75" {
		t.Fatal(scan.ModelFrames)
	}
	if actual := matchFramePaper(420, 1039.5); actual != "A2+0.75" {
		t.Fatalf("portrait: %s", actual)
	}
	if actual := matchFramePaper(430, 1039.5); actual != "" {
		t.Fatalf("nonstandard short edge was classified: %s", actual)
	}
}

func TestM06RejectsTruncatedPDF(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plot.pdf")
	for _, test := range []struct {
		body  string
		valid bool
	}{
		{"%PDF-1.4\ntruncated", false},
		{"not a PDF\n%%EOF\n", false},
		{"%PDF-1.4\n%%EOF\r\n", true},
	} {
		if err := os.WriteFile(path, []byte(test.body), 0600); err != nil {
			t.Fatal(err)
		}
		if validPlotPDF(path) != test.valid {
			t.Fatalf("wrong PDF response: %q", test.body)
		}
	}
}

func TestCoreConsoleSharedScanReadsManagedLayouts(t *testing.T) {
	lisp, err := assets.ReadFile("core.lsp")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToUpper(string(lisp)), "(LAYOUTLIST") {
		t.Fatal("AutoCAD 2014 Core Console does not expose LAYOUTLIST")
	}
	raw, err := mergeXrefReport("PLOT_MODE\tctb\nRESULT\tSCANNED", "PLOT_LAYOUT_NAME\t57K+5Zu+QQ==\r\nCOMPLETE\r\n")
	if err != nil {
		t.Fatal(err)
	}
	scan, err := parseScan("host.dwg", raw, "hash")
	if err != nil || scan.PlotStyleMode != "ctb" || len(scan.PlotLayouts) != 1 ||
		scan.PlotLayouts[0] != decodeXrefField("57K+5Zu+QQ==") {
		t.Fatalf("scan=%+v error=%v", scan, err)
	}
}

func TestModelFramesUseOuterBorderForEachXrefInsertion(t *testing.T) {
	outerA := modelFrame{Handle: "69838", Kind: "XREF", MinX: -16285, MinY: 206262, MaxX: 43115, MaxY: 248262}
	innerA := modelFrame{Handle: "69838", Kind: "XREF", MinX: -13285, MinY: 207262, MaxX: 42115, MaxY: 247262}
	outerB := modelFrame{Handle: "69839", Kind: "XREF", MinX: -75685, MinY: 206262, MaxX: -16285, MaxY: 248262}
	innerB := modelFrame{Handle: "69839", Kind: "XREF", MinX: -72685, MinY: 207262, MaxX: -17285, MaxY: 247262}
	frames := sortModelFrames([]modelFrame{innerA, outerA, outerB, innerB})
	if len(frames) != 2 || frames[0] != outerB || frames[1] != outerA {
		t.Fatalf("expected one outer outline per insertion, got %+v", frames)
	}
}

func TestInteractiveScanRefusesUnsavedDrawingBeforeWritingReport(t *testing.T) {
	core, err := assets.ReadFile("core.lsp")
	if err != nil {
		t.Fatal(err)
	}
	source := strings.ReplaceAll(string(core), "\r\n", "\n")
	start := strings.Index(source, "(defun c:CDRP_SCAN")
	if start < 0 {
		t.Fatal("interactive CDRP_SCAN command is missing")
	}
	end := strings.Index(source[start:], "\n\n(princ")
	if end < 0 {
		t.Fatal("interactive CDRP_SCAN command boundary is missing")
	}
	body := source[start : start+end]
	guard := strings.Index(body, `(getvar "DBMOD")`)
	report := strings.Index(body, "(setq report")
	scan := strings.Index(body, `(cdrp:run "SCAN"`)
	if guard < 0 || report < 0 || scan < 0 || guard > report || guard > scan {
		t.Fatal("CDRP_SCAN must reject unsaved drawings before creating or writing the scan report")
	}
}

func TestM03ProxyMetadataIsPreservedByScanParser(t *testing.T) {
	raw := "BEGIN\tCDRP\tSCAN\n" +
		"UNSUPPORTED\tMODEL\tA1\tACAD_PROXY_ENTITY\tAcDbEntity,AcDbProxyEntity\tTCH_Architectural\t128\tTIANZHENG_PROXY_READ_ONLY\n" +
		"RESULT\tSCANNED\n"
	scan, err := parseScan("fixture.dwg", raw, "fixture-sha256")
	if err != nil {
		t.Fatal(err)
	}
	if len(scan.Unsupported) != 1 {
		t.Fatalf("expected one read-only proxy diagnostic, got %+v", scan.Unsupported)
	}
	for _, want := range []string{"ACAD_PROXY_ENTITY", "TCH_Architectural", "128", "TIANZHENG_PROXY_READ_ONLY"} {
		if !strings.Contains(scan.Unsupported[0], want) {
			t.Fatalf("proxy diagnostic lost %q: %s", want, scan.Unsupported[0])
		}
	}
}

func TestM03ProxyDiagnosticsAreReadOnlyAndVisible(t *testing.T) {
	core, err := assets.ReadFile("core.lsp")
	if err != nil {
		t.Fatal(err)
	}
	source := string(core)
	for _, marker := range []string{
		"(defun cdrp:subclasses",
		"(defun cdrp:xdata-apps",
		"(defun cdrp:proxy-bytes",
		"TIANZHENG_PROXY_READ_ONLY",
		"PROXY_READ_ONLY",
		"AEC_OBJECT_READ_ONLY",
		"(fix (/ hex-length 2.0))",
		`(if valid (itoa total) "UNKNOWN")`,
		"(cdrp:text-or-unknown ed owner en)",
	} {
		if !strings.Contains(source, marker) {
			t.Fatalf("M03 diagnostic contract missing %q", marker)
		}
	}
	start := strings.Index(source, "(defun cdrp:subclasses")
	if start < 0 {
		t.Fatal("M03 read-only helper block is missing")
	}
	end := strings.Index(source[start:], "(defun cdrp:num")
	if end < 0 {
		t.Fatal("M03 read-only helper block boundary is missing")
	}
	helpers := strings.ToLower(source[start : start+end])
	for _, forbidden := range []string{"entmod", "entdel", "(command"} {
		if strings.Contains(helpers, forbidden) {
			t.Fatalf("M03 read-only diagnostic helpers contain mutation call %q", forbidden)
		}
	}
	ui, err := assets.ReadFile("ui/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ui), "只读对象诊断（未修改）") || !strings.Contains(string(ui), "item.unsupported") {
		t.Fatal("per-drawing UI does not render read-only proxy diagnostics")
	}
}
