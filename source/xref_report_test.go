package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestM04ReopensCopyAndRequiresActualFrame(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("mock executable needs a Unix shebang")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("Python mock unavailable")
	}
	root := t.TempDir()
	t.Setenv("CDRP_LOG_DIR", filepath.Join(root, "logs"))
	source := filepath.Join(root, "host.dwg")
	target := filepath.Join(root, "新图框.dwg")
	console := filepath.Join(root, "accoreconsole.exe")

	const mock = `#!/usr/bin/env python3
import base64, os, pathlib, re, sys

path = pathlib.Path(sys.argv[sys.argv.index('/i')+1])
assert pathlib.Path.cwd() == path.parent
assert path.name != 'host.dwg'
script = pathlib.Path(sys.argv[sys.argv.index('/s')+1]).read_text()
job = pathlib.Path(re.search(r'\(load "([^"]+)"\)', script)[1]).read_text()
mode, report = re.search(r'\(cdrp:run "([^"]+)" "([^"]+)"', job).groups()
saved = path.read_text()
if mode == 'APPLY':
    new_path = re.search(r'\("FRAME" "DIRECT" "old.dwg" "([^"]+)"\)', job)[1]
    backup = os.environ.get('CDRP_MOCK_BACKUP', saved)
    path.with_suffix('.bak').write_text(backup)
    path.write_text(new_path)
    pathlib.Path(report).write_text('SAVED\tCOMMAND_COMPLETED\nRESULT\tAPPLIED\n')
else:
    assert path.name.startswith('.CDRP_SCAN_')
    clip = 'original-clip'
    found = str(path.parent / saved)
    if saved != 'old.dwg':
        fault = os.getenv('CDRP_MOCK_FAULT')
        if fault == 'wrong-frame':
            found = str(path.parent / 'old.dwg')
        if fault == 'clip-changed':
            clip = 'changed-clip'
        if fault == 'missing-report':
            pathlib.Path(report).write_text('RESULT\tSCANNED\n')
            sys.exit(0)
    pathlib.Path(report).write_text(
        'XREF\tFRAME\t' + saved + '\tDIRECT\t36\n' +
        'INSERT\tMODEL\tAB\tFRAME\t1,2,0\t2\t2\t2\t0.25\n' +
        'XCLIP\tAB\t' + clip + '\nRESULT\tSCANNED\n')
    encode = lambda value: base64.b64encode(value.encode()).decode()
    found_report = pathlib.Path(os.environ['CDRP_XREF_REPORT_FILE'])
    found_report.write_text(encode('FRAME') + '\tResolved\t' + encode(found) + '\nCOMPLETE\n')
`
	for path, content := range map[string]string{source: "old.dwg", target: "AC1027", console: mock} {
		if err := os.WriteFile(path, []byte(content), 0700); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.WithValue(context.Background(), xrefReportKey{}, filepath.Join(root, "mock.dll"))
	scan, err := scanFile(ctx, console, source, filepath.Join(root, "core.lsp"))
	if err != nil || len(scan.Xrefs) != 1 || scan.Xrefs[0].PathType != "无路径" ||
		scan.Xrefs[0].FoundAt != filepath.Join(root, "old.dwg") || scan.Xrefs[0].Status != "Resolved" {
		t.Fatalf("scan=%+v, err=%v", scan.Xrefs, err)
	}
	config := RequestPlan{Files: []string{source}, Options: Options{
		XrefReport: true, ExpectedFrame: target,
		XrefChoices: []XrefChoice{{Source: source, Name: scan.Xrefs[0].Name, SavedPath: scan.Xrefs[0].SavedPath}},
	}}
	cache := map[string]Scan{pathKey(source): scan}
	if _, err := planScannedXrefs(config, nil); err == nil {
		t.Fatal("must reject execution without a scan")
	}
	plans, err := planScannedXrefs(config, cache)
	if err != nil || len(plans) != 1 || len(plans[0].Changes) != 1 {
		t.Fatalf("plans=%+v, err=%v", plans, err)
	}
	plan := plans[0]
	for _, test := range []struct{ fault, errorText string }{
		{},
		{"wrong-frame", "实际加载路径不一致"},
		{"clip-changed", "裁剪设置发生变化"},
		{"missing-report", "未生成实际外参路径报告"},
	} {
		t.Run(test.fault, func(t *testing.T) {
			t.Setenv("CDRP_MOCK_FAULT", test.fault)
			out, err := applyPlan(ctx, console, filepath.Join(root, "core.lsp"), "", &plan)
			if test.errorText == "" {
				if err != nil || out != filepath.Join(root, "host_修复.dwg") {
					t.Fatalf("out=%s err=%v", out, err)
				}
				if _, err := os.Stat(drawingBackupPath(out)); !os.IsNotExist(err) {
					t.Fatalf("redundant backup still exists: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), test.errorText) ||
				!strings.HasPrefix(filepath.Base(out), "host_待复核") {
				t.Fatalf("out=%s err=%v", out, err)
			}
			if _, statErr := os.Stat(out); statErr != nil {
				t.Fatal(statErr)
			}
			original, readErr := os.ReadFile(source)
			if readErr != nil || string(original) != "old.dwg" {
				t.Fatalf("original=%s err=%v", original, readErr)
			}
		})
	}
	t.Setenv("CDRP_MOCK_BACKUP", "distinct backup")
	out, err := applyPlan(ctx, console, filepath.Join(root, "core.lsp"), "", &plan)
	if err != nil {
		t.Fatal(err)
	}
	backup, err := os.ReadFile(drawingBackupPath(out))
	if err != nil || string(backup) != "distinct backup" {
		t.Fatalf("distinct backup must be preserved: %q %v", backup, err)
	}
}

func TestM04RelativePathStillRequiresFoundAt(t *testing.T) {
	root := t.TempDir()
	host := filepath.Join(root, "plans", "host.dwg")
	target := filepath.Join(root, "frame.dwg")
	if err := os.WriteFile(target, []byte("AC1027"), 0600); err != nil {
		t.Fatal(err)
	}
	old := Scan{Source: host, XrefReported: true, Xrefs: []Xref{{
		Name: "FRAME", Kind: "DIRECT", Flags: "4", SavedPath: "../frame.dwg",
		Status: "Resolved", FoundAt: target,
	}}}
	options := Options{Width: 1, ExpectedFrame: target, XrefChoices: []XrefChoice{{
		Source: host, Name: "FRAME", SavedPath: "../frame.dwg",
	}}}
	plan, err := makePlan(old, nil, nil, options)
	if err != nil || len(plan.Changes) != 0 {
		t.Fatalf("matching relative path should be kept: %+v, %v", plan, err)
	}
	post := old
	post.Xrefs = append([]Xref(nil), old.Xrefs...)
	old.Xrefs[0].FoundAt = filepath.Join(root, "other", "frame.dwg")
	plan, err = makePlan(old, nil, nil, options)
	if err != nil || len(plan.Changes) != 1 {
		t.Fatalf("wrong actual path needs repair: %+v, %v", plan, err)
	}
	if failures := verifyPlan(plan, post); len(failures) != 0 {
		t.Fatal(failures)
	}
	post.Xrefs[0].FoundAt = old.Xrefs[0].FoundAt
	if failures := verifyPlan(plan, post); len(failures) == 0 {
		t.Fatal("relative Saved Path alone must not pass")
	}
}

func TestM04RecognizesWindowsPathTypes(t *testing.T) {
	for path, expected := range map[string]string{
		"C:\\Project\\Frame.dwg":       "绝对路径",
		"\\\\server\\share\\Frame.dwg": "绝对路径",
		"..\\xref\\Frame.dwg":          "相对路径",
		"Frame.dwg":                    "无路径",
	} {
		if actual := xrefPathType(path); actual != expected {
			t.Errorf("%q: got %q, want %q", path, actual, expected)
		}
	}
}

func TestM04CallsCommandDirectlyForAutoCAD2014(t *testing.T) {
	lisp, err := assets.ReadFile("core.lsp")
	if err != nil {
		t.Fatal(err)
	}
	const directCall = `(command "_.-XREF" "_Path" name new)`
	if !strings.Contains(string(lisp), directCall) ||
		strings.Contains(string(lisp), "vl-catch-all-apply 'command") {
		t.Fatal("AutoCAD 2014 XREF path changes must call COMMAND directly")
	}
}

func TestA2ReplacementKeepsExtendedReference(t *testing.T) {
	old := Scan{XrefReported: true, Xrefs: []Xref{
		{Name: "A2", SavedPath: "A2-old.dwg", Kind: "DIRECT", Flags: "4", Status: "Resolved"},
		{Name: "A2+3/4", SavedPath: "A2-075.dwg", Kind: "DIRECT", Flags: "4", Status: "Resolved"},
	}}
	target := filepath.Join(t.TempDir(), "A2.dwg")
	plan := Plan{Scan: old, Changes: []Change{
		{Kind: "XREF", Name: "A2", New: target},
		{Kind: "XREF", Name: "A2+3/4", New: target},
	}}
	omitSkippedXrefs(&plan, "XREF_SKIPPED\tA2+3/4\tXREF_FRAME_SIZE_MISMATCH: 1039.5 x 420 -> 594 x 420\r\n")
	if len(plan.Changes) != 1 || plan.Changes[0].Name != "A2" || len(plan.SkippedXrefs) != 1 {
		t.Fatalf("unexpected effective plan: %+v", plan)
	}
	post := old
	post.Xrefs = append([]Xref(nil), old.Xrefs...)
	post.Xrefs[0].SavedPath, post.Xrefs[0].FoundAt = target, target
	if failures := verifyPlan(plan, post); len(failures) != 0 {
		t.Fatal(failures)
	}
	post.Xrefs[1].SavedPath = target
	if failures := verifyPlan(plan, post); len(failures) == 0 {
		t.Fatal("changed extended frame was not detected")
	}
}

func TestM04MixedSizesVerifyTheMatchedCandidate(t *testing.T) {
	root := t.TempDir()
	host, a2, extended := filepath.Join(root, "host.dwg"), filepath.Join(root, "A2.dwg"), filepath.Join(root, "A2+0.75.dwg")
	for _, target := range []string{a2, extended} {
		if err := os.WriteFile(target, []byte("AC1027"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	scan := Scan{Source: host, XrefReported: true, Xrefs: []Xref{
		{Name: "left", SavedPath: "left.dwg", Kind: "DIRECT", Flags: "4", Status: "Resolved"},
		{Name: "right", SavedPath: "right.dwg", Kind: "DIRECT", Flags: "4", Status: "Resolved"},
	}}
	req := RequestPlan{Files: []string{host}, Options: Options{
		ExpectedFrame: a2 + "\n" + extended + "\n" + a2,
		XrefChoices: []XrefChoice{{Source: host, Name: "left", SavedPath: "left.dwg"},
			{Source: host, Name: "right", SavedPath: "right.dwg"}},
	}}
	plans, err := planScannedXrefs(req, map[string]Scan{pathKey(host): scan})
	if err != nil || len(plans) != 1 || len(plans[0].Changes) != 2 || len(plans[0].Changes[0].FrameCandidates) != 2 {
		t.Fatalf("plan=%+v, error=%v", plans, err)
	}
	plan := plans[0]
	if err := verifySelectedTargets(&plan, "XREF_TARGET\tleft\t"+a2); err == nil {
		t.Fatal("missing selected target accepted")
	}
	raw := "XREF_TARGET\tleft\t" + a2 + "\nXREF_TARGET\tright\t" + extended
	if err := verifySelectedTargets(&plan, raw); err != nil {
		t.Fatal(err)
	}
	post := scan
	post.Xrefs = append([]Xref(nil), scan.Xrefs...)
	post.Xrefs[0].SavedPath, post.Xrefs[0].FoundAt = a2, a2
	post.Xrefs[1].SavedPath, post.Xrefs[1].FoundAt = extended, extended
	if failures := verifyPlan(plan, post); len(failures) != 0 {
		t.Fatal(failures)
	}
	post.Xrefs[1].FoundAt = a2
	if failures := verifyPlan(plan, post); len(failures) == 0 {
		t.Fatal("wrong actual candidate accepted")
	}
}
