package openai

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
)

// ChatToResponsesHandler converts a non-streaming chat completions response
// from upstream into the OpenAI Responses API format.
func ChatToResponsesHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(nil, types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}

	defer service.CloseResponseBodyGracefully(resp)

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}

	var chatResp dto.OpenAITextResponse
	if err := common.Unmarshal(body, &chatResp); err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	if oaiError := chatResp.GetOpenAIError(); oaiError != nil && oaiError.Type != "" {
		return nil, types.WithOpenAIError(*oaiError, resp.StatusCode)
	}

	createdAt := toInt(chatResp.Created)

	output := make([]dto.ResponsesOutput, 0, len(chatResp.Choices))
	for _, choice := range chatResp.Choices {
		msg := choice.Message

		// Text content -> message output
		content := msg.StringContent()
		if content != "" {
			output = append(output, dto.ResponsesOutput{
				Type: "message",
				ID:   chatResp.Id,
				Role: "assistant",
				Content: []dto.ResponsesOutputContent{
					{
						Type: "output_text",
						Text: content,
					},
				},
			})
		}

		// Tool calls -> function_call outputs
		if len(msg.ToolCalls) > 0 {
			var toolCalls []dto.ToolCallResponse
			if err := common.Unmarshal(msg.ToolCalls, &toolCalls); err == nil {
				for _, tc := range toolCalls {
					callId := tc.ID
					if callId == "" {
						callId = tc.Function.Name
					}
					var args json.RawMessage
					if tc.Function.Arguments != "" {
						args = json.RawMessage(tc.Function.Arguments)
					}
					output = append(output, dto.ResponsesOutput{
						Type:      "function_call",
						ID:        tc.ID,
						CallId:    callId,
						Name:      tc.Function.Name,
						Arguments: args,
					})
				}
			}
		}
	}

	usage := &dto.Usage{
		PromptTokens:          chatResp.Usage.PromptTokens,
		InputTokens:           chatResp.Usage.InputTokens,
		CompletionTokens:      chatResp.Usage.CompletionTokens,
		OutputTokens:          chatResp.Usage.OutputTokens,
		TotalTokens:           chatResp.Usage.TotalTokens,
		PromptTokensDetails:   chatResp.Usage.PromptTokensDetails,
		InputTokensDetails:    chatResp.Usage.InputTokensDetails,
		CompletionTokenDetails: chatResp.Usage.CompletionTokenDetails,
	}
	if usage.InputTokens == 0 {
		usage.InputTokens = usage.PromptTokens
	}
	if usage.PromptTokens == 0 {
		usage.PromptTokens = usage.InputTokens
	}
	if usage.OutputTokens == 0 {
		usage.OutputTokens = usage.CompletionTokens
	}
	if usage.CompletionTokens == 0 {
		usage.CompletionTokens = usage.OutputTokens
	}
	if usage.TotalTokens == 0 {
		usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
	}

	responsesResp := dto.OpenAIResponsesResponse{
		ID:        chatResp.Id,
		Object:    "response",
		CreatedAt: createdAt,
		Model:     chatResp.Model,
		Output:    output,
		Usage:     usage,
	}

	responseBody, err := common.Marshal(responsesResp)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeJsonMarshalFailed, http.StatusInternalServerError)
	}

	service.IOCopyBytesGracefully(c, resp, responseBody)
	return usage, nil
}

// toInt converts an any-typed JSON number to int.
func toInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	default:
		return 0
	}
}
