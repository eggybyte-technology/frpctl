package download

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	FRPRepo = "fatedier/frp"
)

func DownloadFRP(version, binDir string) error {
	if version == "" {
		return fmt.Errorf("frp version is required")
	}

	osType, arch, err := detectPlatform()
	if err != nil {
		return fmt.Errorf("detect platform: %w", err)
	}

	url := fmt.Sprintf("https://github.com/%s/releases/download/v%s/frp_%s_%s_%s.tar.gz",
		FRPRepo, version, version, osType, arch)

	if err := os.MkdirAll(binDir, 0755); err != nil {
		return fmt.Errorf("create bin directory: %w", err)
	}

	frpsPath := filepath.Join(binDir, "frps")
	frpcPath := filepath.Join(binDir, "frpc")

	if fileExists(frpsPath) && fileExists(frpcPath) {
		return nil
	}

	resp, err := http.Get(url)
	if err != nil {
		return fmt.Errorf("download frp: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: status %d", resp.StatusCode)
	}

	totalSize := resp.ContentLength
	progressReader := newProgressReader(resp.Body, totalSize, version)

	gzReader, err := gzip.NewReader(progressReader)
	if err != nil {
		return fmt.Errorf("create gzip reader: %w", err)
	}
	defer gzReader.Close()

	tarReader := tar.NewReader(gzReader)
	prefix := fmt.Sprintf("frp_%s_%s_%s/", version, osType, arch)

	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar: %w", err)
		}

		if !strings.HasPrefix(header.Name, prefix) {
			continue
		}

		name := strings.TrimPrefix(header.Name, prefix)
		if name != "frps" && name != "frpc" {
			continue
		}

		targetPath := filepath.Join(binDir, name)
		if err := extractFile(tarReader, targetPath, header.Mode); err != nil {
			return fmt.Errorf("extract %s: %w", name, err)
		}
	}

	fmt.Fprintf(os.Stderr, "\n")
	return nil
}

func DownloadFRPBinary(version, binaryName, targetDir string) error {
	if version == "" {
		return fmt.Errorf("frp version is required")
	}
	if binaryName != "frps" && binaryName != "frpc" {
		return fmt.Errorf("invalid binary name: %s (must be frps or frpc)", binaryName)
	}

	targetPath := filepath.Join(targetDir, binaryName)
	if fileExists(targetPath) {
		return nil
	}

	osType, arch, err := detectPlatform()
	if err != nil {
		return fmt.Errorf("detect platform: %w", err)
	}

	url := fmt.Sprintf("https://github.com/%s/releases/download/v%s/frp_%s_%s_%s.tar.gz",
		FRPRepo, version, version, osType, arch)

	resp, err := http.Get(url)
	if err != nil {
		return fmt.Errorf("download frp: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: status %d", resp.StatusCode)
	}

	totalSize := resp.ContentLength
	progressReader := newProgressReader(resp.Body, totalSize, version)

	gzReader, err := gzip.NewReader(progressReader)
	if err != nil {
		return fmt.Errorf("create gzip reader: %w", err)
	}
	defer gzReader.Close()

	tarReader := tar.NewReader(gzReader)
	prefix := fmt.Sprintf("frp_%s_%s_%s/", version, osType, arch)

	found := false
	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar: %w", err)
		}

		if !strings.HasPrefix(header.Name, prefix) {
			continue
		}

		name := strings.TrimPrefix(header.Name, prefix)
		if name != binaryName {
			continue
		}

		if err := extractFile(tarReader, targetPath, header.Mode); err != nil {
			return fmt.Errorf("extract %s: %w", binaryName, err)
		}
		found = true
		break
	}

	fmt.Fprintf(os.Stderr, "\n")
	if !found {
		return fmt.Errorf("binary %s not found in archive", binaryName)
	}

	return nil
}

type progressReader struct {
	reader     io.Reader
	total      int64
	downloaded int64
	lastUpdate time.Time
	version    string
}

func newProgressReader(reader io.Reader, total int64, version string) *progressReader {
	return &progressReader{
		reader:     reader,
		total:      total,
		downloaded: 0,
		lastUpdate: time.Now(),
		version:    version,
	}
}

func (pr *progressReader) Read(p []byte) (int, error) {
	n, err := pr.reader.Read(p)
	pr.downloaded += int64(n)

	now := time.Now()
	if now.Sub(pr.lastUpdate) >= 200*time.Millisecond {
		pr.updateProgress()
		pr.lastUpdate = now
	}

	return n, err
}

func (pr *progressReader) updateProgress() {
	if pr.total <= 0 {
		fmt.Fprintf(os.Stderr, "\r→ Downloading FRP v%s... %s", pr.version, formatBytes(pr.downloaded))
		return
	}

	percent := float64(pr.downloaded) / float64(pr.total) * 100
	fmt.Fprintf(os.Stderr, "\r→ Downloading FRP v%s... %s / %s (%.1f%%)", 
		pr.version,
		formatBytes(pr.downloaded), 
		formatBytes(pr.total), 
		percent)
}

func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func detectPlatform() (osType, arch string, err error) {
	osType = runtime.GOOS
	arch = runtime.GOARCH

	switch osType {
	case "linux", "darwin", "windows":
	default:
		return "", "", fmt.Errorf("unsupported OS: %s", osType)
	}

	switch arch {
	case "amd64":
	case "arm64":
		if osType == "linux" {
			arch = "arm64"
		}
	case "386":
		if osType == "linux" {
			arch = "386"
		} else {
			return "", "", fmt.Errorf("unsupported architecture: %s/%s", osType, arch)
		}
	default:
		return "", "", fmt.Errorf("unsupported architecture: %s/%s", osType, arch)
	}

	return osType, arch, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func extractFile(reader io.Reader, targetPath string, mode int64) error {
	file, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return err
	}
	defer file.Close()

	if _, err := io.Copy(file, reader); err != nil {
		return err
	}

	if err := os.Chmod(targetPath, 0755); err != nil {
		return err
	}

	return nil
}
