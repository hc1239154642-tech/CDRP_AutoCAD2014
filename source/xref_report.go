package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type xrefReportKey struct{}

func withXrefReport(ctx context.Context, console, core string) (context.Context, func(), error) {
	dll, cleanup, err := buildCADModule(ctx, console, core, "xref_report.cs")
	if err != nil {
		return ctx, nil, err
	}
	return context.WithValue(ctx, xrefReportKey{}, dll), cleanup, nil
}

func buildCADModule(ctx context.Context, console, core, asset string) (string, func(), error) {
	folder, err := os.MkdirTemp(filepath.Dir(core), "cad_module_")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(folder) }
	source := filepath.Join(folder, asset)
	dll := filepath.Join(folder, strings.TrimSuffix(asset, ".cs")+".dll")
	code, err := assets.ReadFile(asset)
	if err == nil {
		err = os.WriteFile(source, code, 0600)
	}
	if err != nil {
		cleanup()
		return "", nil, err
	}

	// Build against the exact managed API installed alongside this Core Console.
	framework := filepath.Join(os.Getenv("SystemRoot"), "Microsoft.NET", "Framework", "v4.0.30319", "csc.exe")
	args := []string{"/nologo", "/target:library", "/out:" + dll}
	for _, assembly := range []string{"acdbmgd.dll", "accoremgd.dll", "acmgd.dll"} {
		args = append(args, "/reference:"+filepath.Join(filepath.Dir(console), assembly))
	}
	args = append(args, source)
	if output, err := exec.CommandContext(ctx, framework, args...).CombinedOutput(); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("无法使用 AutoCAD 2014 程序集编译 CAD 模块：%w (%s)", err, trimStr(fromANSI(output), 1000))
	}
	return dll, cleanup, nil
}

func xrefReaderExpression(core, taskDir, dll string, loadDLL bool) (string, error) {
	directory, err := lispString(filepath.Dir(dll) + ";" + filepath.Dir(core) + ";" + taskDir)
	if err != nil {
		return "", err
	}
	expression := "(setq cdrp:trusted (getvar \"TRUSTEDPATHS\"))\n" +
		"(setvar \"TRUSTEDPATHS\" (strcat cdrp:trusted \";\" " + directory + "))\n"
	if loadDLL {
		path, err := lispString(dll)
		if err != nil {
			return "", err
		}
		expression += "(command \"_.NETLOAD\" " + path + ")\n"
	}
	return expression, nil
}

func mergeXrefReport(raw, report string) (string, error) {
	entries := strings.Split(strings.TrimRight(report, "\r\n"), "\n")
	if strings.TrimSpace(entries[len(entries)-1]) != "COMPLETE" {
		return "", errors.New("AutoCAD 外参图读取未完成")
	}
	var merged strings.Builder
	merged.WriteString(raw)
	merged.WriteString("\nXREF_REPORT_COMPLETE\n")
	for _, line := range entries[:len(entries)-1] {
		fields := strings.Split(strings.TrimRight(line, "\r"), "\t")
		switch {
		case len(fields) == 9 && fields[0] == "FRAME",
			len(fields) == 2 && (fields[0] == "FRAME_ERROR" || fields[0] == "PLOT_LAYOUT_NAME"):
			merged.WriteString(strings.Join(fields, "\t") + "\n")
		case len(fields) == 3:
			merged.WriteString("XREF_FOUND\t" + strings.Join(fields, "\t") + "\n")
		default:
			return "", errors.New("AutoCAD 外参图报告格式无效")
		}
	}
	return merged.String(), nil
}

func xrefPathType(path string) string {
	path = strings.TrimSpace(path)
	switch {
	case path == "", !strings.ContainsAny(path, "\\/:"):
		return "无路径"
	case filepath.IsAbs(path), xrefPathIsAbsolute(path):
		return "绝对路径"
	default:
		return "相对路径"
	}
}

func xrefPathIsAbsolute(path string) bool {
	path = strings.ReplaceAll(path, "\\", "/")
	return strings.HasPrefix(path, "//") ||
		(len(path) >= 3 && ((path[0] >= 'A' && path[0] <= 'Z') || (path[0] >= 'a' && path[0] <= 'z')) &&
			path[1] == ':' && path[2] == '/')
}

func savedPathPointsTo(saved, target, host string) bool {
	if canonicalXref(saved) == canonicalXref(target) {
		return saved != ""
	}
	// A basename can fall back to the CAD search path. Keep replacements
	// explicit for no-path references.
	relative := strings.ReplaceAll(saved, "\\", "/")
	if host == "" || xrefPathType(saved) != "相对路径" ||
		strings.HasPrefix(relative, "/") || strings.Contains(relative, ":") {
		return false
	}
	resolved := filepath.Join(filepath.Dir(host), filepath.FromSlash(relative))
	return canonicalXref(resolved) == canonicalXref(target)
}

func decodeXrefField(value string) string {
	raw, _ := base64.StdEncoding.DecodeString(value)
	return string(raw)
}

func loadedAt(x Xref, target string) bool {
	return x.Status == "Resolved" && filepath.IsAbs(x.FoundAt) &&
		pathKey(x.FoundAt) == pathKey(target)
}
