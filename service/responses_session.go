package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"

	"gorm.io/gorm/clause"
)

// pendingSyncEntry represents a session that failed to write to the DB
// and is queued in Redis for later reconciliation.
type pendingSyncEntry struct {
	ResponseID string          `json:"response_id"`
	UserID     int             `json:"user_id"`
	Model      string          `json:"model"`
	Data       json.RawMessage `json:"data"`
	RecordedAt string          `json:"recorded_at"`
}

const (
	responsesSessionKeyPrefix       = "responses_session:"
	responsesSessionStatsKey        = "responses_session:stats"
	responsesSessionIndexKey        = "responses_session:index:"
	responsesSessionPendingKey      = "responses_session:pending_sync:"
	responsesSessionTTL             = 30 * time.Minute
	responsesSessionCleanupInterval = 5 * time.Minute
	sessionSaveMaxRetries           = 3
	sessionSaveRetryBaseDelay       = 100 * time.Millisecond
)

var (
	sessionCleanupOnce   sync.Once
	sessionStats         *model.ResponsesSessionStats
	sessionStatsTime     time.Time
	sessionStatsTTL      = 60 * time.Second
	sessionStatsMutex    sync.RWMutex
	sessionPendingOnce   sync.Once
)

// ResponsesSessionData stores the conversation state for a responses API session.
type ResponsesSessionData struct {
	Messages []dto.Message `json:"messages"`
	Model    string        `json:"model"`
}

// SaveResponsesSession stores the conversation messages under the given response ID.
// Uses Redis for fast access and database for persistence.
func SaveResponsesSession(responseID string, data *ResponsesSessionData) error {
	return SaveResponsesSessionWithUser(responseID, data, 0)
}

// SaveResponsesSessionWithUser stores the conversation with user association.
// Strategy: write DB first (source of truth) with retry, then write Redis (cache).
// If DB write fails after retries, the pending data is recorded in Redis for later sync.
func SaveResponsesSessionWithUser(responseID string, data *ResponsesSessionData, userID int) error {
	if responseID == "" || data == nil {
		return nil
	}

	// Marshal data
	jsonData, err := common.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to marshal session data: %w", err)
	}

	expiresAt := time.Now().Add(responsesSessionTTL)
	dbSession := &model.ResponsesSession{
		ResponseID:   responseID,
		UserID:       userID,
		Model:        data.Model,
		MessagesData: string(jsonData),
		Status:       "active",
		ExpiresAt:    expiresAt,
	}

	// Step 1: Write to database first (source of truth) with retry
	dbErr := saveToDatabaseWithRetry(responseID, dbSession, string(jsonData), data.Model, expiresAt)
	if dbErr != nil {
		// DB write failed after retries — record pending sync in Redis as compensation
		common.SysLog(fmt.Sprintf("DB write failed for session %s after retries: %v, recording pending sync", responseID, dbErr))
		recordPendingSync(responseID, string(jsonData), userID, data.Model)
		return fmt.Errorf("failed to save session to database: %w", dbErr)
	}

	// Step 2: Write to Redis cache (best-effort, non-fatal on failure)
	if common.RedisEnabled {
		key := responsesSessionKeyPrefix + responseID
		if redisErr := common.RedisSet(key, string(jsonData), responsesSessionTTL); redisErr != nil {
			// Redis failure is non-fatal — data is safely in DB
			common.SysLog(fmt.Sprintf("Redis cache write failed for session %s: %v", responseID, redisErr))
		}
	}

	return nil
}

// saveToDatabaseWithRetry writes to DB with exponential backoff retry.
// Uses an atomic upsert to avoid the race condition in the previous
// check-then-act (read then create-or-update) pattern.
func saveToDatabaseWithRetry(responseID string, dbSession *model.ResponsesSession, jsonData, modelName string, expiresAt time.Time) error {
	var lastErr error
	for attempt := 0; attempt < sessionSaveMaxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff: 100ms, 200ms, 400ms, ...
			delay := sessionSaveRetryBaseDelay * time.Duration(1<<(attempt-1))
			time.Sleep(delay)
		}

		// Atomic upsert using GORM clause.OnConflict.
		// This works across SQLite (INSERT OR REPLACE), MySQL (INSERT ... ON DUPLICATE KEY UPDATE),
		// and PostgreSQL (INSERT ... ON CONFLICT DO UPDATE).
		lastErr = model.DB.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "response_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"messages_data", "model", "expires_at", "status", "user_id"}),
		}).Create(dbSession).Error

		if lastErr == nil {
			return nil
		}
		common.SysLog(fmt.Sprintf("DB save attempt %d/%d failed for session %s: %v", attempt+1, sessionSaveMaxRetries, responseID, lastErr))
	}
	return lastErr
}

