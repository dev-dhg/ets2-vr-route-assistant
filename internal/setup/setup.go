package setup

import (
	"archive/zip"
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// JobStatus reports progress of an async background setup task (map extraction or Piper download).
type JobStatus struct {
	Running bool   `json:"running"`
	Step    string `json:"step,omitempty"`
	LogTail string `json:"logTail,omitempty"`
	Error   string `json:"error,omitempty"`
}

// BrowseFolder opens a native Windows folder browser dialog via PowerShell STA.
func BrowseFolder(title string) (string, error) {
	if title == "" {
		title = "Select folder"
	}
	script := `
Add-Type -AssemblyName System.Windows.Forms
$dlg = New-Object System.Windows.Forms.FolderBrowserDialog
$dlg.Description = $env:VR_BROWSE_TITLE
$dlg.ShowNewFolderButton = $false
if ($dlg.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) {
  [Console]::Out.Write($dlg.SelectedPath)
}
`
	cmd := exec.Command("powershell", "-NoProfile", "-STA", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Env = append(os.Environ(), "VR_BROWSE_TITLE="+title)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// MapProcessor runs scripts/extract-ets2-map.mjs against the user's ETS2/ATS install folder.
type MapProcessor struct {
	mu      sync.RWMutex
	status  JobStatus
	onReady func(outDir string)
}

func NewMapProcessor(onReady func(outDir string)) *MapProcessor {
	return &MapProcessor{onReady: onReady}
}

func (m *MapProcessor) Status() JobStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.status
}

// DiscoverParserRoot locates the external map parser checkout (truckermudgeon/maps).
func DiscoverParserRoot() string {
	candidates := []string{}
	if env := os.Getenv("VRVOICEASSISTANT_MAPS_ROOT"); env != "" {
		candidates = append(candidates, env)
	}
	candidates = append(candidates,
		filepath.Join(".local", "map-parser"),
		filepath.Join("..", ".local", "map-parser"),
	)
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, ".local", "map-parser"),
			filepath.Join(dir, "..", ".local", "map-parser"),
		)
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		pPkg := filepath.Join(c, "packages", "clis", "parser", "package.json")
		gPkg := filepath.Join(c, "packages", "clis", "generator", "package.json")
		if _, err := os.Stat(pPkg); err != nil {
			continue
		}
		if _, err := os.Stat(gPkg); err != nil {
			continue
		}
		if abs, err := filepath.Abs(c); err == nil {
			return abs
		}
		return c
	}
	return ""
}

func defaultMapOutputDir() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "map-data")
	}
	if abs, err := filepath.Abs("map-data"); err == nil {
		return abs
	}
	return "map-data"
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// Start launches the 3-stage map extraction pipeline directly from Go.
func (m *MapProcessor) Start(gameDir string) error {
	gameDir = strings.TrimSpace(gameDir)
	if gameDir == "" {
		return fmt.Errorf("game folder is required")
	}
	if st, err := os.Stat(gameDir); err != nil || !st.IsDir() {
		return fmt.Errorf("game folder not found: %s", gameDir)
	}
	for _, req := range []string{"base.scs", "base_map.scs"} {
		if _, err := os.Stat(filepath.Join(gameDir, req)); err != nil {
			return fmt.Errorf("expected %s in game folder: %s", req, gameDir)
		}
	}
	parserRoot := DiscoverParserRoot()
	if parserRoot == "" {
		return fmt.Errorf("map parser missing; clone https://github.com/truckermudgeon/maps into .local/map-parser (or set VRVOICEASSISTANT_MAPS_ROOT)")
	}

	m.mu.Lock()
	if m.status.Running {
		m.mu.Unlock()
		return fmt.Errorf("map processing already running")
	}
	m.status = JobStatus{Running: true, Step: "Starting map extractor..."}
	m.mu.Unlock()

	outDir := defaultMapOutputDir()
	parsedDir := filepath.Join(outDir, "parsed")
	parserEntry := filepath.Join(parserRoot, "packages", "clis", "parser", "index.ts")
	genEntry := filepath.Join(parserRoot, "packages", "clis", "generator", "index.ts")

	stages := []struct {
		label string
		args  []string
	}{
		{"Extract ETS2 map data", []string{"tsx", parserEntry, "--inputDir", gameDir, "--outputDir", parsedDir, "--mode", "all"}},
		{"Generate road map GeoJSON", []string{"tsx", genEntry, "map", "--map", "europe", "--inputDir", parsedDir, "--outputDir", outDir, "--type", "geojson", "--skipCoalescing"}},
		{"Generate routable road graph", []string{"tsx", genEntry, "graph", "--map", "europe", "--inputDir", parsedDir, "--outputDir", outDir}},
	}

	go func() {
		if err := os.MkdirAll(parsedDir, 0o755); err != nil {
			m.setError(err.Error())
			return
		}
		for _, stage := range stages {
			m.mu.Lock()
			m.status.Step = stage.label
			m.mu.Unlock()
			cmd := exec.Command("npx.cmd", stage.args...)
			cmd.Dir = parserRoot
			cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
			cmd.Env = append(os.Environ(), "NODE_OPTIONS=--max-old-space-size=8192")
			pipe, err := cmd.StdoutPipe()
			if err != nil {
				m.setError(err.Error())
				return
			}
			cmd.Stderr = cmd.Stdout
			if err := cmd.Start(); err != nil {
				m.setError(stage.label + ": " + err.Error())
				return
			}
			scanner := bufio.NewScanner(pipe)
			for scanner.Scan() {
				line := strings.TrimSpace(scanner.Text())
				if line == "" {
					continue
				}
				m.mu.Lock()
				m.status.LogTail = line
				m.mu.Unlock()
			}
			if err := cmd.Wait(); err != nil {
				m.setError(stage.label + ": " + err.Error())
				return
			}
		}

		for _, name := range []string{"europe-cities.json", "europe-nodes.json"} {
			if err := copyFile(filepath.Join(parsedDir, name), filepath.Join(outDir, name)); err != nil {
				m.setError("copy " + name + ": " + err.Error())
				return
			}
		}

		m.mu.Lock()
		m.status = JobStatus{Running: false, Step: "Done! Reloading maps..."}
		m.mu.Unlock()
		if m.onReady != nil {
			m.onReady(outDir)
		}
	}()
	return nil
}

