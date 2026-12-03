package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const l5ContractFixture = "BEGIN\tCDRP_L5_MEASURE_V1\tMEASURE\t19.1s (LMS Tech)\tTest2014.dwg\n" +
	"UNITS\t4\tDWG_INSUNITS_ONLY\n" +
	"BLOCK\tA2 TK\t0.000000000000,0.000000000000,0.000000000000\t0.000000000000,0.000000000000,0.000000000000\t594.000000000000,420.000000000000,0.000000000000\tSINGLE_RECTANGLE_CANDIDATE_UNVERIFIED\t1\n" +
	"INSERT\tMODEL\t3E4\tA2 TK\t10.000000000000,20.000000000000,0.000000000000\t1.000000000000\t1.000000000000\t1.000000000000\t0.000000000000\t0.000000000000,0.000000000000,1.000000000000\t\t\tBBOX_UNAVAILABLE\n" +
	"TEXT\tBLOCK:A2 TK\t40A\tTEXT\tSTANDARD\t12.000000000000,34.000000000000,0.000000000000\t\t0.000000000000\t3.500000000000\t0.800000000000\t0\t0\t0.000000000000,0.000000000000,1.000000000000\t0.000000000000,0.000000000000,0.000000000000\t20.000000000000,3.000000000000,0.000000000000\t\t\tTEXTBOX_LOCAL_ONLY\n" +
	"XREF\tA2_REF\t..\\old\\frameA.dwg\t4\t\tFOUND_AT_NOT_VERIFIED\n" +
	"COUNTS\t1\t1\t1\t1\nRESULT\tMEASURED\n"

func TestL5ContractParserIsReadOnlyAndConservative(t *testing.T) {
	got, err := parseL5Measure("source.dwg", l5ContractFixture, "sha256")
	if err != nil {
		t.Fatal(err)
	}
	if got.GeometryApproved || got.M04WriteAllowed || got.M06PrintAllowed {
		t.Fatal("measurement must never grant geometry-write or print permission")
	}
	if len(got.Blocks) != 1 || len(got.Inserts) != 1 || len(got.Texts) != 1 || len(got.Xrefs) != 1 {
		t.Fatalf("incomplete audit: %#v", got)
	}
	if got.Xrefs[0].FoundAt != "" || got.Xrefs[0].Status != "FOUND_AT_NOT_VERIFIED" {
		t.Fatal("Found At must remain explicitly unverified")
	}
	if got.Texts[0].WidthSemantics != "WIDTH_FACTOR" || got.Texts[0].DXF11Semantics != "ALIGNMENT_POINT" {
		t.Fatal("TEXT DXF semantics were misinterpreted")
	}
}

func TestL5ContractParserRejectsCorruptAndForgedEvidence(t *testing.T) {
	cases := map[string]string{
		"missing begin":         strings.Replace(l5ContractFixture, "BEGIN\tCDRP_L5_MEASURE_V1\tMEASURE\t19.1s (LMS Tech)\tTest2014.dwg\n", "", 1),
		"missing counts":        strings.Replace(l5ContractFixture, "COUNTS\t1\t1\t1\t1\n", "", 1),
		"missing result":        strings.Replace(l5ContractFixture, "RESULT\tMEASURED\n", "", 1),
		"forged found at":       strings.Replace(l5ContractFixture, "\t\tFOUND_AT_NOT_VERIFIED", "\tC:\\fake\\frame.dwg\tFOUND_AT_NOT_VERIFIED", 1),
		"invalid coordinate":    strings.Replace(l5ContractFixture, "594.000000000000", "NaN", 1),
		"unknown record":        strings.Replace(l5ContractFixture, "TEXT\tBLOCK:A2 TK", "MAGIC\tBLOCK:A2 TK", 1),
		"extra trailing record": l5ContractFixture + "XREF\tEXTRA\tpath\t4\t\tFOUND_AT_NOT_VERIFIED\n",
		"count mismatch":        strings.Replace(l5ContractFixture, "COUNTS\t1\t1\t1\t1", "COUNTS\t1\t2\t1\t1", 1),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := parseL5Measure("source.dwg", raw, "sha256"); err == nil {
				t.Fatal("corrupt or forged measurement accepted")
			}
		})
	}
}

func TestL5ExpressionUsesDedicatedReadOnlyEntrypoint(t *testing.T) {
	got, err := makeExpression("MEASURE", "C:\\l5_measure.lsp", "C:\\report.tsv", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "(cdrp:l5-run ") || strings.Contains(got, "(cdrp:run ") {
		t.Fatalf("MEASURE did not use the dedicated L5 entrypoint: %s", got)
	}
	if _, err := makeExpression("MEASURE", "C:\\l5_measure.lsp", "C:\\report.tsv", []Change{{Kind: "TEXT"}}); err == nil {
		t.Fatal("MEASURE accepted mutation instructions")
	}
}

