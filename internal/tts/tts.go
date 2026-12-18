// WHAT: Serves authenticated Google Text-to-Speech audio for completed Tutor bubbles.
// HOW: Valid transcripts are synthesized once and retained as opaque per-user MP3 objects.
package tts

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"tutor-server"
	"tutor-server/internal/assets"
	"tutor-server/internal/auth"
	"tutor-server/internal/errorutil"
	"tutor-server/internal/project_context"
	"tutor-server/internal/users"
)

var (
	tokenMu     sync.Mutex
	cachedToken string
	tokenExpiry time.Time
)

type voice struct {
	LanguageCode string `json:"language_code"`
	VoiceName    string `json:"voice_name"`
	Chirp3Name   string `json:"chirp3_name"`
}

type VoiceOption struct {
	LanguageCode string `json:"language_code"`
	VoiceName    string `json:"voice_name"`
	Chirp3Name   string `json:"chirp3_name"`
}

var voices map[string]voice

func refreshToken() {
	var stdout, stderr bytes.Buffer
	command := exec.Command("gcloud", "auth", "print-access-token")
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	token := strings.TrimSpace(stdout.String())
	if err != nil || token == "" {
		log.Printf("tts: token refresh failed: %v: %s", err, stderr.String())
		return
	}
	tokenMu.Lock()
	cachedToken = token
	tokenExpiry = time.Now().Add(50 * time.Minute)
	tokenMu.Unlock()
	log.Printf("tts: token refreshed, valid until %s", tokenExpiry.Format(time.RFC3339))
}

func getAccessToken() (string, error) {
	tokenMu.Lock()
	if cachedToken != "" && time.Now().Before(tokenExpiry) {
		token := cachedToken
		tokenMu.Unlock()
		return token, nil
	}
	tokenMu.Unlock()

	refreshToken()

	tokenMu.Lock()
	defer tokenMu.Unlock()
	if cachedToken != "" {
		return cachedToken, nil
	}
	return "", errors.New("gcloud token unavailable")
}

func init() {
	voices = map[string]voice{}
	if err := json.Unmarshal(tutor.TTSVoices, &voices); err != nil {
		panic(err)
	}
	go func() {
		refreshToken()
		ticker := time.NewTicker(50 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			refreshToken()
		}
	}()
}

func VoiceOptions() map[string]VoiceOption {
	result := make(map[string]VoiceOption, len(voices))
	for language, v := range voices {
		result[language] = VoiceOption{LanguageCode: v.LanguageCode, VoiceName: v.VoiceName, Chirp3Name: v.Chirp3Name}
	}
	return result
}

// ResolveVoice selects the locale voice; a configured voice supplies its own language code.
func ResolveVoice(profile users.UserProfile) (languageCode, voiceName string, ok bool) {
	v, ok := voices[profile.Language]
	if !ok {
		return "", "", false
	}
	if profile.TTSVoice != "" {
		v.VoiceName = profile.TTSVoice
		parts := strings.Split(profile.TTSVoice, "-")
		if len(parts) >= 2 {
			v.LanguageCode = strings.Join(parts[:2], "-")
		}
	}
	return v.LanguageCode, v.VoiceName, true
}

type Runtime interface {
	Database() *sql.DB
	Assets() *assets.AssetStorage
	UserProfile(string) (*users.UserProfile, bool)
	QuotaProject() string
}

func Register(mux *http.ServeMux, runtime Runtime) {
	mux.HandleFunc("POST /api/ai/chat/{project_id}/messages/{message_id}/speech", speechHandler(runtime))
}