// recordPendingSync stores session data in Redis for later reconciliation when DB write fails.
func recordPendingSync(responseID, jsonData string, userID int, modelName string) {
	if !common.RedisEnabled {
		return
	}
	pendingKey := responsesSessionPendingKey + responseID
	entry := pendingSyncEntry{
		ResponseID: responseID,
		UserID:     userID,
		Model:      modelName,
		Data:       json.RawMessage(jsonData),
		RecordedAt: time.Now().Format(time.RFC3339),
	}
	pendingData, err := common.Marshal(entry)
	if err != nil {
		common.SysLog(fmt.Sprintf("failed to marshal pending sync entry for session %s: %v", responseID, err))
		return
	}
	// Use a longer TTL so pending data survives until reconciliation
	if err := common.RedisSet(pendingKey, string(pendingData), responsesSessionTTL*2); err != nil {
		common.SysLog(fmt.Sprintf("failed to record pending sync for session %s: %v", responseID, err))
	}
}

// LoadResponsesSession retrieves the conversation messages for the given response ID.
// First tries Redis cache, then falls back to database.
func LoadResponsesSession(responseID string) (*ResponsesSessionData, error) {
	if responseID == "" {
		return nil, nil
	}

	// Try Redis cache first
	key := responsesSessionKeyPrefix + responseID
	data, err := common.RedisGet(key)
	if err == nil && data != "" {
		var session ResponsesSessionData
		if err := common.Unmarshal([]byte(data), &session); err == nil {
			return &session, nil
		}
	}

	// Fallback to database
	dbSession, err := model.GetResponsesSessionByResponseID(responseID)
	if err != nil || dbSession == nil {
		return nil, nil // session expired or not found
	}

	// Check if expired
	if time.Now().After(dbSession.ExpiresAt) {
		// Clean up expired session
		_ = DeleteResponsesSession(responseID)
		return nil, nil
	}

	// Unmarshal and cache in Redis for future fast access
	var session ResponsesSessionData
	if err := common.Unmarshal([]byte(dbSession.MessagesData), &session); err != nil {
		return nil, fmt.Errorf("failed to unmarshal session data: %w", err)
	}

	// Re-cache in Redis
	remaining := time.Until(dbSession.ExpiresAt)
	if remaining > 0 {
		_ = common.RedisSet(key, dbSession.MessagesData, remaining)
	}

	return &session, nil
}

// DeleteResponsesSession removes a session from both Redis and database.
func DeleteResponsesSession(responseID string) error {
	// Delete from Redis cache
	key := responsesSessionKeyPrefix + responseID
	if err := common.RedisDel(key); err != nil {
		// Log but don't fail, database cleanup is more important
		common.SysLog(fmt.Sprintf("failed to delete session from Redis: %v", err))
	}

	// Delete pending sync key as well
	pendingKey := responsesSessionPendingKey + responseID
	if err := common.RedisDel(pendingKey); err != nil {
		common.SysLog(fmt.Sprintf("failed to delete pending sync from Redis: %v", err))
	}

	// Delete from database
	return model.DeleteResponsesSession(responseID)
}

// RefreshResponsesSession extends the TTL of an existing session.
func RefreshResponsesSession(responseID string) error {
	if responseID == "" {
		return nil
	}

	// Try to load and re-save to refresh TTL
	data, err := LoadResponsesSession(responseID)
	if err != nil || data == nil {
		return fmt.Errorf("session not found or expired")
	}

	return SaveResponsesSession(responseID, data)
}

// GetUserSessions retrieves sessions for a specific user.
func GetUserSessions(userID int, page, pageSize int) ([]*model.ResponsesSession, int64, error) {
	offset := (page - 1) * pageSize
	return model.GetResponsesSessionsByUserID(userID, offset, pageSize)
}

