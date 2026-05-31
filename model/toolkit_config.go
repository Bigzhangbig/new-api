package model

import "time"

// ToolkitConfigRecord stores per-tool configuration in database.
// Global settings (max_tool_loop_iterations, etc.) remain in the options table
// via the existing config.GlobalConfig system. This model handles per-tool
// enable/disable and tool-specific configuration overrides.
type ToolkitConfigRecord struct {
	ID        int64     `gorm:"primaryKey;autoIncrement"`
	ToolName  string    `gorm:"type:varchar(64);uniqueIndex;not null"`
	Enabled   bool      `gorm:"not null;default:true"`
	Config    string    `gorm:"type:text;not null;default:'{}'"` // JSON-encoded tool-specific config
	CreatedAt time.Time `gorm:"autoCreateTime"`
	UpdatedAt time.Time `gorm:"autoUpdateTime"`
}

func (ToolkitConfigRecord) TableName() string {
	return "toolkit_configs"
}

// CreateToolkitConfig creates a new toolkit config record.
func CreateToolkitConfig(record *ToolkitConfigRecord) error {
	return DB.Create(record).Error
}

// GetToolkitConfigByToolName retrieves a toolkit config record by tool name.
func GetToolkitConfigByToolName(toolName string) (*ToolkitConfigRecord, error) {
	var record ToolkitConfigRecord
	err := DB.Where("tool_name = ?", toolName).First(&record).Error
	if err != nil {
		return nil, err
	}
	return &record, nil
}

// GetAllToolkitConfigs retrieves all toolkit config records.
func GetAllToolkitConfigs() ([]*ToolkitConfigRecord, error) {
	var records []*ToolkitConfigRecord
	err := DB.Find(&records).Error
	return records, err
}

// UpdateToolkitConfig updates a toolkit config record.
func UpdateToolkitConfig(record *ToolkitConfigRecord) error {
	return DB.Save(record).Error
}

// UpsertToolkitConfig creates or updates a toolkit config record.
func UpsertToolkitConfig(toolName string, enabled bool, configJSON string) error {
	record := ToolkitConfigRecord{}
	result := DB.Where("tool_name = ?", toolName).First(&record)
	if result.Error != nil {
		// Not found, create new
		record = ToolkitConfigRecord{
			ToolName: toolName,
			Enabled:  enabled,
			Config:   configJSON,
		}
		return DB.Create(&record).Error
	}
	record.Enabled = enabled
	record.Config = configJSON
	return DB.Save(&record).Error
}

// DeleteToolkitConfig deletes a toolkit config record by tool name.
func DeleteToolkitConfig(toolName string) error {
	return DB.Where("tool_name = ?", toolName).Delete(&ToolkitConfigRecord{}).Error
}

// IsToolkitToolEnabled checks if a specific tool is enabled in the database.
// Returns the configured state, or true if no record exists (default enabled).
func IsToolkitToolEnabled(toolName string) bool {
	var record ToolkitConfigRecord
	err := DB.Where("tool_name = ?", toolName).First(&record).Error
	if err != nil {
		return true // default: enabled
	}
	return record.Enabled
}
