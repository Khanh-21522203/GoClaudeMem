package memory

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"GoClaudeMem/internal/config"
	"GoClaudeMem/internal/domain"

	"github.com/google/uuid"
)

// --- Local request/response types (no engine import) ---

// SearchRequest is the memory-local search request.
type SearchRequest struct {
	Query     string
	Limit     int
	Cursor    string
	SessionID string
	FromTs    int64
	ToTs      int64
	HookTypes []domain.HookType
}

// SearchResponse is the memory-local search response.
type SearchResponse struct {
	Results       []SearchHit
	TotalEstimate int64
	NextCursor    string
}

// SearchHit is a single search result.
type SearchHit struct {
	ObservationID string
	SessionID     string
	Timestamp     int64
	HookType      domain.HookType
	Summary       string
	Tags          []string
	Score         float64
}

// TimelineRequest is the memory-local timeline request.
type TimelineRequest struct {
	AnchorIDs []string
	Window    string
	Limit     int
	Cursor    string
	SessionID string
}

// TimelineResponse is the memory-local timeline response.
type TimelineResponse struct {
	Observations []TimelineEntry
	WindowStart  int64
	WindowEnd    int64
	NextCursor   string
}

// TimelineEntry is a single timeline observation.
type TimelineEntry struct {
	ObservationID string
	SessionID     string
	Timestamp     int64
	HookType      domain.HookType
	Summary       string
	Tags          []string
	Provenance    string
}

// GetRequest is the memory-local get request.
type GetRequest struct {
	ObservationID string
}

// GetResponse is the memory-local get response.
type GetResponse struct {
	domain.Observation
}

// ForgetRequest is the memory-local forget request.
type ForgetRequest struct {
	ObservationID string
}

// ForgetResponse is the memory-local forget response.
type ForgetResponse struct {
	ObservationID string
	ForgottenAt   int64
}

// StatusResponse is the memory-local status response.
type StatusResponse struct {
	DBSizeBytes      int64
	ObservationCount int64
	ForgottenCount   int64
	SessionCount     int64
	OldestTimestamp  int64
	NewestTimestamp  int64
	FTSStatus        domain.FTSStatus
	QueueDepth       int64
	EventsDropped    int64
	MaxDBSizeBytes   int64
	DBUsagePercent   float64
}

// Engine is the memory subsystem backed by SQLite.
type Engine struct {
	store  *Store
	cfg    config.MemoryConfig
	batchN int64
}

// NewEngine creates a memory engine backed by the given store.
func NewEngine(store *Store, cfg config.MemoryConfig) *Engine {
	return &Engine{store: store, cfg: cfg}
}

// Search performs FTS5 search with ranking (BM25 + recency + session affinity).
func (e *Engine) Search(ctx context.Context, req SearchRequest) (*SearchResponse, error) {
	hookTypes := make([]string, len(req.HookTypes))
	for i, ht := range req.HookTypes {
		hookTypes[i] = string(ht)
	}

	offset := 0
	if req.Cursor != "" {
		fmt.Sscanf(req.Cursor, "%d", &offset)
	}

	results, totalEstimate, err := e.store.SearchFTS(ctx, req.Query, req.SessionID, hookTypes, req.FromTs, req.ToTs, req.Limit, offset)
	if err != nil {
		return nil, err
	}

	now := time.Now().UnixMilli()
	searchResults := make([]SearchHit, len(results))

	var minRank, maxRank float64
	if len(results) > 0 {
		minRank = results[0].FTSRank
		maxRank = results[0].FTSRank
		for _, r := range results[1:] {
			if r.FTSRank < minRank {
				minRank = r.FTSRank
			}
			if r.FTSRank > maxRank {
				maxRank = r.FTSRank
			}
		}
	}

	for i, r := range results {
		normalizedFTS := normalizeBM25(r.FTSRank, minRank, maxRank)
		recency := recencyScore(r.Timestamp, now, 168)
		affinity := sessionAffinity(r.SessionID, req.SessionID, r.Timestamp, now)
		score := normalizedFTS*0.6 + recency*0.3 + affinity*0.1

		searchResults[i] = SearchHit{
			ObservationID: r.ObservationID,
			SessionID:     r.SessionID,
			Timestamp:     r.Timestamp,
			HookType:      domain.HookType(r.HookType),
			Summary:       r.Summary,
			Tags:          r.Tags,
			Score:         score,
		}
	}

	sortByScore(searchResults)

	nextCursor := ""
	if int64(offset+req.Limit) < totalEstimate {
		nextCursor = fmt.Sprintf("%d", offset+req.Limit)
	}

	return &SearchResponse{
		Results:       searchResults,
		TotalEstimate: totalEstimate,
		NextCursor:    nextCursor,
	}, nil
}

