// Package usage reserves server AI usage, local-date quota, and concurrency
// ownership. It keeps one global provider permit and bounded per-user
// reservations while persisting only normalized token usage.
package usage

import (
	"database/sql"
	"errors"
	"sync"
	"time"
	_ "time/tzdata"

	ai "tutor-server/internal/ai/providers"
)

// maxOutstanding bounds the number of concurrent per-user reservations.
const maxOutstanding = 9

// ErrRequestActive reports that the user already has an outstanding request.
var ErrRequestActive = errors.New("request_active")

// ErrQueueFull reports that the global reservation queue is full.
var ErrQueueFull = errors.New("queue_full")

// ErrQueueTimeout reports that the global provider permit was not acquired
// within the thirty-second window.
var ErrQueueTimeout = errors.New("queue_timeout")

// AiRuntime owns the optional provider, the single global provider permit, and
// the bounded per-user admission state.
type AiRuntime struct {
	provider    ai.Provider
	providerMu  sync.RWMutex
	Permit      chan struct{}
	mu          sync.Mutex
	Outstanding int
	Users       map[int64]bool
}

// New builds an AiRuntime around the optional provider with a single-slot
// global permit.
func New(provider ai.Provider) *AiRuntime {
	return &AiRuntime{
		provider: provider,
		Permit:   make(chan struct{}, 1),
		Users:    make(map[int64]bool),
	}
}

// Provider returns the configured provider, or nil when none is configured.
func (r *AiRuntime) Provider() ai.Provider {
	r.providerMu.RLock()
	defer r.providerMu.RUnlock()
	return r.provider
}

// SetProvider atomically replaces the active provider for later requests.
func (r *AiRuntime) SetProvider(provider ai.Provider) {
	r.providerMu.Lock()
	defer r.providerMu.Unlock()
	r.provider = provider
}

// Reserve admits one per-user request, rejecting a second request for the same
// user and a full global queue. The returned release func decrements the
// outstanding count and removes the user.
func (r *AiRuntime) Reserve(userID int64) (release func(), err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Users[userID] {
		return nil, ErrRequestActive
	}
	if r.Outstanding >= maxOutstanding {
		return nil, ErrQueueFull
	}
	r.Outstanding++
	r.Users[userID] = true
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.Outstanding--
		delete(r.Users, userID)
	}, nil
}

// AcquireProvider takes the single global provider permit, timing out after
// thirty seconds. The returned release func returns the permit to the channel.
func (r *AiRuntime) AcquireProvider() (release func(), err error) {
	select {
	case r.Permit <- struct{}{}:
		return func() { <-r.Permit }, nil
	case <-time.After(30 * time.Second):
		return nil, ErrQueueTimeout
	}
}

// bucharestLocation is the Europe/Bucharest timezone used for the daily quota.
var bucharestLocation = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Bucharest")
	if err != nil {
		return time.UTC
	}
	return loc
}()

// LocalDate returns the current date in Europe/Bucharest as YYYY-MM-DD.
func LocalDate() string {
	return time.Now().In(bucharestLocation).Format("2006-01-02")
}

// EstimateTokens estimates token count from character count.
func EstimateTokens(chars int) int64 {
	return int64((chars + 3) / 4)
}

// NormalizeTotal returns the provider total when positive, otherwise the
// non-negative sum of input and output tokens.
func NormalizeTotal(input, output int64, total *int64) int64 {
	if total != nil && *total > 0 {
		return *total
	}
	sum := input + output
	if sum < 0 {
		return 0
	}
	return sum
}

// CurrentTotal returns the sum of total_tokens for a user on a local date.
func CurrentTotal(db *sql.DB, userID int64, date string) (int64, error) {
	var total int64
	err := db.QueryRow(
		"SELECT COALESCE(SUM(total_tokens), 0) FROM ai_usage WHERE user_id = ? AND local_date = ?",
		userID, date,
	).Scan(&total)
	return total, err
}

// RecordUsage upserts one aggregate usage row for a logical interaction,
// merging token totals and the terminal status on conflict.
func RecordUsage(db *sql.DB, userID int64, requestID, model string, inputTokens, outputTokens *int64, totalTokens int64, status string, estimated bool) error {
	created := time.Now().Unix()
	_, err := db.Exec(
		"INSERT INTO ai_usage (user_id, request_id, operation, model, input_tokens, output_tokens, total_tokens, local_date, status, estimated, created_at) VALUES (?, ?, 'chat', ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(user_id, request_id) DO UPDATE SET input_tokens = CASE WHEN excluded.input_tokens IS NULL THEN ai_usage.input_tokens WHEN ai_usage.input_tokens IS NULL THEN excluded.input_tokens ELSE ai_usage.input_tokens + excluded.input_tokens END, output_tokens = CASE WHEN excluded.output_tokens IS NULL THEN ai_usage.output_tokens WHEN ai_usage.output_tokens IS NULL THEN excluded.output_tokens ELSE ai_usage.output_tokens + excluded.output_tokens END, total_tokens = ai_usage.total_tokens + excluded.total_tokens, status = excluded.status, estimated = MAX(ai_usage.estimated, excluded.estimated)",
		userID, requestID, model, inputTokens, outputTokens, totalTokens, LocalDate(), status, estimated, created,
	)
	return err
}
