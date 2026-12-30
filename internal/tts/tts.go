package tts

import (
	"bufio"
	"encoding/json"
	"io"
	"log"
	"math"
	"os/exec"
	"runtime"
	"sync"
	"syscall"
	"time"
)

// Options controls a single spoken utterance.
type Options struct {
	Language string  // "en" or "es"
	Voice    string  // empty = auto-select matching language
	Volume   float64 // 0.0 .. 1.0
	Rate     float64 // 0.6 .. 1.5
	Urgent   bool    // preempts currently playing speech
}

// Speaker abstracts text-to-speech so the guidance engine can be unit-tested cleanly.
type Speaker interface {
	Speak(text string, opts Options) bool
	Cancel()
	Voices() []VoiceInfo
	Close()
}

type VoiceInfo struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Lang   string `json:"lang"`
	Source string `json:"source"` // "online" or "local"
}

// MapRateToSAPI converts multiplier rate (0.6..1.5) to Windows SAPI (-10..10).
func MapRateToSAPI(rate float64) int {
	if rate <= 0 {
		rate = 1.0
	}
	sapi := int(math.Round((rate - 1.0) * 10.0))
	if sapi < -10 {
		return -10
	}
	if sapi > 10 {
		return 10
	}
	return sapi
}

// MapVolumeToSAPI converts 0..1 volume to Windows SAPI 0..100.
func MapVolumeToSAPI(vol float64) int {
	v := int(math.Round(vol * 100.0))
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

type command struct {
	Cmd      string  `json:"cmd"`
	Text     string  `json:"text,omitempty"`
	Voice    string  `json:"voice,omitempty"`
	Language string  `json:"language,omitempty"`
	Rate     float64 `json:"rate,omitempty"`
	Volume   float64 `json:"volume,omitempty"`
	SapiRate int     `json:"sapiRate,omitempty"`
	SapiVol  int     `json:"sapiVol,omitempty"`
	Urgent   bool    `json:"urgent,omitempty"`
}

const psWorkerScript = `
$useWinRT = $false
$winrtSynth = $null
$asTaskGeneric = $null
$player = $null
$winrtVoices = @()
$sapiSynth = $null
$sapiVoices = @()
$allVoices = @()

try {
  Add-Type -AssemblyName System.Runtime.WindowsRuntime
  $asTaskGeneric = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
    $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation' + [char]96 + '1'
  })[0]
  [void][Windows.Media.SpeechSynthesis.SpeechSynthesizer, Windows.Media.SpeechSynthesis, ContentType=WindowsRuntime]
  $winrtSynth = New-Object Windows.Media.SpeechSynthesis.SpeechSynthesizer
  $winrtVoices = @([Windows.Media.SpeechSynthesis.SpeechSynthesizer]::AllVoices | Where-Object {
    $_.Language.ToLower().StartsWith('en') -or $_.Language.ToLower().StartsWith('es')
  } | Sort-Object Language, DisplayName)
  if ($winrtVoices.Count -gt 0) {
    $player = New-Object System.Media.SoundPlayer
    $useWinRT = $true
    $allVoices = @($winrtVoices | ForEach-Object {
      [PSCustomObject]@{ name = $_.DisplayName; lang = $_.Language }
    })
  }
} catch {
  $useWinRT = $false
}

if (-not $useWinRT) {
  Add-Type -AssemblyName System.Speech
  $sapiSynth = New-Object System.Speech.Synthesis.SpeechSynthesizer
  $sapiSynth.SetOutputToDefaultAudioDevice()
  $sapiVoices = @($sapiSynth.GetInstalledVoices() | Where-Object {
    $_.Enabled -and (
      $_.VoiceInfo.Culture.Name.ToLower().StartsWith('en') -or
      $_.VoiceInfo.Culture.Name.ToLower().StartsWith('es')
    )
  })
  $allVoices = @($sapiVoices | ForEach-Object {
    [PSCustomObject]@{ name = $_.VoiceInfo.Name; lang = $_.VoiceInfo.Culture.Name }
  })
}

[Console]::Out.WriteLine((ConvertTo-Json -Compress -InputObject @{ event = 'voices'; voices = $allVoices; engine = $(if ($useWinRT) { 'winrt' } else { 'sapi' }) }))
[Console]::Out.Flush()

$stdin = New-Object System.IO.StreamReader([Console]::OpenStandardInput(), [System.Text.Encoding]::UTF8)
while ($null -ne ($line = $stdin.ReadLine())) {
  if ([string]::IsNullOrWhiteSpace($line)) { continue }
  try {
    $req = $line | ConvertFrom-Json
    switch ($req.cmd) {
      'cancel' {
        if ($useWinRT) {
          if ($player) { $player.Stop() }
        } else {
          $sapiSynth.SpeakAsyncCancelAll()
        }
      }
      'speak' {
        if ($useWinRT) {
          if ($req.urgent -and $player) { $player.Stop() }
          $selected = $null
          if ($req.voice) {
            $selected = $winrtVoices | Where-Object { $_.DisplayName -eq $req.voice } | Select-Object -First 1
          }
          if (-not $selected -and $req.language) {
            $prefix = ($req.language.ToLower().Split('-')[0])
            $selected = $winrtVoices | Where-Object { $_.Language.ToLower().StartsWith($prefix) } | Select-Object -First 1
          }
          if ($selected) { $winrtSynth.Voice = $selected }
          $rate = [double]$req.rate
          if ($rate -lt 0.5) { $rate = 0.5 }
          if ($rate -gt 6.0) { $rate = 6.0 }
          $vol = [double]$req.volume
          if ($vol -lt 0.0) { $vol = 0.0 }
          if ($vol -gt 1.0) { $vol = 1.0 }
          $winrtSynth.Options.SpeakingRate = $rate
          $winrtSynth.Options.AudioVolume = $vol

          $op = $winrtSynth.SynthesizeTextToStreamAsync([string]$req.text)
          $asTask = $asTaskGeneric.MakeGenericMethod([Windows.Media.SpeechSynthesis.SpeechSynthesisStream])
          $stream = $asTask.Invoke($null, @($op)).GetAwaiter().GetResult()
          $netStream = [System.IO.WindowsRuntimeStreamExtensions]::AsStreamForRead($stream)
          $mem = New-Object System.IO.MemoryStream
          $netStream.CopyTo($mem)
          $netStream.Dispose()
          $stream.Dispose()
          $mem.Position = 0
          $player.Stream = $mem
          $player.Play()
        } else {
          if ($req.urgent) { $sapiSynth.SpeakAsyncCancelAll() }
          $sapiSynth.Rate = [int]$req.sapiRate
          $sapiSynth.Volume = [int]$req.sapiVol
          $selected = $null
          if ($req.voice) {
            $selected = $allVoices | Where-Object { $_.name -eq $req.voice } | Select-Object -First 1
          }
          if (-not $selected -and $req.language) {
            $prefix = ($req.language.ToLower().Split('-')[0])
            $selected = $allVoices | Where-Object { $_.lang.ToLower().StartsWith($prefix) } | Select-Object -First 1
          }
          if ($selected) {
            try { $sapiSynth.SelectVoice($selected.name) } catch {}
          }
          $null = $sapiSynth.SpeakAsync([string]$req.text)
        }
      }
      'quit' {
        if ($useWinRT) {
          if ($player) { $player.Stop() }
        } else {
          $sapiSynth.SpeakAsyncCancelAll()
        }
        break
      }
    }
  } catch {}
}
if ($winrtSynth) { $winrtSynth.Dispose() }
if ($player) { $player.Dispose() }
if ($sapiSynth) { $sapiSynth.Dispose() }
`

// SAPIWorker keeps a single hidden PowerShell System.Speech synthesizer alive for low-latency speech.
type SAPIWorker struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	voices  []VoiceInfo
	started bool
	closed  bool
}

