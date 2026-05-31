package model

import (
	"testing"
	"time"
)

func TestResponsesSessionTableName(t *testing.T) {
	session := ResponsesSession{}
	if session.TableName() != "responses_sessions" {
		t.Errorf("TableName() = %s, want responses_sessions", session.TableName())
	}
}

func TestResponsesSessionStats(t *testing.T) {
	stats := &ResponsesSessionStats{}

	// Test initial state
	if stats.TotalSessions != 0 {
		t.Errorf("TotalSessions = %d, want 0", stats.TotalSessions)
	}
	if stats.ActiveSessions != 0 {
		t.Errorf("ActiveSessions = %d, want 0", stats.ActiveSessions)
	}
	if stats.ExpiredSessions != 0 {
		t.Errorf("ExpiredSessions = %d, want 0", stats.ExpiredSessions)
	}
	if stats.ArchivedSessions != 0 {
		t.Errorf("ArchivedSessions = %d, want 0", stats.ArchivedSessions)
	}
	if stats.SessionsLastHour != 0 {
		t.Errorf("SessionsLastHour = %d, want 0", stats.SessionsLastHour)
	}
	if stats.SessionsLast24Hours != 0 {
		t.Errorf("SessionsLast24Hours = %d, want 0", stats.SessionsLast24Hours)
	}
}

func TestModelSessionStat(t *testing.T) {
	stat := ModelSessionStat{
		Model:       "gpt-4",
		Count:       100,
		LastCreated: time.Now(),
	}

	if stat.Model != "gpt-4" {
		t.Errorf("Model = %s, want gpt-4", stat.Model)
	}
	if stat.Count != 100 {
		t.Errorf("Count = %d, want 100", stat.Count)
	}
}

func TestBackupResponsesSession(t *testing.T) {
	now := time.Now()
	backup := BackupResponsesSession{
		ID:           1,
		ResponseID:   "resp-123",
		UserID:       100,
		Model:        "gpt-4",
		MessagesData: `{"messages": []}`,
		Status:       "active",
		ExpiresAt:    now.Add(time.Hour),
		CreatedAt:    now,
		UpdatedAt:    now,
		BackupTime:   now,
	}

	if backup.ID != 1 {
		t.Errorf("ID = %d, want 1", backup.ID)
	}
	if backup.ResponseID != "resp-123" {
		t.Errorf("ResponseID = %s, want resp-123", backup.ResponseID)
	}
	if backup.UserID != 100 {
		t.Errorf("UserID = %d, want 100", backup.UserID)
	}
	if backup.Model != "gpt-4" {
		t.Errorf("Model = %s, want gpt-4", backup.Model)
	}
	if backup.Status != "active" {
		t.Errorf("Status = %s, want active", backup.Status)
	}
}
