package service

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/model"
)

// ResponsesMonitor provides monitoring and metrics for responses sessions.
type ResponsesMonitor struct {
	mu              sync.RWMutex
	startTime       time.Time
	requestCount    int64
	errorCount      int64
	activeStreams   int
	totalTokensUsed int64
}

var globalMonitor = &ResponsesMonitor{
	startTime: time.Now(),
}

// GetGlobalMonitor returns the global responses monitor instance.
func GetGlobalMonitor() *ResponsesMonitor {
	return globalMonitor
}

// IncrementRequestCount atomically increments the request counter.
func (m *ResponsesMonitor) IncrementRequestCount() {
	m.mu.Lock()
	m.requestCount++
	m.mu.Unlock()
}

// IncrementErrorCount atomically increments the error counter.
func (m *ResponsesMonitor) IncrementErrorCount() {
	m.mu.Lock()
	m.errorCount++
	m.mu.Unlock()
}

// SetActiveStreams sets the number of active streams.
func (m *ResponsesMonitor) SetActiveStreams(count int) {
	m.mu.Lock()
	m.activeStreams = count
	m.mu.Unlock()
}

// AddTokensUsed adds to the total tokens used counter.
func (m *ResponsesMonitor) AddTokensUsed(tokens int64) {
	m.mu.Lock()
	m.totalTokensUsed += tokens
	m.mu.Unlock()
}

// GetMetrics returns current monitoring metrics.
func (m *ResponsesMonitor) GetMetrics() map[string]interface{} {
	m.mu.RLock()
	defer m.mu.RUnlock()

	uptime := time.Since(m.startTime)
	var requestsPerSecond float64
	if uptime.Seconds() > 0 {
		requestsPerSecond = float64(m.requestCount) / uptime.Seconds()
	}

	return map[string]interface{}{
		"uptime_seconds":     uptime.Seconds(),
		"request_count":      m.requestCount,
		"error_count":        m.errorCount,
		"active_streams":     m.activeStreams,
		"total_tokens_used":  m.totalTokensUsed,
		"requests_per_second": fmt.Sprintf("%.2f", requestsPerSecond),
	}
}

// GetResponsesSessionOverview provides a comprehensive overview of sessions.
func GetResponsesSessionOverview() (map[string]interface{}, error) {
	overview := make(map[string]interface{})

	// Get database stats
	stats, err := model.GetResponsesSessionStats()
	if err != nil {
		return nil, fmt.Errorf("failed to get session stats: %w", err)
	}

	overview["database_stats"] = stats

	// Get model breakdown
	modelStats, err := model.GetResponsesSessionStatsByModel()
	if err != nil {
		return nil, fmt.Errorf("failed to get model stats: %w", err)
	}

	overview["model_breakdown"] = modelStats

	// Get monitor metrics
	overview["runtime_metrics"] = globalMonitor.GetMetrics()

	// Add timestamp
	overview["generated_at"] = time.Now()

	return overview, nil
}

// SessionHealthStatus represents the health status of the session system.
type SessionHealthStatus struct {
	Status      string                 `json:"status"`
	Components  map[string]string      `json:"components"`
	Metrics     map[string]interface{} `json:"metrics"`
	Timestamp   time.Time              `json:"timestamp"`
}

// CheckSessionHealth performs a comprehensive health check.
func CheckSessionHealth() *SessionHealthStatus {
	status := &SessionHealthStatus{
		Status:    "healthy",
		Components: make(map[string]string),
		Metrics:    make(map[string]interface{}),
		Timestamp: time.Now(),
	}

	// Check database connectivity
	stats, err := model.GetResponsesSessionStats()
	if err != nil {
		status.Status = "degraded"
		status.Components["database"] = "error: " + err.Error()
	} else {
		status.Components["database"] = "healthy"
		status.Metrics["total_sessions"] = stats.TotalSessions
		status.Metrics["active_sessions"] = stats.ActiveSessions

		// Check for high expired ratio
		if stats.TotalSessions > 0 {
			expiredRatio := float64(stats.ExpiredSessions) / float64(stats.TotalSessions)
			if expiredRatio > 0.8 {
				status.Status = "warning"
				status.Components["expired_ratio"] = fmt.Sprintf("high: %.2f", expiredRatio)
			}
		}
	}

	// Add runtime metrics
	status.Metrics["runtime"] = globalMonitor.GetMetrics()

	return status
}

// GetSessionTrend returns session creation trends over time.
func GetSessionTrend(hours int) ([]TimeSeriesPoint, error) {
	// This would typically query database for time-bucketed counts
	// For now, return a placeholder implementation
	points := make([]TimeSeriesPoint, 0, hours)

	now := time.Now()
	for i := hours - 1; i >= 0; i-- {
		start := now.Add(-time.Duration(i+1) * time.Hour)
		end := now.Add(-time.Duration(i) * time.Hour)

		// Query sessions in this time bucket
		sessions, err := model.ExportSessionsForBackup(start, end)
		if err != nil {
			return nil, err
		}

		points = append(points, TimeSeriesPoint{
			Timestamp: end,
			Value:     int64(len(sessions)),
			Label:     fmt.Sprintf("%d hours ago", i),
		})
	}

	return points, nil
}

// TimeSeriesPoint represents a single point in a time series.
type TimeSeriesPoint struct {
	Timestamp time.Time `json:"timestamp"`
	Value     int64     `json:"value"`
	Label     string    `json:"label"`
}

// GetTopModels returns the top models by session count.
func GetTopModels(limit int) ([]model.ModelSessionStat, error) {
	stats, err := model.GetResponsesSessionStatsByModel()
	if err != nil {
		return nil, err
	}

	// Sort by count descending
	sort.Slice(stats, func(i, j int) bool {
		return stats[i].Count > stats[j].Count
	})

	// Limit results
	if limit > 0 && len(stats) > limit {
		stats = stats[:limit]
	}

	return stats, nil
}

// CleanupReport represents a report from a cleanup operation.
type CleanupReport struct {
	Timestamp       time.Time `json:"timestamp"`
	ExpiredCleaned  int64     `json:"expired_cleaned"`
	OldArchived     int64     `json:"old_archived"`
	TotalProcessed  int64     `json:"total_processed"`
	Duration        string    `json:"duration"`
}

// RunCleanupAndReport performs cleanup and generates a report.
func RunCleanupAndReport(archiveAfter time.Duration) (*CleanupReport, error) {
	start := time.Now()

	cleaned, archived, err := CleanupAndArchive(archiveAfter)
	if err != nil {
		return nil, err
	}

	report := &CleanupReport{
		Timestamp:      start,
		ExpiredCleaned: cleaned,
		OldArchived:    archived,
		TotalProcessed: cleaned + archived,
		Duration:       time.Since(start).String(),
	}

	return report, nil
}