// StartSessionCleanup starts the background cleanup task for expired sessions.
// The goroutine stops when ctx is cancelled (e.g. during graceful shutdown).
func StartSessionCleanup(ctx context.Context) {
	sessionCleanupOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(responsesSessionCleanupInterval)
			defer ticker.Stop()

			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					CleanExpiredSessions()
				}
			}
		}()
	})
}

// CleanExpiredSessions removes expired sessions from database.
func CleanExpiredSessions() (int64, error) {
	deleted, err := model.DeleteExpiredResponsesSessions()
	if err != nil {
		common.SysLog(fmt.Sprintf("failed to clean expired sessions: %v", err))
		return 0, err
	}

	if deleted > 0 {
		common.SysLog(fmt.Sprintf("cleaned %d expired sessions", deleted))
	}

	return deleted, nil
}

// ArchiveOldSessions archives sessions older than the specified duration.
func ArchiveOldSessions(olderThan time.Duration) (int64, error) {
	archived, err := model.ArchiveOldResponsesSessions(olderThan)
	if err != nil {
		common.SysLog(fmt.Sprintf("failed to archive old sessions: %v", err))
		return 0, err
	}

	if archived > 0 {
		common.SysLog(fmt.Sprintf("archived %d old sessions", archived))
	}

	return archived, nil
}

// GetSessionStats returns current session statistics.
// The result is cached for sessionStatsTTL to avoid hammering the database.
func GetSessionStats() (*model.ResponsesSessionStats, error) {
	sessionStatsMutex.RLock()
	if sessionStats != nil && time.Since(sessionStatsTime) <= sessionStatsTTL {
		defer sessionStatsMutex.RUnlock()
		return sessionStats, nil
	}
	sessionStatsMutex.RUnlock()

	// Fetch fresh stats
	stats, err := model.GetResponsesSessionStats()
	if err != nil {
		return nil, err
	}

	sessionStatsMutex.Lock()
	sessionStats = stats
	sessionStatsTime = time.Now()
	sessionStatsMutex.Unlock()

	return stats, nil
}

// RefreshSessionStats forces a refresh of cached session statistics.
func RefreshSessionStats() (*model.ResponsesSessionStats, error) {
	stats, err := model.GetResponsesSessionStats()
	if err != nil {
		return nil, err
	}

	sessionStatsMutex.Lock()
	sessionStats = stats
	sessionStatsTime = time.Now()
	sessionStatsMutex.Unlock()

	return stats, nil
}

// GetSessionStatsByModel returns session statistics grouped by model.
func GetSessionStatsByModel() ([]model.ModelSessionStat, error) {
	return model.GetResponsesSessionStatsByModel()
}

// BackupSessions creates a backup of sessions within a time range.
func BackupSessions(startTime, endTime time.Time) ([]model.BackupResponsesSession, error) {
	return model.ExportSessionsForBackup(startTime, endTime)
}

// RestoreSessions restores sessions from backup data.
func RestoreSessions(backups []model.BackupResponsesSession) (int64, error) {
	return model.ImportSessionsFromBackup(backups)
}

// BackupRecentSessions creates a backup of sessions from the last N hours.
func BackupRecentSessions(hours int) ([]model.BackupResponsesSession, error) {
	startTime := time.Now().Add(-time.Duration(hours) * time.Hour)
	return BackupSessions(startTime, time.Now())
}

// CleanupAndArchive performs both cleanup of expired sessions and archiving of old ones.
func CleanupAndArchive(archiveAfter time.Duration) (cleaned, archived int64, err error) {
	cleaned, err = CleanExpiredSessions()
	if err != nil {
		return 0, 0, err
	}

	archived, err = ArchiveOldSessions(archiveAfter)
	if err != nil {
		return cleaned, 0, err
	}

	return cleaned, archived, nil
}

// GetSessionHealth returns a health check for the session management system.
func GetSessionHealth() map[string]interface{} {
	health := make(map[string]interface{})

	stats, err := GetSessionStats()
	if err != nil {
		health["status"] = "error"
		health["error"] = err.Error()
		return health
	}

	health["status"] = "healthy"
	health["total_sessions"] = stats.TotalSessions
	health["active_sessions"] = stats.ActiveSessions
	health["expired_sessions"] = stats.ExpiredSessions
	health["archived_sessions"] = stats.ArchivedSessions
	health["sessions_last_hour"] = stats.SessionsLastHour
	health["sessions_last_24_hours"] = stats.SessionsLast24Hours

	// Calculate health metrics
	if stats.TotalSessions > 0 {
		expiredRatio := float64(stats.ExpiredSessions) / float64(stats.TotalSessions)
		health["expired_ratio"] = fmt.Sprintf("%.2f", expiredRatio)

		if expiredRatio > 0.5 {
			health["warning"] = "High expired session ratio"
		}
	}

	return health
}

