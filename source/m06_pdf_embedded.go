package main

// The 29-byte marker is deliberately not executable. Portable release builds
// must replace it with a real, hash-verified Windows PE worker before shipping.
import (
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

//go:embed embedded_pdf_worker.exe
var m06BundledWorker []byte

func m06HasBundledWorker() bool {
	return len(m06BundledWorker) > 128*1024 && len(m06BundledWorker) >= 2 &&
		m06BundledWorker[0] == 'M' && m06BundledWorker[1] == 'Z'
}

func m06PrepareBundledWorker() (string, error) {
	if runtime.GOOS != "windows" || !m06HasBundledWorker() {
		return "", errors.New("Windows portable PDF worker is not embedded")
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(m06BundledWorker))
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("PDF runtime cache path: %w", err)
	}
	dir := filepath.Join(cache, "CDRP2014", "pdf_runtime", digest[:20])
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, "cdrp_pdf_worker.exe")
	verify := func() bool {
		info, err := os.Lstat(dest)
		if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(m06BundledWorker)) {
			return false
		}
		data, err := os.ReadFile(dest)
		return err == nil && sha256.Sum256(data) == sha256.Sum256(m06BundledWorker)
	}
	if verify() {
		return dest, nil
	}
	if _, err := os.Lstat(dest); err == nil {
		return "", errors.New("cached PDF worker does not match embedded SHA-256")
	} else if !os.IsNotExist(err) {
		return "", err
	}
	temp, err := os.CreateTemp(dir, ".pdf_worker_*.tmp")
	if err != nil {
		return "", err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(m06BundledWorker); err != nil {
		_ = temp.Close()
		return "", err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return "", err
	}
	if err := temp.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(tempName, 0700); err != nil {
		return "", err
	}
	if err := os.Rename(tempName, dest); err != nil {
		if verify() {
			return dest, nil
		}
		return "", fmt.Errorf("publish embedded worker: %w", err)
	}
	if !verify() {
		return "", errors.New("PDF worker SHA-256 verification failed after extraction")
	}
	return dest, nil
}

func m06BundledWorkerStatus() string {
	if m06HasBundledWorker() {
		return "EMBEDDED_WINDOWS_WORKER"
	}
	if os.Getenv("CDRP_PDF_BUNDLED_ONLY") == "1" {
		return "BUNDLE_MISSING_BLOCKED"
	}
	return "DEVELOPER_EXTERNAL_PYTHON"
}
