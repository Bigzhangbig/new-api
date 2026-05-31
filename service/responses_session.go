package service

import (
	"fmt"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
)

const (
	responsesSessionKeyPrefix    = "responses_session:"
	responsesSessionStatsKey     = "responses_session:stats"
	responsesSessionIndexKey     = "responses_session:index:"
	responsesSessionTTL          = 30 * time.Minute
	responsesSessionCleanupInterval = 5 * time.Minute
)

var (
	sessionCleanupOnce sync.Once
	sessionStats       *model.ResponsesSessionStats
	sessionStatsMutex  sync.RWMutex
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
func SaveResponsesSessionWithUser(responseID string, data *ResponsesSessionData, userID int) error {
	if responseID == "" || data == nil {
		return nil
	}

	// Marshal data
	jsonData, err := common.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to marshal session data: %w", err)
	}

	// Save to Redis for fast access
	key := responsesSessionKeyPrefix + responseID
	if err := common.RedisSet(key, string(jsonData), responsesSessionTTL); err != nil {
		return fmt.Errorf("failed to save session to Redis: %w", err)
	}

	// Save to database for persistence
	expiresAt := time.Now().Add(responsesSessionTTL)
	dbSession := &model.ResponsesSession{
		ResponseID:   responseID,
		UserID:       userID,
		Model:        data.Model,
		MessagesData: string(jsonData),
		Status:       "active",
		ExpiresAt:    expiresAt,
	}

	// Upsert: try to get existing session first
	existing, err := model.GetResponsesSessionByResponseID(responseID)
	if err == nil && existing != nil {
		// Update existing
		existing.MessagesData = string(jsonData)
		existing.Model = data.Model
		existing.ExpiresAt = expiresAt
		existing.Status = "active"
		return model.UpdateResponsesSession(existing)
	}

	// Create new
	return model.CreateResponsesSession(dbSession)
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
	// Delete from Redis
	key := responsesSessionKeyPrefix + responseID
	if err := common.RedisDel(key); err != nil {
		// Log but don't fail, database cleanup is more important
		common.SysLog(fmt.Sprintf("failed to delete session from Redis: %v", err))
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
func StartSessionCleanup() {
	sessionCleanupOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(responsesSessionCleanupInterval)
			defer ticker.Stop()

			for range ticker.C {
				CleanExpiredSessions()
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
func GetSessionStats() (*model.ResponsesSessionStats, error) {
	sessionStatsMutex.RLock()
	if sessionStats != nil {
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
