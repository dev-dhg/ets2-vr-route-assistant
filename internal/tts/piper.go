package tts

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
)

var piperSeq atomic.Uint64

// DiscoverPiperDir finds a folder containing piper.exe and a voices/ subdirectory.
func DiscoverPiperDir(configured string) string {
	candidates := []string{}
	if configured != "" {
		candidates = append(candidates, configured)
	}
	if env := os.Getenv("VRVOICEASSISTANT_PIPER_DIR"); env != "" {
		candidates = append(candidates, env)
	}
	candidates = append(candidates,
		"piper",
		filepath.Join(".local", "piper"),
		filepath.Join("..", ".local", "piper"),
	)
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "piper"),
			filepath.Join(dir, "..", ".local", "piper"),
		)
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(c, "piper.exe")); err != nil {
			continue
		}
		if st, err := os.Stat(filepath.Join(c, "voices")); err == nil && st.IsDir() {
			if abs, err := filepath.Abs(c); err == nil {
				return abs
			}
			return c
		}
	}
	return ""
}

// ParsePiperModelName parses "<lang>_<REGION>-<name>-<quality>.onnx" into a VoiceInfo.
// Returns (info, true) only for English (en-*) and Spanish (es-*) models.
func ParsePiperModelName(filename string) (VoiceInfo, bool) {
	if !strings.HasSuffix(filename, ".onnx") {
		return VoiceInfo{}, false
	}
	stem := strings.TrimSuffix(filename, ".onnx")
	parts := strings.Split(stem, "-")
	if len(parts) < 3 {
		return VoiceInfo{}, false
	}
	locale := strings.ReplaceAll(parts[0], "_", "-")
	lowerLoc := strings.ToLower(locale)
	if !strings.HasPrefix(lowerLoc, "es-") && !strings.HasPrefix(lowerLoc, "en-") {
		return VoiceInfo{}, false
	}
	quality := parts[len(parts)-1]
	rawName := strings.Join(parts[1:len(parts)-1], " ")
	displayName := rawName
	if len(displayName) > 0 {
		displayName = strings.ToUpper(displayName[:1]) + displayName[1:]
	}
	return VoiceInfo{
		ID:     "piper:" + stem,
		Name:   fmt.Sprintf("Piper %s (%s, %s)", displayName, locale, quality),
		Lang:   locale,
		Source: "piper",
	}, true
}

// ScanPiperVoices discovers all Spanish and English Piper models in <piperDir>/voices.
func ScanPiperVoices(piperDir string) ([]VoiceInfo, map[string]string) {
	models := make(map[string]string)
	if piperDir == "" {
		return nil, models
	}
	voicesDir := filepath.Join(piperDir, "voices")
	entries, err := os.ReadDir(voicesDir)
	if err != nil {
		return nil, models
	}
	var out []VoiceInfo
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".onnx") {
			continue
		}
		modelPath := filepath.Join(voicesDir, e.Name())
		if _, err := os.Stat(modelPath + ".json"); err != nil {
			continue
		}
		info, ok := ParsePiperModelName(e.Name())
		if !ok {
			continue
		}
		out = append(out, info)
		models[info.ID] = modelPath
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Lang != out[j].Lang {
			return out[i].Lang < out[j].Lang
		}
		return out[i].Name < out[j].Name
	})
	return out, models
}

// RateToLengthScale converts speech rate multiplier (0.6..1.5) to Piper length_scale (inverse speed).
func RateToLengthScale(rate float64) float64 {
	if rate <= 0 {
		rate = 1.0
	}
	ls := 1.0 / rate
	if ls < 0.5 {
		return 0.5
	}
	if ls > 2.0 {
		return 2.0
	}
	return ls
}

// SynthesizePiperWAV runs piper.exe to synthesize text into a temporary WAV file and returns its path.
func SynthesizePiperWAV(ctx context.Context, piperExe, modelPath, text string, rate float64) (string, error) {
	outPath := filepath.Join(os.TempDir(), fmt.Sprintf("vr-route-assistant-piper-%d.wav", piperSeq.Add(1)))
	ls := strconv.FormatFloat(RateToLengthScale(rate), 'f', 3, 64)

	cmd := exec.CommandContext(ctx, piperExe,
		"--model", modelPath,
		"--length_scale", ls,
		"--output_file", outPath,
	)
	cmd.Dir = filepath.Dir(piperExe)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stdin = strings.NewReader(text + "\n")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		_ = os.Remove(outPath)
		return "", fmt.Errorf("piper failed: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return outPath, nil
}
