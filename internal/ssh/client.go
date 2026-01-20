package ssh

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.eggybyte.com/frpctl/internal/output"

	"golang.org/x/crypto/ssh"
)

type Client struct {
	conn *ssh.Client
}

func NewClient(host, user, keyPath string, port int) (*Client, error) {
	expandedPath, err := expandPath(keyPath)
	if err != nil {
		return nil, fmt.Errorf("expand key path: %w", err)
	}

	key, err := os.ReadFile(expandedPath)
	if err != nil {
		return nil, fmt.Errorf("read key file: %w", err)
	}

	signer, err := ssh.ParsePrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}

	config := &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{
			ssh.PublicKeys(signer),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         10 * time.Second,
	}

	addr := fmt.Sprintf("%s:%d", host, port)
	conn, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		return nil, fmt.Errorf("dial ssh: %w", err)
	}

	return &Client{conn: conn}, nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}

func (c *Client) Execute(cmd string) (string, error) {
	session, err := c.conn.NewSession()
	if err != nil {
		return "", fmt.Errorf("create session: %w", err)
	}
	defer session.Close()

	output, err := session.CombinedOutput(cmd)
	if err != nil {
		return string(output), fmt.Errorf("execute command: %w", err)
	}

	return string(output), nil
}

func (c *Client) UploadFile(localPath, remotePath string) error {
	if !filepath.IsAbs(remotePath) && !strings.HasPrefix(remotePath, "/") {
		return fmt.Errorf("remote path must be absolute: %s", remotePath)
	}

	localFile, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("open local file: %w", err)
	}
	defer localFile.Close()

	fileInfo, err := localFile.Stat()
	if err != nil {
		return fmt.Errorf("stat local file: %w", err)
	}

	remoteDir := filepath.Dir(remotePath)
	escapedDir := strings.ReplaceAll(remoteDir, "'", "'\"'\"'")
	needsSudoForDir := strings.HasPrefix(remoteDir, "/usr/local/bin/") || 
		strings.HasPrefix(remoteDir, "/etc/") || 
		strings.HasPrefix(remoteDir, "/usr/bin/") ||
		strings.HasPrefix(remoteDir, "/opt/")
	
	dirCmd := fmt.Sprintf("mkdir -p '%s'", escapedDir)
	if needsSudoForDir {
		dirCmd = fmt.Sprintf("sudo mkdir -p '%s'", escapedDir)
	}
	if _, err := c.Execute(dirCmd); err != nil {
		return fmt.Errorf("create remote directory: %w", err)
	}

	needsSudo := strings.HasPrefix(remotePath, "/usr/local/bin/") || 
		strings.HasPrefix(remotePath, "/etc/") || 
		strings.HasPrefix(remotePath, "/usr/bin/") ||
		strings.HasPrefix(remotePath, "/opt/")

	var tempPath string
	var finalPath string
	if needsSudo {
		tempPath = fmt.Sprintf("/tmp/%s.tmp", filepath.Base(remotePath))
		finalPath = remotePath
	} else {
		tempPath = remotePath
		finalPath = ""
	}

	session, err := c.conn.NewSession()
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	defer session.Close()

	w, err := session.StdinPipe()
	if err != nil {
		return fmt.Errorf("create stdin pipe: %w", err)
	}

	escapedTempPath := strings.ReplaceAll(tempPath, "'", "'\"'\"'")
	if err := session.Start(fmt.Sprintf("cat > '%s'", escapedTempPath)); err != nil {
		return fmt.Errorf("start remote command: %w", err)
	}

	reader := io.Reader(localFile)
	if fileInfo.Size() > 0 {
		progressWriter := newProgressWriter(filepath.Base(localPath), fileInfo.Size())
		reader = io.TeeReader(localFile, progressWriter)
	}

	waitChan := make(chan error, 1)
	go func() {
		waitChan <- session.Wait()
	}()

	copyChan := make(chan error, 1)
	go func() {
		_, err := io.Copy(w, reader)
		copyChan <- err
	}()

	var copyErr error
	select {
	case copyErr = <-copyChan:
		if copyErr != nil {
			w.Close()
			waitErr := <-waitChan
			if waitErr != nil {
				return fmt.Errorf("copy file: %w (remote error: %v)", copyErr, waitErr)
			}
			return fmt.Errorf("copy file: %w", copyErr)
		}
		if err := w.Close(); err != nil {
			return fmt.Errorf("close stdin: %w", err)
		}
		if err := <-waitChan; err != nil {
			return fmt.Errorf("remote command failed: %w", err)
		}
	case waitErr := <-waitChan:
		w.Close()
		if waitErr != nil {
			copyErr = <-copyChan
			if copyErr != nil {
				return fmt.Errorf("remote command failed: %w (copy error: %v)", waitErr, copyErr)
			}
			return fmt.Errorf("remote command failed: %w", waitErr)
		}
		copyErr = <-copyChan
		if copyErr != nil {
			return fmt.Errorf("copy file: %w", copyErr)
		}
	}

	if finalPath != "" {
		escapedFinalPath := strings.ReplaceAll(finalPath, "'", "'\"'\"'")
		escapedTempPath := strings.ReplaceAll(tempPath, "'", "'\"'\"'")
		if _, err := c.Execute(fmt.Sprintf("sudo mv '%s' '%s'", escapedTempPath, escapedFinalPath)); err != nil {
			return fmt.Errorf("move file to final location: %w", err)
		}
	}

	return nil
}