func TestL5SnapshotIsExclusiveAndByteVerified(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "original.dwg")
	original := []byte("immutable DWG fixture")
	if err := os.WriteFile(source, original, 0600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := makeL5StagingCopy(source, root, "CDRP_L5_TEST_")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(snapshot)
	if snapshot == source {
		t.Fatal("snapshot aliases original")
	}
	got, err := os.ReadFile(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(original) {
		t.Fatal("snapshot bytes differ from source")
	}
	after, err := os.ReadFile(source)
	if err != nil || string(after) != string(original) {
		t.Fatal("original source changed during snapshot")
	}
	again, err := makeL5StagingCopy(source, root, "CDRP_L5_TEST_")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(again)
	if again == snapshot {
		t.Fatal("snapshot path was reused")
	}
}

func TestL5SnapshotRejectsMissingSourceAndCleansPartialOutput(t *testing.T) {
	root := t.TempDir()
	if _, err := makeL5StagingCopy(filepath.Join(root, "missing.dwg"), root, "CDRP_L5_TEST_"); err == nil {
		t.Fatal("missing source accepted")
	}
	blocker := filepath.Join(root, "not-a-folder")
	if err := os.WriteFile(blocker, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "original.dwg")
	if err := os.WriteFile(source, []byte("source"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := makeL5StagingCopy(source, blocker, "CDRP_L5_TEST_"); err == nil {
		t.Fatal("invalid snapshot folder accepted")
	}
	matches, err := filepath.Glob(filepath.Join(root, "CDRP_L5_TEST_*_NEEDS_REVIEW.dwg"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("partial snapshot leaked: %v", matches)
	}
}

func TestL5LispIsReadOnlyAndRejectsUnsavedDrawing(t *testing.T) {
	data, err := os.ReadFile("l5_measure.lsp")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ToLower(string(data))
	guard := strings.Index(text, "(getvar \"dbmod\")")
	open := strings.Index(text, "(open logfile")
	if guard < 0 || open < 0 || guard > open {
		t.Fatal("L5 must reject unsaved/unnamed drawings before opening or truncating a report")
	}
	for _, forbidden := range []string{"(command ", "(vl-cmdf ", "(entmod ", "(entdel ", "(entmake ", "(vla-save ", "(vla-move ", "(vla-transformby ", "(vla-put-"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("forbidden mutation primitive in read-only L5 LISP: %s", forbidden)
		}
	}
}

func TestL5SnapshotCleanupRemovesAutoCADSidecars(t *testing.T) {
	root := t.TempDir()
	stem := filepath.Join(root, "CDRP_L5_SCAN_fixture")
	snapshot := stem + ".dwg"
	for _, ext := range []string{".dwg", ".dwl", ".dwl2", ".bak"} {
		if err := os.WriteFile(stem+ext, []byte("sidecar"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cleanupL5Snapshot(snapshot)
	for _, ext := range []string{".dwg", ".dwl", ".dwl2", ".bak"} {
		if _, err := os.Stat(stem + ext); !os.IsNotExist(err) {
			t.Fatalf("temporary AutoCAD sidecar remains: %s", stem+ext)
		}
	}
}

func TestL5RectangleProbeRejectsPolylineThickness(t *testing.T) {
	data, err := os.ReadFile("l5_measure.lsp")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "(cdrp:l5-g ed 39 0.0)") {
		t.Fatal("rectangle candidate must reject LWPOLYLINE thickness; 2D frame proof cannot accept an extruded polyline")
	}
}

func TestCheckNoDWGLockRejectsDWLAndDWL2(t *testing.T) {
	dir := t.TempDir()
	dwg := filepath.Join(dir, "plan.dwg")
	if err := os.WriteFile(dwg, []byte("dwg"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkNoDWGLock(dwg); err != nil {
		t.Fatalf("unlocked DWG refused: %v", err)
	}
	for _, ext := range []string{".dwl", ".dwl2"} {
		lock := filepath.Join(dir, "plan"+ext)
		if err := os.WriteFile(lock, []byte("lock"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := checkNoDWGLock(dwg); err == nil {
			t.Fatalf("active/stale lock %s was ignored", ext)
		}
		if err := os.Remove(lock); err != nil {
			t.Fatal(err)
		}
	}
}
