package service

import (
	"fmt"
	"os"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

// BackupMetadata contains metadata about a backup.
type BackupMetadata struct {
	ID            string    `json:"id"`
	CreatedAt     time.Time `json:"created_at"`
	SessionCount  int       `json:"session_count"`
	TimeRange     TimeRange `json:"time_range"`
	Checksum      string    `json:"checksum"`
}

// TimeRange represents a time range for backup operations.
type TimeRange struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// BackupResult contains the result of a backup operation.
type BackupResult struct {
	Metadata  BackupMetadata                    `json:"metadata"`
	Sessions  []model.BackupResponsesSession    `json:"sessions"`
}

// CreateBackup creates a comprehensive backup of sessions.
func CreateBackup(startTime, endTime time.Time) (*BackupResult, error) {
	sessions, err := model.ExportSessionsForBackup(startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("failed to export sessions: %w", err)
	}

	// Generate checksum
	data, err := common.Marshal(sessions)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal backup data: %w", err)
	}
	checksum := fmt.Sprintf("%x", simpleChecksum(data))

	metadata := BackupMetadata{
		ID:           fmt.Sprintf("backup_%d", time.Now().UnixMilli()),
		CreatedAt:    time.Now(),
		SessionCount: len(sessions),
		TimeRange: TimeRange{
			Start: startTime,
			End:   endTime,
		},
		Checksum: checksum,
	}

	return &BackupResult{
		Metadata: metadata,
		Sessions: sessions,
	}, nil
}

// CreateFullBackup creates a backup of all sessions.
func CreateFullBackup() (*BackupResult, error) {
	// Use a very early start time to get all sessions
	startTime := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	return CreateBackup(startTime, time.Now())
}

// CreateIncrementalBackup creates a backup since the last backup.
func CreateIncrementalBackup(lastBackupTime time.Time) (*BackupResult, error) {
	return CreateBackup(lastBackupTime, time.Now())
}

// SaveBackupToFile saves a backup result to a JSON file.
func SaveBackupToFile(backup *BackupResult, filePath string) error {
	data, err := common.MarshalIndent(backup, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal backup: %w", err)
	}

	if err := os.WriteFile(filePath, data, 0644); err != nil {
		return fmt.Errorf("failed to write backup file: %w", err)
	}

	return nil
}

// LoadBackupFromFile loads a backup from a JSON file.
func LoadBackupFromFile(filePath string) (*BackupResult, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read backup file: %w", err)
	}

	var backup BackupResult
	if err := common.Unmarshal(data, &backup); err != nil {
		return nil, fmt.Errorf("failed to unmarshal backup: %w", err)
	}

	// Verify checksum
	expectedChecksum := fmt.Sprintf("%x", simpleChecksum(data))
	if backup.Metadata.Checksum != expectedChecksum {
		return nil, fmt.Errorf("backup checksum mismatch: expected %s, got %s",
			expectedChecksum, backup.Metadata.Checksum)
	}

	return &backup, nil
}

// RestoreFromBackup restores sessions from a backup result.
func RestoreFromBackup(backup *BackupResult, overwriteExisting bool) (int64, error) {
	if backup == nil || len(backup.Sessions) == 0 {
		return 0, nil
	}

	var restored int64
	for _, session := range backup.Sessions {
		// Check if session already exists
		existing, _ := model.GetResponsesSessionByResponseID(session.ResponseID)
		if existing != nil && !overwriteExisting {
			// Skip existing session
			continue
		}

		// Import the session
		_, err := model.ImportSessionsFromBackup([]model.BackupResponsesSession{session})
		if err != nil {
			continue // Skip failed imports
		}
		restored++
	}

	return restored, nil
}

// RestoreFromFile restores sessions from a backup file.
func RestoreFromFile(filePath string, overwriteExisting bool) (int64, error) {
	backup, err := LoadBackupFromFile(filePath)
	if err != nil {
		return 0, err
	}

	return RestoreFromBackup(backup, overwriteExisting)
}

// GetBackupHistory returns a list of recent backups (placeholder implementation).
func GetBackupHistory(limit int) []BackupMetadata {
	// In a real implementation, this would query a backup registry
	// For now, return empty slice
	return []BackupMetadata{}
}

// ExportBackupAsJSON exports backup data as JSON bytes.
func ExportBackupAsJSON(backup *BackupResult) ([]byte, error) {
	return common.MarshalIndent(backup, "", "  ")
}

// ImportBackupFromJSON imports backup data from JSON bytes.
func ImportBackupFromJSON(data []byte) (*BackupResult, error) {
	var backup BackupResult
	if err := common.Unmarshal(data, &backup); err != nil {
		return nil, fmt.Errorf("failed to unmarshal backup: %w", err)
	}
	return &backup, nil
}

// simpleChecksum calculates a simple checksum for data integrity.
func simpleChecksum(data []byte) uint32 {
	var checksum uint32
	for _, b := range data {
		checksum = checksum*31 + uint32(b)
	}
	return checksum
}

// ValidateBackupIntegrity validates the integrity of a backup.
func ValidateBackupIntegrity(backup *BackupResult) error {
	if backup == nil {
		return fmt.Errorf("backup is nil")
	}

	if backup.Metadata.SessionCount != len(backup.Sessions) {
		return fmt.Errorf("session count mismatch: metadata says %d, got %d",
			backup.Metadata.SessionCount, len(backup.Sessions))
	}

	// Verify checksum
	data, err := common.Marshal(backup.Sessions)
	if err != nil {
		return fmt.Errorf("failed to marshal sessions for checksum: %w", err)
	}

	expectedChecksum := fmt.Sprintf("%x", simpleChecksum(data))
	if backup.Metadata.Checksum != expectedChecksum {
		return fmt.Errorf("checksum mismatch")
	}

	return nil
}
