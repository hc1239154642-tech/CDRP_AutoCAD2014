package main

// Offline PDF cross-audit. A matching filename and valid PDF structure do not
// prove provenance, CAD window, fonts, XREF resolution, or visual correctness.
import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const m06CrossProtocol = "CDRP_M06_CROSS_AUDIT_V1"

type M06CrossRequest struct {
	M06FusionOptions
	OutputDir string \`json:"output_dir"\`
}
type M06CrossReceipt struct {
	Source              string  \`json:"source"\`
	SourceSHA256        string  \`json:"source_sha256"\`
	FrameHandle         string  \`json:"frame_handle"\`
	CandidateNo         int     \`json:"candidate_no"\`
	FilenameStem        string  \`json:"filename_stem"\`
	ExpectedPaper       string  \`json:"expected_paper"\`
	ExpectedOrientation string  \`json:"expected_orientation"\`
	ExpectedWindow      *L5Rect \`json:"expected_window,omitempty"\`
	PDFFile             string  \`json:"pdf_file"\`
	PDFSHA256           string  \`json:"pdf_sha256,omitempty"\`
	PDFBytes            int64   \`json:"pdf_bytes,omitempty"\`
	PDFPages            int     \`json:"pdf_pages"\`
	StructureChecked    bool    \`json:"structure_checked"\`
	SourceHashMatches   bool    \`json:"source_hash_matches"\`
	PaperMatches        bool    \`json:"paper_matches"\`
	Status              string  \`json:"status"\`
	Blockers            []string \`json:"blockers"\`
	HumanVisualApproved bool    \`json:"human_visual_approved"\`
	CadWindowVerified   bool    \`json:"cad_window_verified"\`
	XrefFoundAtVerified bool    \`json:"xref_found_at_verified"\`
}
type M06CrossReport struct {
	Protocol         string            \`json:"protocol"\`
	Mode             string            \`json:"mode"\`
	ManifestSHA256   string            \`json:"manifest_sha256"\`
	Total            int               \`json:"total"\`
	StructuralPass   int               \`json:"structural_pass"\`
	MissingOrInvalid int               \`json:"missing_or_invalid"\`
	PrintCalls       int               \`json:"print_calls"\`
	Approved         int               \`json:"approved"\`
	Queue            []M06CrossReceipt \`json:"queue"\`
	Status           string            \`json:"status"\`
}

func m06ManifestHash(manifest M06FusionManifest) string {
	raw, _ := json.Marshal(manifest)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func m06ValidStem(stem string) bool {
	if len(stem) == 0 || len(stem) > 170 {
		return false
	}
	for _, r := range stem {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}
func m06PDFInfo(ctx context.Context, path, paper string) (map[string]any, error) {
	folder, name := filepath.Dir(path), filepath.Base(path)
	req := M06PDFRequest{Action: "verify", Folder: folder, Inputs: []string{name}, ExpectedPaper: paper, ExpectedPages: 1}
	return m06RunPDFTool(ctx, req)
}
func m06PDFOrientationMatches(report map[string]any, expected string) bool {
	if expected != "LANDSCAPE" && expected != "PORTRAIT" {
		return false
	}
	pages, ok := report["page_info"].([]any)
	if !ok || len(pages) != 1 {
		return false
	}
	page, ok := pages[0].(map[string]any)
	if !ok {
		return false
	}
	return page["effective_orientation"] == expected && page["paper_size_match"] == true
}

func m06CrossAudit(ctx context.Context, manifest M06FusionManifest, outputDir string) (M06CrossReport, error) {
	report := M06CrossReport{
		Protocol: m06CrossProtocol, Mode: "OFFLINE_PDF_CROSS_CHECK_NO_CAD_NO_PRINT",
		ManifestSHA256: m06ManifestHash(manifest), Total: len(manifest.Sheets),
		PrintCalls: 0, Approved: 0, Queue: make([]M06CrossReceipt, 0, len(manifest.Sheets)),
		Status: "VISUAL_AND_CAD_PROVENANCE_UNVERIFIED",
	}
	if manifest.Protocol != "CDRP_M06_FUSION_MANIFEST_V1" || manifest.M06PrintAllowed ||
		manifest.Executable != 0 || manifest.M04WriteAllowed || len(manifest.Sheets) == 0 ||
		len(manifest.Sheets) > 2000 || manifest.Blocked != len(manifest.Sheets) {
		return report, errors.New("only evidence-bound, fully blocked manifests are accepted")
	}
	for _, sheet := range manifest.Sheets {
		if sheet.Status != "BLOCKED" || len(sheet.Blockers) == 0 {
			return report, errors.New("unblocked sheet is refused by PDF cross-audit")
		}
	}
	if outputDir == "" {
		return report, errors.New("output folder required")
	}
	dir, err := filepath.Abs(outputDir)
	if err != nil {
		return report, err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return report, err
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return report, errors.New("PDF folder unavailable")
	}

	sourceHashes := map[string]string{}
	pdfPaths := map[string]bool{}
	for _, sheet := range manifest.Sheets {
		receipt := M06CrossReceipt{
			Source: sheet.Source, SourceSHA256: sheet.SourceSHA256, FrameHandle: sheet.FrameHandle,
			CandidateNo: sheet.CandidateNo, FilenameStem: sheet.FilenameStem,
			ExpectedPaper: sheet.Paper, ExpectedOrientation: sheet.Orientation,
			ExpectedWindow: sheet.WorldBounds, Status: "BLOCKED",
			Blockers: append([]string{}, sheet.Blockers...),
			HumanVisualApproved: false, CadWindowVerified: false, XrefFoundAtVerified: false,
		}
		receipt.Blockers = m06AppendOnce(receipt.Blockers, "CAD_PDF_PROVENANCE_UNVERIFIED")
		receipt.Blockers = m06AppendOnce(receipt.Blockers, "PLOTTED_WINDOW_FONTS_AND_XREF_NOT_VISUALLY_ACCEPTED")

		if sheet.SourceSHA256 != "" {
			key := pathKey(sheet.Source)
			hash, known := sourceHashes[key]
			if !known {
				hash, _ = shaFile(sheet.Source)
				sourceHashes[key] = hash
			}
			receipt.SourceHashMatches = strings.EqualFold(hash, sheet.SourceSHA256)
		}
		if !receipt.SourceHashMatches {
			receipt.Blockers = m06AppendOnce(receipt.Blockers, "DWG_HASH_CHANGED_OR_UNREADABLE")
		}
		if sheet.FilenameStem == "" || !m06ValidStem(sheet.FilenameStem) {
			receipt.Blockers = m06AppendOnce(receipt.Blockers, "INVALID_SHEET_OUTPUT_NAME")
			report.MissingOrInvalid++
			report.Queue = append(report.Queue, receipt)
			continue
		}

		filename := sheet.FilenameStem + ".pdf"
		receipt.PDFFile = filename
		key := strings.ToLower(filename)
		if pdfPaths[key] {
			receipt.Blockers = m06AppendOnce(receipt.Blockers, "DUPLICATE_PDF_OUTPUT_NAME")
			report.MissingOrInvalid++
			report.Queue = append(report.Queue, receipt)
			continue
		}
		pdfPaths[key] = true
		pdfPath := filepath.Join(dir, filename)
		info, statErr := os.Lstat(pdfPath)
		if statErr != nil || !info.Mode().IsRegular() {
			receipt.Blockers = m06AppendOnce(receipt.Blockers, "PDF_MISSING_OR_NOT_REGULAR")
			report.MissingOrInvalid++
			report.Queue = append(report.Queue, receipt)
			continue
		}
		if sheet.Paper == "" || sheet.WorldBounds == nil || !sheet.OutputPDF {
			receipt.Blockers = m06AppendOnce(receipt.Blockers, "PAPER_OR_WINDOW_NOT_MEASURED")
			report.MissingOrInvalid++
			report.Queue = append(report.Queue, receipt)
			continue
		}
		if ctx.Err() != nil {
			return report, ctx.Err()
		}

		before, hashErr := shaFile(pdfPath)
		if hashErr != nil {
			receipt.Blockers = m06AppendOnce(receipt.Blockers, "PDF_HASH_FAILED")
		} else {
			result, checkErr := m06PDFInfo(ctx, pdfPath, sheet.Paper)
			if checkErr != nil {
				receipt.Blockers = m06AppendOnce(receipt.Blockers, "PDF_STRUCTURE_OR_PAPER_INVALID")
			} else {
				after, afterErr := shaFile(pdfPath)
				finalInfo, sizeErr := os.Stat(pdfPath)
				if afterErr != nil || sizeErr != nil || before != after ||
					!strings.EqualFold(fmt.Sprint(result["sha256"]), before) {
					receipt.Blockers = m06AppendOnce(receipt.Blockers, "PDF_CHANGED_DURING_CHECK")
				} else if result["status"] == "STRUCTURE_CHECKED_VISUAL_UNVERIFIED" &&
					result["pages"] == float64(1) && m06PDFOrientationMatches(result, sheet.Orientation) {
					receipt.PDFSHA256 = before
					receipt.PDFBytes = finalInfo.Size()
					receipt.PDFPages = 1
					receipt.StructureChecked = true
					receipt.PaperMatches = true
					report.StructuralPass++
					receipt.Status = "STRUCTURE_CHECKED_CAD_UNVERIFIED"
				} else {
					receipt.Blockers = m06AppendOnce(receipt.Blockers, "PDF_PAGE_ORIENTATION_OR_CHECK_RESULT_INVALID")
				}
			}
		}
		if !receipt.StructureChecked {
			report.MissingOrInvalid++
		}
		report.Queue = append(report.Queue, receipt)
	}

	// A DWG may change while PDFs are being parsed. Discard the whole report.
	for _, receipt := range report.Queue {
		hash, err := shaFile(receipt.Source)
		if receipt.SourceSHA256 != "" && (err != nil || !strings.EqualFold(hash, receipt.SourceSHA256)) {
			return report, fmt.Errorf("source DWG changed during cross-audit: %s", receipt.Source)
		}
	}
	return report, nil
}

// This gate reports what is still needed; it never starts a plot command.
func m06PrintTrialGate(report M06CrossReport) string {
	if report.Total != 1 || report.StructuralPass != 1 {
		return "ONE_FRAME_REAL_CAD_TRIAL_NOT_ACCEPTED"
	}
	if report.Approved != 0 || report.PrintCalls != 0 {
		return "INVALID_CROSS_AUDIT_AUTHORITY"
	}
	return "CAD_PLOT_WINDOW_AND_VISUAL_REVIEW_REQUIRED"
}
func m06QueuedDryRun(ctx context.Context, report M06CrossReport) []string {
	statuses := make([]string, 0, len(report.Queue))
	for _, receipt := range report.Queue {
		if ctx.Err() != nil {
			statuses = append(statuses, "CANCELED")
		} else if !receipt.StructureChecked {
			statuses = append(statuses, "BLOCKED_NO_VALID_PDF")
		} else {
			statuses = append(statuses, "BLOCKED_AWAITING_CAD_AND_VISUAL_APPROVAL")
		}
	}
	return statuses
}