func (m *MapProcessor) setError(msg string) {
	m.mu.Lock()
	m.status = JobStatus{Running: false, Error: msg}
	m.mu.Unlock()
}

// PiperDownloader downloads the Windows Piper binary and 4 English/Spanish neural voices.
type PiperDownloader struct {
	mu      sync.RWMutex
	status  JobStatus
	onReady func(piperDir string)
}

func NewPiperDownloader(onReady func(piperDir string)) *PiperDownloader {
	return &PiperDownloader{onReady: onReady}
}

func (p *PiperDownloader) Status() JobStatus {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.status
}

const (
	piperReleaseURL = "https://github.com/rhasspy/piper/releases/download/2023.11.14-2/piper_windows_amd64.zip"
	piperVoiceBase  = "https://huggingface.co/rhasspy/piper-voices/resolve/main/"
)

var piperModels = []string{
	"es/es_ES/davefx/medium/es_ES-davefx-medium",
	"es/es_MX/ald/medium/es_MX-ald-medium",
	"en/en_US/lessac/medium/en_US-lessac-medium",
	"en/en_US/ryan/medium/en_US-ryan-medium",
}

func defaultPiperDir() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "piper")
	}
	if abs, err := filepath.Abs("piper"); err == nil {
		return abs
	}
	return "piper"
}

// SanitizePiperConfig removes multi-codepoint keys from phoneme_id_map so piper.exe 2023.11.14-2 loads cleanly.
func SanitizePiperConfig(raw []byte) ([]byte, error) {
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	if pm, ok := cfg["phoneme_id_map"].(map[string]any); ok {
		for k := range pm {
			if len([]rune(k)) > 1 {
				delete(pm, k)
			}
		}
	}
	return json.MarshalIndent(cfg, "", "  ")
}

// Start launches the optional Piper download asynchronously.
func (p *PiperDownloader) Start() error {
	p.mu.Lock()
	if p.status.Running {
		p.mu.Unlock()
		return fmt.Errorf("piper download already running")
	}
	p.status = JobStatus{Running: true, Step: "Downloading Piper engine..."}
	p.mu.Unlock()

	piperDir := defaultPiperDir()
	voicesDir := filepath.Join(piperDir, "voices")

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()

		if err := os.MkdirAll(voicesDir, 0o755); err != nil {
			p.setError(err.Error())
			return
		}

		if _, err := os.Stat(filepath.Join(piperDir, "piper.exe")); err != nil {
			p.setStep("Downloading Piper Windows binary...")
			tmpZip := filepath.Join(os.TempDir(), "piper_windows_amd64.zip")
			if err := downloadFile(ctx, piperReleaseURL, tmpZip); err != nil {
				p.setError("download piper: " + err.Error())
				return
			}
			p.setStep("Extracting Piper binary...")
			if err := extractPiperZip(tmpZip, piperDir); err != nil {
				_ = os.Remove(tmpZip)
				p.setError("extract piper: " + err.Error())
				return
			}
			_ = os.Remove(tmpZip)
		}

		for _, rel := range piperModels {
			name := filepath.Base(rel)
			for _, ext := range []string{".onnx", ".onnx.json"} {
				dest := filepath.Join(voicesDir, name+ext)
				if _, err := os.Stat(dest); err == nil {
					continue
				}
				p.setStep("Downloading " + name + ext + "...")
				if err := downloadFile(ctx, piperVoiceBase+rel+ext, dest); err != nil {
					p.setError("download " + name + ext + ": " + err.Error())
					return
				}
				if ext == ".onnx.json" {
					if raw, err := os.ReadFile(dest); err == nil {
						if clean, err := SanitizePiperConfig(raw); err == nil {
							_ = os.WriteFile(dest, clean, 0o644)
						}
					}
				}
			}
		}

		p.mu.Lock()
		p.status = JobStatus{Running: false, Step: "Piper ready (4 voices)"}
		p.mu.Unlock()
		if p.onReady != nil {
			p.onReady(piperDir)
		}
	}()
	return nil
}

func (p *PiperDownloader) setStep(step string) {
	p.mu.Lock()
	p.status.Step = step
	p.mu.Unlock()
}

func (p *PiperDownloader) setError(msg string) {
	p.mu.Lock()
	p.status = JobStatus{Running: false, Error: msg}
	p.mu.Unlock()
}

func downloadFile(ctx context.Context, url, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dest)
}

func extractPiperZip(zipPath, targetDir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()

	cleanTarget := filepath.Clean(targetDir) + string(os.PathSeparator)
	for _, f := range zr.File {
		rel := strings.TrimPrefix(filepath.ToSlash(f.Name), "piper/")
		if rel == "" {
			continue
		}
		dest := filepath.Join(targetDir, filepath.FromSlash(rel))
		if !strings.HasPrefix(filepath.Clean(dest)+string(os.PathSeparator), cleanTarget) && filepath.Clean(dest) != filepath.Clean(targetDir) {
			return fmt.Errorf("invalid zip path: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(dest)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		_ = rc.Close()
		_ = out.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