// InvalidateSessionCache removes a session from Redis cache only.
// Useful when you want to force a database read on next access.
func InvalidateSessionCache(responseID string) error {
	key := responsesSessionKeyPrefix + responseID
	return common.RedisDel(key)
}

// BatchDeleteSessions removes multiple sessions by response IDs.
func BatchDeleteSessions(responseIDs []string) (int64, error) {
	var deleted int64
	for _, id := range responseIDs {
		if err := DeleteResponsesSession(id); err != nil {
			common.SysLog(fmt.Sprintf("failed to delete session %s: %v", id, err))
			continue
		}
		deleted++
	}
	return deleted, nil
}

// ConsistencyReport describes the consistency state between Redis and DB.
type ConsistencyReport struct {
	CheckedAt       time.Time `json:"checked_at"`
	TotalChecked    int       `json:"total_checked"`
	Consistent      int       `json:"consistent"`
	Inconsistent    int       `json:"inconsistent"`
	PendingSync     int       `json:"pending_sync"`
	InconsistentIDs []string  `json:"inconsistent_ids,omitempty"`
	PendingSyncIDs  []string  `json:"pending_sync_ids,omitempty"`
}

// CheckSessionConsistency verifies that Redis and DB session data are in sync.
// It samples active sessions from DB and compares their data with Redis cache.
func CheckSessionConsistency(sampleSize int) (*ConsistencyReport, error) {
	report := &ConsistencyReport{
		CheckedAt: time.Now(),
	}

	// 1. Check for pending sync entries (DB write failed, data only in Redis)
	if common.RedisEnabled {
		pendingIDs, err := getPendingSyncIDs()
		if err != nil {
			common.SysLog(fmt.Sprintf("failed to get pending sync IDs: %v", err))
		} else {
			report.PendingSync = len(pendingIDs)
			report.PendingSyncIDs = pendingIDs
		}
	}

	// 2. Sample active sessions from DB and compare with Redis
	sessions, err := model.GetActiveResponsesSessions(sampleSize)
	if err != nil {
		return report, fmt.Errorf("failed to get active sessions: %w", err)
	}

	for _, session := range sessions {
		report.TotalChecked++

		if !common.RedisEnabled {
			// Without Redis, DB is the only source — always consistent
			report.Consistent++
			continue
		}

		key := responsesSessionKeyPrefix + session.ResponseID
		redisData, redisErr := common.RedisGet(key)

		if redisErr != nil || redisData == "" {
			// Not in Redis — this is fine, it will be cached on next read
			report.Consistent++
			continue
		}

		// Compare the data
		if redisData == session.MessagesData {
			report.Consistent++
		} else {
			report.Inconsistent++
			report.InconsistentIDs = append(report.InconsistentIDs, session.ResponseID)
		}
	}

	return report, nil
}

// RepairSessionConsistency fixes inconsistencies between Redis and DB.
// Strategy: DB is the source of truth — overwrite Redis with DB data.
func RepairSessionConsistency(dryRun bool) (*ConsistencyReport, error) {
	report, err := CheckSessionConsistency(0) // 0 means check all
	if err != nil {
		return report, err
	}

	if dryRun {
		return report, nil
	}

	repaired := 0

	// 1. Fix inconsistent Redis data — overwrite with DB data (source of truth)
	for _, responseID := range report.InconsistentIDs {
		dbSession, err := model.GetResponsesSessionByResponseID(responseID)
		if err != nil || dbSession == nil {
			continue
		}

		// Check if DB session is still valid
		if time.Now().After(dbSession.ExpiresAt) || dbSession.Status != "active" {
			// DB session expired — delete Redis cache
			key := responsesSessionKeyPrefix + responseID
			_ = common.RedisDel(key)
		} else {
			// Overwrite Redis with DB data
			key := responsesSessionKeyPrefix + responseID
			remaining := time.Until(dbSession.ExpiresAt)
			if remaining > 0 {
				if err := common.RedisSet(key, dbSession.MessagesData, remaining); err != nil {
					common.SysLog(fmt.Sprintf("failed to repair Redis cache for session %s: %v", responseID, err))
					continue
				}
			}
		}
		repaired++
	}

	// 2. Process pending sync entries — retry DB write
	synced := reconcilePendingSync()

	if repaired > 0 || synced > 0 {
		common.SysLog(fmt.Sprintf("session consistency repair: fixed %d inconsistent entries, synced %d pending entries", repaired, synced))
	}

	// Refresh the report after repair
	return CheckSessionConsistency(0)
}

