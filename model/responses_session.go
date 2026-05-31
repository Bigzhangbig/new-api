package model

import (
	"time"
)

// ResponsesSession stores the conversation state for a responses API session in database.
type ResponsesSession struct {
	ID           int64     `gorm:"primaryKey;autoIncrement"`
	ResponseID   string    `gorm:"type:varchar(255);uniqueIndex;not null"`
	UserID       int       `gorm:"index;not null"`
	Model        string    `gorm:"type:varchar(255);not null"`
	MessagesData string    `gorm:"type:text;not null"` // JSON serialized messages
	Status       string    `gorm:"type:varchar(32);not null;default:'active';index:idx_responses_session_status_expires,Priority:1"` // active, expired, archived
	ExpiresAt    time.Time `gorm:"not null;index:idx_responses_session_status_expires,Priority:2"`
	CreatedAt    time.Time `gorm:"autoCreateTime"`
	UpdatedAt    time.Time `gorm:"autoUpdateTime"`
}

func (ResponsesSession) TableName() string {
	return "responses_sessions"
}

// CreateResponsesSession creates a new session record in database.
func CreateResponsesSession(session *ResponsesSession) error {
	return DB.Create(session).Error
}

// GetResponsesSessionByResponseID retrieves a session by response ID.
func GetResponsesSessionByResponseID(responseID string) (*ResponsesSession, error) {
	var session ResponsesSession
	err := DB.Where("response_id = ?", responseID).First(&session).Error
	if err != nil {
		return nil, err
	}
	return &session, nil
}

// GetResponsesSessionsByUserID retrieves sessions for a specific user with pagination.
func GetResponsesSessionsByUserID(userID int, offset, limit int) ([]*ResponsesSession, int64, error) {
	var sessions []*ResponsesSession
	var total int64

	query := DB.Model(&ResponsesSession{}).Where("user_id = ?", userID)
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	err := query.Order("created_at DESC").Offset(offset).Limit(limit).Find(&sessions).Error
	return sessions, total, err
}

// UpdateResponsesSession updates an existing session record.
func UpdateResponsesSession(session *ResponsesSession) error {
	return DB.Save(session).Error
}

// DeleteResponsesSession deletes a session record by response ID.
func DeleteResponsesSession(responseID string) error {
	return DB.Where("response_id = ?", responseID).Delete(&ResponsesSession{}).Error
}

// DeleteExpiredResponsesSessions deletes all sessions that have expired.
func DeleteExpiredResponsesSessions() (int64, error) {
	result := DB.Where("expires_at < ? AND status = ?", time.Now(), "active").
		Delete(&ResponsesSession{})
	return result.RowsAffected, result.Error
}

// ArchiveOldResponsesSessions archives sessions older than the specified duration.
func ArchiveOldResponsesSessions(olderThan time.Duration) (int64, error) {
	cutoff := time.Now().Add(-olderThan)
	result := DB.Model(&ResponsesSession{}).
		Where("expires_at < ? AND status = ?", cutoff, "active").
		Update("status", "archived")
	return result.RowsAffected, result.Error
}

// GetResponsesSessionStats returns statistics about responses sessions.
func GetResponsesSessionStats() (*ResponsesSessionStats, error) {
	stats := &ResponsesSessionStats{}

	// Total sessions
	if err := DB.Model(&ResponsesSession{}).Count(&stats.TotalSessions).Error; err != nil {
		return nil, err
	}

	// Active sessions
	if err := DB.Model(&ResponsesSession{}).
		Where("status = ? AND expires_at > ?", "active", time.Now()).
		Count(&stats.ActiveSessions).Error; err != nil {
		return nil, err
	}

	// Expired sessions
	if err := DB.Model(&ResponsesSession{}).
		Where("expires_at <= ? OR status = ?", time.Now(), "expired").
		Count(&stats.ExpiredSessions).Error; err != nil {
		return nil, err
	}

	// Archived sessions
	if err := DB.Model(&ResponsesSession{}).
		Where("status = ?", "archived").
		Count(&stats.ArchivedSessions).Error; err != nil {
		return nil, err
	}

	// Sessions created in last hour
	oneHourAgo := time.Now().Add(-time.Hour)
	if err := DB.Model(&ResponsesSession{}).
		Where("created_at > ?", oneHourAgo).
		Count(&stats.SessionsLastHour).Error; err != nil {
		return nil, err
	}

	// Sessions created in last 24 hours
	twentyFourHoursAgo := time.Now().Add(-24 * time.Hour)
	if err := DB.Model(&ResponsesSession{}).
		Where("created_at > ?", twentyFourHoursAgo).
		Count(&stats.SessionsLast24Hours).Error; err != nil {
		return nil, err
	}

	return stats, nil
}