func speechHandler(runtime Runtime) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := auth.Authenticate(runtime.Database(), r)
		if err != nil {
			errorutil.WriteError(w, http.StatusUnauthorized, "authentication_required")
			return
		}
		var projectID int64
		if _, err := fmt.Sscan(r.PathValue("project_id"), &projectID); err != nil || projectID <= 0 {
			errorutil.WriteError(w, http.StatusNotFound, "not_found")
			return
		}
		messageID := r.PathValue("message_id")
		ctx, err := project_context.LoadOwnerScoped(runtime.Database(), user.ID, projectID)
		if err != nil {
			errorutil.WriteError(w, http.StatusNotFound, "not_found")
			return
		}
		var raw string
		found := false
		for _, msg := range ctx.Messages {
			if msg.ID == messageID {
				if msg.Role != "assistant" || len(msg.ToolCalls) != 0 || msg.Content == nil {
					errorutil.WriteError(w, http.StatusBadRequest, "invalid_speech")
					return
				}
				raw = *msg.Content
				found = true
				break
			}
		}
		if !found {
			errorutil.WriteError(w, http.StatusNotFound, "not_found")
			return
		}
		_, transcript, valid := project_context.SplitTutorResponse(raw)
		if !valid {
			errorutil.WriteError(w, http.StatusBadRequest, "invalid_speech")
			return
		}
		var key string
		if err := runtime.Database().QueryRow("SELECT storage_key FROM chat_tts_audio WHERE project_id = ? AND message_id = ?", projectID, messageID).Scan(&key); err == nil {
			audio, readErr := runtime.Assets().Read(user.ID, key)
			if readErr != nil {
				log.Printf("tts: cached audio read failed: %v", readErr)
				errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
				return
			}
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write(audio)
			return
		} else if !errors.Is(err, sql.ErrNoRows) {
			log.Printf("tts: cache lookup failed: %v", err)
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		profile, ok := runtime.UserProfile(user.Username)
		if !ok {
			log.Printf("tts: user profile lookup failed: %v", errors.New("user profile unavailable"))
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		profile.Language = user.Language
		languageCode, voiceName, ok := ResolveVoice(*profile)
		if !ok {
			log.Printf("tts: voice resolution failed: %v", errors.New("voice unavailable"))
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		token, err := getAccessToken()
		if err != nil {
			log.Printf("tts: get access token: %v", err)
			errorutil.WriteError(w, http.StatusBadGateway, "speech_unavailable")
			return
		}
		body, _ := json.Marshal(map[string]any{"input": map[string]string{"text": transcript}, "voice": map[string]string{"languageCode": languageCode, "name": voiceName}, "audioConfig": map[string]string{"audioEncoding": "MP3"}})
		req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, "https://texttospeech.googleapis.com/v1/text:synthesize", bytes.NewReader(body))
		if err != nil {
			errorutil.WriteError(w, http.StatusBadGateway, "speech_unavailable")
			return
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		if qp := runtime.QuotaProject(); qp != "" {
			req.Header.Set("x-goog-user-project", qp)
		}
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			errorutil.WriteError(w, http.StatusBadGateway, "speech_unavailable")
			return
		}
		defer response.Body.Close()
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			bodyPrefix, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
			log.Printf("tts: Google TTS response %s: %s", response.Status, strings.TrimSpace(string(bodyPrefix)))
			errorutil.WriteError(w, http.StatusBadGateway, "speech_unavailable")
			return
		}
		var result struct {
			AudioContent string `json:"audioContent"`
		}
		if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
			errorutil.WriteError(w, http.StatusBadGateway, "speech_unavailable")
			return
		}
		audio, err := base64.StdEncoding.DecodeString(result.AudioContent)
		if err != nil {
			errorutil.WriteError(w, http.StatusBadGateway, "speech_unavailable")
			return
		}
		if len(audio) == 0 {
			log.Printf("tts: empty audio content")
			errorutil.WriteError(w, http.StatusBadGateway, "speech_unavailable")
			return
		}
		key = uuid.New().String()
		if err := runtime.Assets().Write(user.ID, key, audio); err != nil {
			log.Printf("tts: audio write failed: %v", err)
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if _, err := runtime.Database().Exec("INSERT INTO chat_tts_audio (project_id, message_id, storage_key) VALUES (?, ?, ?)", projectID, messageID, key); err != nil {
			_ = runtime.Assets().Remove(user.ID, key)
			log.Printf("tts: cache row insert failed: %v", err)
			errorutil.WriteError(w, http.StatusInternalServerError, "server_error")
			return
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write(audio)
	}
}
