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

	createdAt := relaycommon.ToInt(chatResp.Created)

	var proxyNames map[string]bool
	if v, ok := c.Get("custom_proxy_tool_names"); ok {
		proxyNames, _ = v.(map[string]bool)
	}
	output := relaycommon.ConvertChatChoicesToOutputs(chatResp.Choices, chatResp.Id, proxyNames)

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
		Status:    json.RawMessage(`"completed"`),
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