// reconcilePendingSync processes all pending sync entries by retrying DB writes.
// Returns the number of successfully synced entries.
func reconcilePendingSync() int {
	if !common.RedisEnabled {
		return 0
	}

	pendingIDs, err := getPendingSyncIDs()
	if err != nil || len(pendingIDs) == 0 {
		return 0
	}

	synced := 0
	for _, responseID := range pendingIDs {
		pendingKey := responsesSessionPendingKey + responseID
		pendingData, err := common.RedisGet(pendingKey)
		if err != nil || pendingData == "" {
			// Already gone, clean up just in case
			_ = common.RedisDel(pendingKey)
			continue
		}

		// Load from Redis cache (the actual session data)
		cacheKey := responsesSessionKeyPrefix + responseID
		cacheData, cacheErr := common.RedisGet(cacheKey)
		if cacheErr != nil || cacheData == "" {
			// No cached data either — nothing to sync
			_ = common.RedisDel(pendingKey)
			continue
		}

		// Parse the session data to reconstruct the DB record
		var session ResponsesSessionData
		if err := common.Unmarshal([]byte(cacheData), &session); err != nil {
			common.SysLog(fmt.Sprintf("failed to unmarshal pending sync data for session %s: %v", responseID, err))
			_ = common.RedisDel(pendingKey)
			continue
		}

		// Try to save to DB with retry
		expiresAt := time.Now().Add(responsesSessionTTL)
		dbSession := &model.ResponsesSession{
			ResponseID:   responseID,
			Model:        session.Model,
			MessagesData: cacheData,
			Status:       "active",
			ExpiresAt:    expiresAt,
		}

		if err := saveToDatabaseWithRetry(responseID, dbSession, cacheData, session.Model, expiresAt); err != nil {
			common.SysLog(fmt.Sprintf("pending sync still failing for session %s: %v", responseID, err))
			continue
		}

		// Successfully synced — remove pending key
		_ = common.RedisDel(pendingKey)
		synced++
	}

	return synced
}

// getPendingSyncIDs returns response IDs that have pending sync entries in Redis.
func getPendingSyncIDs() ([]string, error) {
	if !common.RedisEnabled || common.RDB == nil {
		return nil, nil
	}

	ctx := common.RDB.Context()
	pattern := responsesSessionPendingKey + "*"
	keys, err := common.RDB.Keys(ctx, pattern).Result()
	if err != nil {
		return nil, fmt.Errorf("failed to scan pending sync keys: %w", err)
	}

	ids := make([]string, 0, len(keys))
	prefixLen := len(responsesSessionPendingKey)
	for _, key := range keys {
		if len(key) > prefixLen {
			ids = append(ids, key[prefixLen:])
		}
	}
	return ids, nil
}

// StartPendingSyncReconciliation starts a background goroutine that periodically
// retries pending sync entries. Should be called once at startup.
// The goroutine stops when ctx is cancelled (e.g. during graceful shutdown).
func StartPendingSyncReconciliation(ctx context.Context) {
	sessionPendingOnce.Do(func() {
		go func() {
			// Run once on startup after a short delay
			select {
			case <-ctx.Done():
				return
			case <-time.After(30 * time.Second):
			}
			reconcilePendingSync()

			ticker := time.NewTicker(responsesSessionCleanupInterval)
			defer ticker.Stop()

			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					synced := reconcilePendingSync()
					if synced > 0 {
						common.SysLog(fmt.Sprintf("background reconciliation: synced %d pending sessions", synced))
					}
				}
			}
		}()
	})
}