type progressWriter struct {
	name        string
	totalBytes  int64
	transferred int64
	lastUpdate  time.Time
	interval    time.Duration
}

func newProgressWriter(name string, totalBytes int64) *progressWriter {
	return &progressWriter{
		name:       name,
		totalBytes: totalBytes,
		interval:   200 * time.Millisecond,
	}
}

func (p *progressWriter) Write(data []byte) (int, error) {
	n := len(data)
	p.transferred += int64(n)

	now := time.Now()
	if now.Sub(p.lastUpdate) < p.interval && p.transferred < p.totalBytes {
		return n, nil
	}
	p.lastUpdate = now

	percent := float64(p.transferred) / float64(p.totalBytes) * 100
	if p.transferred >= p.totalBytes {
		output.ProgressDone(
			"Uploading %s: %s / %s (%.1f%%)",
			p.name,
			formatBytes(p.transferred),
			formatBytes(p.totalBytes),
			percent,
		)
	} else {
		output.Progress(
			"Uploading %s: %s / %s (%.1f%%)",
			p.name,
			formatBytes(p.transferred),
			formatBytes(p.totalBytes),
			percent,
		)
	}

	return n, nil
}

func formatBytes(value int64) string {
	const unit = int64(1024)
	if value < unit {
		return fmt.Sprintf("%d B", value)
	}
	div := unit
	exp := 0
	for n := value / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(value)/float64(div), "KMGTPE"[exp])
}

func (c *Client) FileExists(path string) (bool, error) {
	output, err := c.Execute(fmt.Sprintf("test -f %s && echo exists || echo not", path))
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(output) == "exists", nil
}

func (c *Client) DetectPlatform() (osType, arch string, err error) {
	osOutput, err := c.Execute("uname -s | tr '[:upper:]' '[:lower:]'")
	if err != nil {
		return "", "", fmt.Errorf("detect OS: %w", err)
	}
	osType = strings.TrimSpace(osOutput)

	archOutput, err := c.Execute("uname -m")
	if err != nil {
		return "", "", fmt.Errorf("detect arch: %w", err)
	}
	archRaw := strings.TrimSpace(archOutput)

	switch archRaw {
	case "x86_64":
		arch = "amd64"
	case "aarch64", "arm64":
		arch = "arm64"
	case "i386", "i686":
		arch = "386"
	default:
		return "", "", fmt.Errorf("unsupported architecture: %s", archRaw)
	}

	switch osType {
	case "linux", "darwin":
	default:
		return "", "", fmt.Errorf("unsupported OS: %s", osType)
	}

	return osType, arch, nil
}

func (c *Client) DownloadBinary(url, targetPath string) error {
	escapedPath := strings.ReplaceAll(targetPath, "'", "'\"'\"'")
	escapedURL := strings.ReplaceAll(url, "'", "'\"'\"'")
	
	cmd := fmt.Sprintf("curl -fsSL '%s' -o '%s' || wget -qO '%s' '%s'", escapedURL, escapedPath, escapedPath, escapedURL)
	if _, err := c.Execute(cmd); err != nil {
		return fmt.Errorf("download binary: %w", err)
	}
	return nil
}

func (c *Client) ExtractTarGz(tarGzPath, targetPath, binaryName string) error {
	escapedTarGz := strings.ReplaceAll(tarGzPath, "'", "'\"'\"'")
	escapedTarget := strings.ReplaceAll(targetPath, "'", "'\"'\"'")
	escapedBinaryName := strings.ReplaceAll(binaryName, "'", "'\"'\"'")
	
	extractDir := "/tmp/frp_extract"
	cmd := fmt.Sprintf("mkdir -p '%s' && tar -xzf '%s' -C '%s' && find '%s' -name '%s' -type f -exec mv {} '%s' \\; && rm -rf '%s' '%s'", 
		extractDir, escapedTarGz, extractDir, extractDir, escapedBinaryName, escapedTarget, extractDir, escapedTarGz)
	if _, err := c.Execute(cmd); err != nil {
		return fmt.Errorf("extract binary: %w", err)
	}
	return nil
}

func expandPath(path string) (string, error) {
	if len(path) > 0 && path[0] == '~' {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, path[1:])
	}
	return filepath.Abs(path)
}
