//go:build windows

package tts

import (
	"fmt"
	"os"
	"sync"
	"syscall"
	"unsafe"
)

var (
	winmm          = syscall.NewLazyDLL("winmm.dll")
	mciSendStringW = winmm.NewProc("mciSendStringW")
)

func mciSend(cmd string) error {
	p, err := syscall.UTF16PtrFromString(cmd)
	if err != nil {
		return err
	}
	r1, _, _ := mciSendStringW.Call(uintptr(unsafe.Pointer(p)), 0, 0, 0)
	if r1 != 0 {
		return fmt.Errorf("mci error %d for %q", r1, cmd)
	}
	return nil
}

// AudioPlayer plays WAV audio files on Windows via winmm.dll MCI (zero external dependencies).
type AudioPlayer struct {
	mu       sync.Mutex
	lastFile string
	alias    string
}

func NewAudioPlayer() *AudioPlayer {
	return &AudioPlayer{alias: "vrtts"}
}

func (p *AudioPlayer) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopLocked()
}

func (p *AudioPlayer) stopLocked() {
	_ = mciSend("stop " + p.alias)
	_ = mciSend("close " + p.alias)
	if p.lastFile != "" {
		_ = os.Remove(p.lastFile)
		p.lastFile = ""
	}
}

func (p *AudioPlayer) PlayWAV(wavPath string, volume float64) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.stopLocked()

	if volume <= 0.001 {
		_ = os.Remove(wavPath)
		return nil
	}
	if volume < 0.999 {
		raw, err := os.ReadFile(wavPath)
		if err == nil {
			scaled := ScalePCM16WAV(raw, volume)
			_ = os.WriteFile(wavPath, scaled, 0o600)
		}
	}

	p.lastFile = wavPath
	if err := mciSend(fmt.Sprintf(`open "%s" type waveaudio alias %s`, wavPath, p.alias)); err != nil {
		_ = os.Remove(wavPath)
		p.lastFile = ""
		return err
	}
	return mciSend("play " + p.alias)
}

func (p *AudioPlayer) Close() {
	p.Stop()
}
