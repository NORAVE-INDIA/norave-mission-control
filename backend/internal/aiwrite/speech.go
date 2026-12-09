package aiwrite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Voice typing (owner, 9 Dec 2026, as in Velocity): a short recording becomes words with Groq's speech model on the
// same key, on Groq's free allowance. The recording is sent on and never kept.

// SpeechModel is Groq's speech to text model: the fast one of its Whisper models.
const SpeechModel = "whisper-large-v3-turbo"

// speechURL is Groq's speech to text address.
const speechURL = "https://api.groq.com/openai/v1/audio/transcriptions"

// maxAudio is the most a recording may be: about a minute, as the screen stops recording at one minute, within
// the server's body limit.
const maxAudio = httpapi.MaxBodyBytes - 4<<10

// ErrNoWords means the recording held no words.
var ErrNoWords = errors.New("no words were heard; try again a little closer to the microphone")

// Transcribe turns a recording into words.
func (g Groq) Transcribe(ctx context.Context, key string, audio []byte, contentType string) (string, error) {
	url := g.SpeechURL
	if url == "" {
		url = speechURL
	}
	client := g.Client
	if client == nil {
		client = &http.Client{Timeout: 25 * time.Second}
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreatePart(map[string][]string{
		"Content-Disposition": {`form-data; name="file"; filename="recording` + extOf(contentType) + `"`},
		"Content-Type":        {contentType},
	})
	if err != nil {
		return "", fmt.Errorf("build the recording: %w", err)
	}
	if _, err := part.Write(audio); err != nil {
		return "", fmt.Errorf("build the recording: %w", err)
	}
	_ = mw.WriteField("model", SpeechModel)
	_ = mw.WriteField("language", "en")
	_ = mw.WriteField("response_format", "json")
	if err := mw.Close(); err != nil {
		return "", fmt.Errorf("build the recording: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, &body)
	if err != nil {
		return "", fmt.Errorf("build the Groq call: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", ErrBusy
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return "", ErrRefusedKey
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500:
		return "", ErrBusy
	case res.StatusCode != http.StatusOK:
		head, _ := io.ReadAll(io.LimitReader(res.Body, 4<<10))
		slog.WarnContext(ctx, "Groq could not read a recording", "status", res.StatusCode, "reason", string(head))
		return "", ErrNoWords
	}
	var out struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&out); err != nil {
		return "", ErrBadAnswer
	}
	if t := strings.TrimSpace(out.Text); t != "" {
		return t, nil
	}
	return "", ErrNoWords
}

// extOf is the file ending Groq reads a recording's kind from.
func extOf(contentType string) string {
	switch {
	case strings.Contains(contentType, "ogg"):
		return ".ogg"
	case strings.Contains(contentType, "mp4"), strings.Contains(contentType, "m4a"), strings.Contains(contentType, "aac"):
		return ".m4a"
	case strings.Contains(contentType, "wav"):
		return ".wav"
	}
	return ".webm"
}

// SpeechRoutes registers POST /ai/transcribe for people who may write with AI (catalog.manage) or make discount
// codes (price.change), sharing the AI count a minute.
func SpeechRoutes(r chi.Router, w Writer) {
	r.With(aiLimit).Post("/ai/transcribe", func(rw http.ResponseWriter, r *http.Request) {
		if p, _ := auth.FromContext(r.Context()); p == nil || (!auth.Can(p.Role, auth.PermCatalogManage) && !auth.Can(p.Role, auth.PermPriceChange)) {
			httpapi.Error(rw, r, http.StatusForbidden, "FORBIDDEN", "Your role does not allow voice typing here.", nil)
			return
		}
		r.Body = http.MaxBytesReader(rw, r.Body, httpapi.MaxBodyBytes)
		file, head, err := r.FormFile("audio")
		if err != nil {
			httpapi.Error(rw, r, http.StatusBadRequest, "VALIDATION", "The recording did not arrive, or it was longer than a minute. Please try again.", nil)
			return
		}
		defer func() { _ = file.Close() }()
		kind := head.Header.Get("Content-Type")
		if !strings.HasPrefix(kind, "audio/") && !strings.HasPrefix(kind, "video/webm") {
			httpapi.Error(rw, r, http.StatusBadRequest, "VALIDATION", "That is not a recording.", nil)
			return
		}
		audio, err := io.ReadAll(io.LimitReader(file, maxAudio+1))
		switch {
		case err != nil:
			httpapi.Error(rw, r, http.StatusBadRequest, "VALIDATION", "The recording did not arrive. Please try again.", nil)
			return
		case len(audio) > maxAudio:
			httpapi.Error(rw, r, http.StatusBadRequest, "VALIDATION", "The recording is longer than a minute. Please say it in a shorter one.", nil)
			return
		case len(audio) < 1<<10:
			httpapi.Error(rw, r, http.StatusUnprocessableEntity, "NO_WORDS", "The recording was too short. Hold on a moment longer as you speak.", nil)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		key, err := w.Key(ctx)
		if err == nil && strings.TrimSpace(key) == "" {
			err = ErrNoKey
		}
		var text string
		if err == nil {
			text, err = w.Groq.Transcribe(ctx, key, audio, kind)
		}
		switch {
		case errors.Is(err, context.Canceled):
			rw.WriteHeader(499)
		case errors.Is(err, ErrNoWords):
			httpapi.Error(rw, r, http.StatusUnprocessableEntity, "NO_WORDS", sentence(err), nil)
		case err != nil:
			httpapi.Fail(rw, r, Problem(err))
		default:
			httpapi.JSON(rw, http.StatusOK, map[string]string{"text": text})
		}
	})
}