// GetResponsesSessionStatsByModel returns session statistics grouped by model.
func GetResponsesSessionStatsByModel() ([]ModelSessionStat, error) {
	var stats []ModelSessionStat
	err := DB.Model(&ResponsesSession{}).
		Select("model, COUNT(*) as count, MAX(created_at) as last_created").
		Group("model").
		Order("count DESC").
		Find(&stats).Error
	return stats, err
}

// ResponsesSessionStats contains aggregate statistics for responses sessions.
type ResponsesSessionStats struct {
	TotalSessions   int64 `json:"total_sessions"`
	ActiveSessions  int64 `json:"active_sessions"`
	ExpiredSessions int64 `json:"expired_sessions"`
	ArchivedSessions int64 `json:"archived_sessions"`
	SessionsLastHour    int64 `json:"sessions_last_hour"`
	SessionsLast24Hours int64 `json:"sessions_last_24_hours"`
}

// ModelSessionStat contains session statistics for a specific model.
type ModelSessionStat struct {
	Model       string    `json:"model"`
	Count       int64     `json:"count"`
	LastCreated time.Time `json:"last_created"`
}

// BackupResponsesSession represents a backup of session data.
type BackupResponsesSession struct {
	ID           int64     `json:"id"`
	ResponseID   string    `json:"response_id"`
	UserID       int       `json:"user_id"`
	Model        string    `json:"model"`
	MessagesData string    `json:"messages_data"`
	Status       string    `json:"status"`
	ExpiresAt    time.Time `json:"expires_at"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	BackupTime   time.Time `json:"backup_time"`
}

// ExportSessionsForBackup exports sessions for backup within a time range.
func ExportSessionsForBackup(startTime, endTime time.Time) ([]BackupResponsesSession, error) {
	var sessions []ResponsesSession
	err := DB.Where("created_at >= ? AND created_at <= ?", startTime, endTime).
		Find(&sessions).Error
	if err != nil {
		return nil, err
	}

	backup := make([]BackupResponsesSession, len(sessions))
	now := time.Now()
	for i, s := range sessions {
		backup[i] = BackupResponsesSession{
			ID:           s.ID,
			ResponseID:   s.ResponseID,
			UserID:       s.UserID,
			Model:        s.Model,
			MessagesData: s.MessagesData,
			Status:       s.Status,
			ExpiresAt:    s.ExpiresAt,
			CreatedAt:    s.CreatedAt,
			UpdatedAt:    s.UpdatedAt,
			BackupTime:   now,
		}
	}
	return backup, nil
}

// ImportSessionsFromBackup imports sessions from backup data.
func ImportSessionsFromBackup(backups []BackupResponsesSession) (int64, error) {
	sessions := make([]ResponsesSession, len(backups))
	for i, b := range backups {
		sessions[i] = ResponsesSession{
			ResponseID:   b.ResponseID,
			UserID:       b.UserID,
			Model:        b.Model,
			MessagesData: b.MessagesData,
			Status:       b.Status,
			ExpiresAt:    b.ExpiresAt,
			CreatedAt:    b.CreatedAt,
			UpdatedAt:    b.UpdatedAt,
		}
	}

	result := DB.Create(&sessions)
	return result.RowsAffected, result.Error
}
