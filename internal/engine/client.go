package engine

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/OrbiqLabs/orbiq-mcp/internal/wav"
)

// Client talks to an orbiq-server (OpenAI-style HTTP API).
type Client struct {
	Base string
	hc   *http.Client
}

func NewClient(base string) *Client {
	return &Client{Base: strings.TrimRight(base, "/"), hc: &http.Client{}}
}

// Health is the /health payload.
type Health struct {
	Status          string `json:"status"`
	ABIVersion      int    `json:"abi_version"`
	Model           string `json:"model"`
	Architecture    string `json:"architecture"`
	ActiveTier      int    `json:"active_tier"`
	TensorCount     int64  `json:"tensor_count"`
	VRAMUsedBytes   int64  `json:"vram_used_bytes"`
	VRAMBudgetBytes int64  `json:"vram_budget_bytes"`
}

func (c *Client) Health(ctx context.Context) (*Health, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+"/health", nil)
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("engine health: %s", resp.Status)
	}
	var h Health
	return &h, json.NewDecoder(resp.Body).Decode(&h)
}

// SpeechParams are the sampling knobs the engine accepts.
type SpeechParams struct {
	Temperature       float64 `json:"temperature"`
	TopP              float64 `json:"top_p"`
	TopK              int     `json:"top_k"`
	RepetitionPenalty float64 `json:"repetition_penalty"`
	Seed              uint64  `json:"seed"`
}

// DefaultParams match orbiq_tts_params_default in the engine.
func DefaultParams() SpeechParams {
	return SpeechParams{Temperature: 0.7, TopP: 0.8, TopK: 30, RepetitionPenalty: 1.1, Seed: 42}
}

// Telemetry comes from X-Orbiq-* response headers.
type Telemetry struct {
	TTFAms    float64 `json:"ttfa_ms"`
	PrefillMs float64 `json:"prefill_ms"`
	DecodeMs  float64 `json:"decode_ms"`
	RTF       float64 `json:"rtf"`
	WallMs    float64 `json:"wall_ms"`
}

// Speech synthesises text with an optional reference voice (engine-native WAV bytes).
func (c *Client) Speech(ctx context.Context, text string, refWav []byte, refText string, p SpeechParams, maxFrames int) (wav.Audio, Telemetry, error) {
	body := map[string]any{
		"input":              text,
		"response_format":    "wav",
		"temperature":        p.Temperature,
		"top_p":              p.TopP,
		"top_k":              p.TopK,
		"repetition_penalty": p.RepetitionPenalty,
		"seed":               p.Seed,
	}
	if maxFrames > 0 {
		body["max_audio_frames"] = maxFrames
	}
	if len(refWav) > 0 {
		body["voice_ref_base64"] = base64.StdEncoding.EncodeToString(refWav)
		body["ref_text"] = refText
	}
	b, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, c.Base+"/v1/audio/speech", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	start := time.Now()
	resp, err := c.hc.Do(req)
	if err != nil {
		return wav.Audio{}, Telemetry{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return wav.Audio{}, Telemetry{}, err
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error struct {
				Message string `json:"message"`
				Code    string `json:"code"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &e) == nil && e.Error.Message != "" {
			return wav.Audio{}, Telemetry{}, fmt.Errorf("engine: %s (%s)", e.Error.Message, e.Error.Code)
		}
		return wav.Audio{}, Telemetry{}, fmt.Errorf("engine: %s", resp.Status)
	}
	a, err := wav.Decode(data)
	if err != nil {
		return wav.Audio{}, Telemetry{}, err
	}
	hf := func(k string) float64 {
		v, _ := strconv.ParseFloat(resp.Header.Get(k), 64)
		return v
	}
	tel := Telemetry{
		TTFAms:    hf("X-Orbiq-TTFA-Ms"),
		PrefillMs: hf("X-Orbiq-Prefill-Ms"),
		DecodeMs:  hf("X-Orbiq-Decode-Ms"),
		RTF:       hf("X-Orbiq-RTF"),
		WallMs:    float64(time.Since(start).Milliseconds()),
	}
	return a, tel, nil
}