func NewSAPIWorker() *SAPIWorker {
	w := &SAPIWorker{}
	if runtime.GOOS == "windows" {
		w.start()
	}
	return w
}

func (w *SAPIWorker) start() {
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", psWorkerScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		log.Printf("tts: stdin pipe error: %v", err)
		return
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		log.Printf("tts: stdout pipe error: %v", err)
		return
	}
	if err := cmd.Start(); err != nil {
		log.Printf("tts: failed to start PowerShell SAPI worker: %v", err)
		return
	}
	w.cmd = cmd
	w.stdin = stdin
	w.started = true

	go w.readOutput(stdout)
}

func (w *SAPIWorker) readOutput(r io.Reader) {
	scanner := bufio.NewScanner(r)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 512*1024)
	for scanner.Scan() {
		var msg struct {
			Event  string      `json:"event"`
			Voices []VoiceInfo `json:"voices"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &msg); err != nil {
			continue
		}
		if msg.Event == "voices" {
			for i := range msg.Voices {
				if msg.Voices[i].ID == "" {
					msg.Voices[i].ID = msg.Voices[i].Name
				}
				if msg.Voices[i].Source == "" {
					msg.Voices[i].Source = "local"
				}
			}
			w.mu.Lock()
			w.voices = msg.Voices
			w.mu.Unlock()
		}
	}
}

func (w *SAPIWorker) send(c command) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || !w.started || w.stdin == nil {
		return false
	}
	data, err := json.Marshal(c)
	if err != nil {
		return false
	}
	data = append(data, '\n')
	if _, err := w.stdin.Write(data); err != nil {
		log.Printf("tts: write failed: %v", err)
		return false
	}
	return true
}

func (w *SAPIWorker) Speak(text string, opts Options) bool {
	if text == "" {
		return false
	}
	lang := "en-US"
	if opts.Language == "es" {
		lang = "es-ES"
	}
	return w.send(command{
		Cmd:      "speak",
		Text:     text,
		Voice:    opts.Voice,
		Language: lang,
		Rate:     opts.Rate,
		Volume:   opts.Volume,
		SapiRate: MapRateToSAPI(opts.Rate),
		SapiVol:  MapVolumeToSAPI(opts.Volume),
		Urgent:   opts.Urgent,
	})
}

func (w *SAPIWorker) Cancel() {
	w.send(command{Cmd: "cancel"})
}

func (w *SAPIWorker) Voices() []VoiceInfo {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]VoiceInfo, len(w.voices))
	copy(out, w.voices)
	return out
}

func (w *SAPIWorker) Close() {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.closed = true
	stdin := w.stdin
	cmd := w.cmd
	w.stdin = nil
	w.mu.Unlock()

	if stdin != nil {
		_, _ = stdin.Write([]byte("{\"cmd\":\"quit\"}\n"))
		_ = stdin.Close()
	}
	if cmd != nil && cmd.Process != nil {
		done := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(1500 * time.Millisecond):
			_ = cmd.Process.Kill()
		}
	}
}

// NoopSpeaker is used in headless smoke tests when real audio is not desired.
type NoopSpeaker struct{}

func (NoopSpeaker) Speak(string, Options) bool { return true }
func (NoopSpeaker) Cancel()                    {}
func (NoopSpeaker) Voices() []VoiceInfo        { return nil }
func (NoopSpeaker) Close()                     {}