// Timeline retrieves observations in chronological order.
func (e *Engine) Timeline(ctx context.Context, req TimelineRequest) (*TimelineResponse, error) {
	now := time.Now().UnixMilli()
	windowMs := parseWindow(req.Window)
	endTs := now
	startTs := now - windowMs

	if len(req.AnchorIDs) > 0 {
		for _, id := range req.AnchorIDs {
			obs, err := e.store.GetObservation(ctx, id)
			if err != nil {
				continue
			}
			anchorStart := obs.Timestamp - 30*60*1000
			anchorEnd := obs.Timestamp + 30*60*1000
			if anchorStart < startTs {
				startTs = anchorStart
			}
			if anchorEnd > endTs {
				endTs = anchorEnd
			}
		}
	}

	offset := 0
	if req.Cursor != "" {
		fmt.Sscanf(req.Cursor, "%d", &offset)
	}

	observations, err := e.store.Timeline(ctx, startTs, endTs, req.SessionID, req.Limit, offset)
	if err != nil {
		return nil, err
	}

	entries := make([]TimelineEntry, len(observations))
	for i, obs := range observations {
		entries[i] = TimelineEntry{
			ObservationID: obs.ObservationID,
			SessionID:     obs.SessionID,
			Timestamp:     obs.Timestamp,
			HookType:      domain.HookType(obs.HookType),
			Summary:       obs.Summary,
			Tags:          obs.Tags,
			Provenance:    obs.Provenance,
		}
	}

	nextCursor := ""
	if len(observations) == req.Limit {
		nextCursor = fmt.Sprintf("%d", offset+req.Limit)
	}

	return &TimelineResponse{
		Observations: entries,
		WindowStart:  startTs,
		WindowEnd:    endTs,
		NextCursor:   nextCursor,
	}, nil
}

// Get retrieves full detail for a single observation.
func (e *Engine) Get(ctx context.Context, req GetRequest) (*GetResponse, error) {
	obs, err := e.store.GetObservation(ctx, req.ObservationID)
	if err != nil {
		return nil, domain.ErrObservationNotFound(req.ObservationID)
	}

	var forgottenAt int64
	if obs.ForgottenAt != nil {
		forgottenAt = *obs.ForgottenAt
	}

	return &GetResponse{
		Observation: domain.Observation{
			ObservationID:  obs.ObservationID,
			SessionID:      obs.SessionID,
			Timestamp:      obs.Timestamp,
			HookType:       domain.HookType(obs.HookType),
			Summary:        obs.Summary,
			Detail:         obs.Detail,
			Tags:           obs.Tags,
			RedactionFlags: obs.RedactionFlags,
			Provenance:     obs.Provenance,
			Forgotten:      obs.Forgotten,
			ForgottenAt:    forgottenAt,
			CreatedAt:      obs.CreatedAt,
		},
	}, nil
}

// Forget tombstones an observation.
func (e *Engine) Forget(ctx context.Context, req ForgetRequest) (*ForgetResponse, error) {
	now := time.Now().UnixMilli()
	if err := e.store.ForgetObservation(ctx, req.ObservationID, now); err != nil {
		return nil, domain.ErrObservationNotFound(req.ObservationID)
	}
	return &ForgetResponse{
		ObservationID: req.ObservationID,
		ForgottenAt:   now,
	}, nil
}

// Status reports memory subsystem health.
func (e *Engine) Status(ctx context.Context) (*StatusResponse, error) {
	stats, err := e.store.Stats(ctx)
	if err != nil {
		return nil, err
	}

	ftsStatus := domain.FTSHealthy
	var ftsCount int64
	if err := e.store.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM observations_fts").Scan(&ftsCount); err != nil {
		ftsStatus = domain.FTSDegraded
	}

	usagePercent := 0.0
	if e.cfg.MaxDBSizeBytes > 0 {
		usagePercent = float64(stats.DBSizeBytes) / float64(e.cfg.MaxDBSizeBytes) * 100
	}

	return &StatusResponse{
		DBSizeBytes:      stats.DBSizeBytes,
		ObservationCount: stats.ObservationCount,
		ForgottenCount:   stats.ForgottenCount,
		SessionCount:     stats.SessionCount,
		OldestTimestamp:  stats.OldestTimestamp,
		NewestTimestamp:  stats.NewestTimestamp,
		FTSStatus:        ftsStatus,
		MaxDBSizeBytes:   e.cfg.MaxDBSizeBytes,
		DBUsagePercent:   usagePercent,
	}, nil
}

// HandleHook converts a hook event into an observation and persists it.
func (e *Engine) HandleHook(ctx context.Context, event domain.HookEvent) error {
	obs := e.hookToObservation(event)
	if err := e.store.InsertObservation(ctx, obs); err != nil {
		return err
	}
	_ = e.store.UpsertSession(ctx, event.SessionID, event.Timestamp)

	e.batchN++
	if e.batchN%100 == 0 {
		_ = e.store.EnforceRetention(ctx, e.cfg.MaxDBSizeBytes, e.cfg.MaxObservations, e.cfg.TTLDays)
	}
	return nil
}

// Purge deletes all memory data.
func (e *Engine) Purge(ctx context.Context) error {
	return e.store.Purge()
}

