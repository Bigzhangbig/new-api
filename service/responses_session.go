package service

import (
	"fmt"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
)

const (
	responsesSessionKeyPrefix = "responses_session:"
	responsesSessionTTL       = 30 * time.Minute
)

// ResponsesSessionData stores the conversation state for a responses API session.
type ResponsesSessionData struct {
	Messages []dto.Message `json:"messages"`
	Model    string        `json:"model"`
}

// SaveResponsesSession stores the conversation messages under the given response ID.
func SaveResponsesSession(responseID string, data *ResponsesSessionData) error {
	if responseID == "" || data == nil {
		return nil
	}
	key := responsesSessionKeyPrefix + responseID
	jsonData, err := common.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to marshal session data: %w", err)
	}
	return common.RedisSet(key, string(jsonData), responsesSessionTTL)
}

// LoadResponsesSession retrieves the conversation messages for the given response ID.
// Returns nil if the session does not exist.
func LoadResponsesSession(responseID string) (*ResponsesSessionData, error) {
	if responseID == "" {
		return nil, nil
	}
	key := responsesSessionKeyPrefix + responseID
	data, err := common.RedisGet(key)
	if err != nil {
		return nil, err
	}
	if data == "" {
		return nil, nil // session expired or not found
	}
	var session ResponsesSessionData
	if err := common.Unmarshal([]byte(data), &session); err != nil {
		return nil, fmt.Errorf("failed to unmarshal session data: %w", err)
	}
	return &session, nil
}
