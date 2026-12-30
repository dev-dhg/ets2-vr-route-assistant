package tts

import (
	"context"
	"log"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// CompositeSpeaker defaults to Windows local offline TTS (SAPIWorker WinRT OneCore)
// and switches to local Piper neural TTS whenever a "piper:<model>" voice is explicitly selected.
type CompositeSpeaker struct {
	mu          sync.RWMutex
	local       *SAPIWorker
	player      *AudioPlayer
	piperExe    string
	piperVoices []VoiceInfo
	piperModels map[string]string
	gen         atomic.Uint64
}

func NewCompositeSpeaker(piperDir string) *CompositeSpeaker {
	cs := &CompositeSpeaker{
		local:       NewSAPIWorker(),
		player:      NewAudioPlayer(),
		piperModels: make(map[string]string),
	}
	cs.ReloadPiper(piperDir)
	return cs
}

// ReloadPiper rescans piperDir for piper.exe and es/en neural voice models.
func (c *CompositeSpeaker) ReloadPiper(piperDir string) {
	resolved := DiscoverPiperDir(piperDir)
	c.mu.Lock()
	defer c.mu.Unlock()
	if resolved == "" {
		c.piperExe = ""
		c.piperVoices = nil
		c.piperModels = make(map[string]string)
		return
	}
	c.piperExe = filepath.Join(resolved, "piper.exe")
	c.piperVoices, c.piperModels = ScanPiperVoices(resolved)
	log.Printf("tts: Piper ready at %s (%d es/en neural voices)", resolved, len(c.piperVoices))
}

func (c *CompositeSpeaker) Voices() []VoiceInfo {
	c.mu.RLock()
	pv := make([]VoiceInfo, len(c.piperVoices))
	copy(pv, c.piperVoices)
	c.mu.RUnlock()

	local := c.local.Voices()
	out := make([]VoiceInfo, 0, len(pv)+len(local))
	out = append(out, pv...)
	out = append(out, local...)
	return out
}

func (c *CompositeSpeaker) Speak(text string, opts Options) bool {
	if text == "" {
		return false
	}
	myGen := c.gen.Add(1)

	if strings.HasPrefix(opts.Voice, "piper:") {
		c.mu.RLock()
		piperExe := c.piperExe
		modelPath, ok := c.piperModels[opts.Voice]
		c.mu.RUnlock()
		if piperExe != "" && ok {
			if opts.Urgent {
				c.player.Stop()
				c.local.Cancel()
			}
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
				defer cancel()
				wavPath, err := SynthesizePiperWAV(ctx, c.piperExe, modelPath, text, opts.Rate)
				if err != nil {
					if c.gen.Load() == myGen {
						log.Printf("tts: Piper error (%s): %v — falling back to Windows local", opts.Voice, err)
						fb := opts
						fb.Voice = ""
						c.local.Speak(text, fb)
					}
					return
				}
				if c.gen.Load() != myGen {
					return
				}
				c.local.Cancel()
				if err := c.player.PlayWAV(wavPath, opts.Volume); err != nil {
					log.Printf("tts: WAV playback failed: %v — falling back to Windows local", err)
					fb := opts
					fb.Voice = ""
					c.local.Speak(text, fb)
				}
			}()
			return true
		}
	}

	// Default: Windows local offline TTS.
	c.player.Stop()
	return c.local.Speak(text, opts)
}

func (c *CompositeSpeaker) Cancel() {
	c.gen.Add(1)
	c.player.Stop()
	c.local.Cancel()
}

func (c *CompositeSpeaker) Close() {
	c.gen.Add(1)
	c.player.Close()
	c.local.Close()
}