// Close closes the underlying store.
func (e *Engine) Close() error {
	if e.store != nil {
		return e.store.Close()
	}
	return nil
}

// --- Internal helpers ---

func (e *Engine) hookToObservation(event domain.HookEvent) *Observation {
	id := generateUUIDv7()
	now := time.Now().UnixMilli()
	ts := event.Timestamp
	if ts == 0 {
		ts = now
	}

	hookType := string(event.Type)
	summary := ""
	detail := ""
	var tags []string

	switch p := event.Payload.(type) {
	case domain.SessionStartPayload:
		summary = "Session started"
		detail = fmt.Sprintf("Project root: %s", p.ProjectRoot)
	case domain.UserPromptSubmitPayload:
		summary = truncate(p.PromptSummary, 2048)
		detail = truncate(p.PromptSummary, 8192)
		tags = p.Tags
	case domain.PostToolUsePayload:
		outcome := "success"
		if !p.Success {
			outcome = "failure"
		}
		summary = fmt.Sprintf("%s: %s", p.ToolName, outcome)
		detail = fmt.Sprintf("Input: %s\nOutput: %s", truncate(p.ToolInputSummary, 1024), truncate(p.ToolOutputSummary, 2048))
		tags = extractToolTags(p)
	case domain.StopPayload:
		summary = fmt.Sprintf("Stop: %s", p.Reason)
		detail = truncate(p.TurnSummary, 8192)
	case domain.SessionEndPayload:
		summary = "Session ended"
		detail = fmt.Sprintf("Observations: %d", p.ObservationCount)
	}

	provenance := fmt.Sprintf("[session:%s][hook:%s][ts:%s]",
		event.SessionID, hookType, time.UnixMilli(ts).UTC().Format(time.RFC3339))

	if tags == nil {
		tags = []string{}
	}

	return &Observation{
		ObservationID:  id,
		SessionID:      event.SessionID,
		Timestamp:      ts,
		HookType:       hookType,
		Summary:        summary,
		Detail:         detail,
		Tags:           tags,
		RedactionFlags: []string{},
		Provenance:     provenance,
		Forgotten:      false,
		CreatedAt:      now,
	}
}

func generateUUIDv7() string {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New().String()
	}
	return id.String()
}

func truncate(s string, maxLen int) string {
	if len(s) > maxLen {
		return s[:maxLen]
	}
	return s
}

func extractToolTags(p domain.PostToolUsePayload) []string {
	tags := []string{fmt.Sprintf("tool:%s", p.ToolName)}
	for _, f := range p.AffectedFiles {
		parts := strings.Split(f, ".")
		if len(parts) > 1 {
			ext := parts[len(parts)-1]
			tags = append(tags, ext)
		}
	}
	// Deduplicate.
	seen := make(map[string]bool)
	var deduped []string
	for _, t := range tags {
		t = strings.ToLower(t)
		if !seen[t] {
			seen[t] = true
			deduped = append(deduped, t)
		}
	}
	if len(deduped) > 32 {
		deduped = deduped[:32]
	}
	return deduped
}

// normalizeBM25 normalizes FTS5 BM25 rank to [0,1] where 1 = best.
// FTS5 bm25() returns negative values; lower (more negative) = better match.
func normalizeBM25(rank, minRank, maxRank float64) float64 {
	if minRank == maxRank {
		return 1.0
	}
	return 1.0 - (rank-minRank)/(maxRank-minRank)
}

// recencyScore computes exponential decay: exp(-age_hours / halfLifeHours).
func recencyScore(timestamp, now int64, halfLifeHours float64) float64 {
	ageMs := float64(now - timestamp)
	ageHours := ageMs / (1000 * 60 * 60)
	if ageHours < 0 {
		ageHours = 0
	}
	return math.Exp(-ageHours / halfLifeHours)
}

// sessionAffinity returns a boost for same-session or recent-session observations.
func sessionAffinity(obsSessionID, currentSessionID string, obsTimestamp, now int64) float64 {
	if currentSessionID != "" && obsSessionID == currentSessionID {
		return 1.0
	}
	ageMs := float64(now - obsTimestamp)
	ageHours := ageMs / (1000 * 60 * 60)
	if ageHours <= 24 {
		return 0.5
	}
	return 0.0
}

func parseWindow(w string) int64 {
	switch w {
	case "1h":
		return 60 * 60 * 1000
	case "4h":
		return 4 * 60 * 60 * 1000
	case "1d":
		return 24 * 60 * 60 * 1000
	case "7d":
		return 7 * 24 * 60 * 60 * 1000
	case "30d":
		return 30 * 24 * 60 * 60 * 1000
	default:
		return 60 * 60 * 1000 // default 1h
	}
}

// sortByScore sorts search results by score descending (simple insertion sort for small slices).
func sortByScore(results []SearchHit) {
	for i := 1; i < len(results); i++ {
		key := results[i]
		j := i - 1
		for j >= 0 && results[j].Score < key.Score {
			results[j+1] = results[j]
			j--
		}
		results[j+1] = key
	}
}
