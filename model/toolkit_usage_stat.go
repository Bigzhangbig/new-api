package model

import (
	"sync"
	"time"
)

// ToolkitUsageStat tracks per-tool usage statistics in database.
type ToolkitUsageStat struct {
	ID              int64      `gorm:"primaryKey;autoIncrement"`
	ToolName        string     `gorm:"type:varchar(64);uniqueIndex;not null"`
	TotalCalls      int64      `gorm:"not null;default:0"`
	SuccessCalls    int64      `gorm:"not null;default:0"`
	ErrorCalls      int64      `gorm:"not null;default:0"`
	TotalDurationMs int64      `gorm:"not null;default:0"`
	AvgDurationMs   float64    `gorm:"not null;default:0"`
	LastCalledAt    *time.Time `gorm:"index"`
	LastSuccessAt   *time.Time
	ErrorLastTime   *time.Time
	LastError       string     `gorm:"type:varchar(512)"`
	CreatedAt       time.Time  `gorm:"autoCreateTime"`
	UpdatedAt       time.Time  `gorm:"autoUpdateTime"`
}

func (ToolkitUsageStat) TableName() string {
	return "toolkit_usage_stats"
}

// ToolkitUsageStatsSnapshot is a point-in-time snapshot of all tool usage stats.
type ToolkitUsageStatsSnapshot struct {
	Stats       []*ToolkitUsageStat `json:"stats"`
	SnapshotAt  time.Time           `json:"snapshot_at"`
	TotalCalls  int64               `json:"total_calls"`
	TotalErrors int64               `json:"total_errors"`
}

// recordBuffer batches usage records in memory before flushing to DB.
var (
	recordBuffer   = make(map[string]*bufferedRecord)
	recordBufferMu sync.Mutex
)

type bufferedRecord struct {
	toolName     string
	totalCalls   int64
	successCalls int64
	errorCalls   int64
	durationMs   int64
	lastError    string
	flushed      bool
}

// RecordToolkitUsage records a tool execution in the in-memory buffer.
func RecordToolkitUsage(toolName string, success bool, durationMs int64, errMsg string) {
	recordBufferMu.Lock()
	defer recordBufferMu.Unlock()

	buf, ok := recordBuffer[toolName]
	if !ok {
		buf = &bufferedRecord{toolName: toolName}
		recordBuffer[toolName] = buf
	}

	buf.totalCalls++
	if success {
		buf.successCalls++
	} else {
		buf.errorCalls++
		if errMsg != "" {
			buf.lastError = errMsg
		}
	}
	buf.durationMs += durationMs
	buf.flushed = false
}

// FlushUsageStats writes buffered usage records to the database.
func FlushUsageStats() {
	recordBufferMu.Lock()
	if len(recordBuffer) == 0 {
		recordBufferMu.Unlock()
		return
	}

	// Swap buffer
	toFlush := recordBuffer
	recordBuffer = make(map[string]*bufferedRecord)
	recordBufferMu.Unlock()

	now := time.Now()

	for toolName, buf := range toFlush {
		if buf.flushed {
			continue
		}

		record := ToolkitUsageStat{}
		result := DB.Where("tool_name = ?", toolName).First(&record)
		if result.Error != nil {
			// Create new record
			record = ToolkitUsageStat{
				ToolName:        toolName,
				TotalCalls:      buf.totalCalls,
				SuccessCalls:    buf.successCalls,
				ErrorCalls:      buf.errorCalls,
				TotalDurationMs: buf.durationMs,
				LastCalledAt:    &now,
				LastError:       buf.lastError,
			}
			if buf.totalCalls > 0 {
				record.AvgDurationMs = float64(buf.durationMs) / float64(buf.totalCalls)
			}
			if buf.errorCalls == 0 {
				record.LastSuccessAt = &now
			} else {
				record.ErrorLastTime = &now
			}
			DB.Create(&record)
		} else {
			// Update existing record
			newTotal := record.TotalCalls + buf.totalCalls
			newSuccess := record.SuccessCalls + buf.successCalls
			newErrors := record.ErrorCalls + buf.errorCalls
			newDuration := record.TotalDurationMs + buf.durationMs

			updates := map[string]interface{}{
				"total_calls":       newTotal,
				"success_calls":     newSuccess,
				"error_calls":       newErrors,
				"total_duration_ms": newDuration,
				"last_called_at":    now,
			}
			if newTotal > 0 {
				updates["avg_duration_ms"] = float64(newDuration) / float64(newTotal)
			}
			if buf.successCalls > 0 {
				updates["last_success_at"] = now
			}
			if buf.errorCalls > 0 {
				updates["error_last_time"] = now
				updates["last_error"] = buf.lastError
			}
			DB.Model(&record).Updates(updates)
		}
	}
}

// GetToolkitUsageStats returns usage statistics for all tools.
func GetToolkitUsageStats() (*ToolkitUsageStatsSnapshot, error) {
	var stats []*ToolkitUsageStat
	err := DB.Find(&stats).Error
	if err != nil {
		return nil, err
	}

	snapshot := &ToolkitUsageStatsSnapshot{
		Stats:      stats,
		SnapshotAt: time.Now(),
	}
	for _, s := range stats {
		snapshot.TotalCalls += s.TotalCalls
		snapshot.TotalErrors += s.ErrorCalls
	}
	return snapshot, nil
}

// GetToolkitUsageStatByTool returns usage statistics for a specific tool.
func GetToolkitUsageStatByTool(toolName string) (*ToolkitUsageStat, error) {
	var stat ToolkitUsageStat
	err := DB.Where("tool_name = ?", toolName).First(&stat).Error
	if err != nil {
		return nil, err
	}
	return &stat, nil
}

// ResetToolkitUsageStats resets all usage statistics.
func ResetToolkitUsageStats() error {
	return DB.Exec("DELETE FROM " + ToolkitUsageStat{}.TableName()).Error
}

// ResetToolkitUsageStatByTool resets usage statistics for a specific tool.
func ResetToolkitUsageStatByTool(toolName string) error {
	return DB.Where("tool_name = ?", toolName).Delete(&ToolkitUsageStat{}).Error
}
