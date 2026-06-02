package relay

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	appconstant "github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/pkg/responses_metrics"
	claudechannel "github.com/QuantumNous/new-api/relay/channel/claude"
	openaichannel "github.com/QuantumNous/new-api/relay/channel/openai"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relay/strategy"
	"github.com/QuantumNous/new-api/relay/toolkit"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
)

func ResponsesHelper(c *gin.Context, info *relaycommon.RelayInfo) (newAPIError *types.NewAPIError) {
	info.InitChannelMeta(c)

	// Start metrics timer
	startTime := time.Now()
	model := info.OriginModelName
	path := "/v1/responses"
	method := "native"
	streaming := "false"
	if info.IsStream {
		streaming = "true"
	}
	if info.RelayMode == relayconstant.RelayModeResponsesCompact {
		path = "/v1/responses/compact"
	}

	defer func() {
		status := "success"
		if newAPIError != nil {
			status = "error"
		}
		duration := time.Since(startTime).Seconds()
		responses_metrics.RequestDuration.WithLabelValues(model, status, path, method, streaming).Observe(duration)
		responses_metrics.RequestTotal.WithLabelValues(model, status, path, method, streaming).Inc()
	}()

	if info.RelayMode == relayconstant.RelayModeResponsesCompact {
		switch info.ApiType {
		case appconstant.APITypeOpenAI, appconstant.APITypeCodex:
		default:
			return types.NewErrorWithStatusCode(
				fmt.Errorf("unsupported endpoint %q for api type %d", "/v1/responses/compact", info.ApiType),
				types.ErrorCodeInvalidRequest,
				http.StatusBadRequest,
				types.ErrOptionWithSkipRetry(),
			)
		}
	}

	var responsesReq *dto.OpenAIResponsesRequest
	switch req := info.Request.(type) {
	case *dto.OpenAIResponsesRequest:
		responsesReq = req
	case *dto.OpenAIResponsesCompactionRequest:
		responsesReq = &dto.OpenAIResponsesRequest{
			Model:              req.Model,
			Input:              req.Input,
			Instructions:       req.Instructions,
			PreviousResponseID: req.PreviousResponseID,
		}
	default:
		return types.NewErrorWithStatusCode(
			fmt.Errorf("invalid request type, expected dto.OpenAIResponsesRequest or dto.OpenAIResponsesCompactionRequest, got %T", info.Request),
			types.ErrorCodeInvalidRequest,
			http.StatusBadRequest,
			types.ErrOptionWithSkipRetry(),
		)
	}

	request, err := common.DeepCopy(responsesReq)
	if err != nil {
		return types.NewError(fmt.Errorf("failed to copy request to GeneralOpenAIRequest: %w", err), types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
	}

	err = helper.ModelMappedHelper(c, info, request)
	if err != nil {
		return types.NewError(err, types.ErrorCodeChannelModelMappedError, types.ErrOptionWithSkipRetry())
	}

	// 检查是否需要转发到 chat completions 接口
	if service.ShouldResponsesUseChatCompletionsGlobal(info.ChannelId, info.ChannelType, info.OriginModelName) {
		return responsesViaChat(c, info, request)
	}

	// 检查上游是否支持 Anthropic server tools（web_search, code_execution 等）
	// 如果支持，将内置工具转换为 Anthropic server tool 格式，由上游原生执行
	if strategy.ChannelSupportsAnthropicServerTools(info.ChannelType) {
		toolsMap := request.GetToolsMap()
		if claudechannel.HasAnthropicServerTools(toolsMap) {
			logger.LogDebug(c, "channel supports Anthropic server tools, routing via claude passthrough")
			return responsesViaClaude(c, info, request)
		}
	}

	adaptor := GetAdaptor(info.ApiType)
	if adaptor == nil {
		return types.NewError(fmt.Errorf("invalid api type: %d", info.ApiType), types.ErrorCodeInvalidApiType, types.ErrOptionWithSkipRetry())
	}
	adaptor.Init(info)
	var requestBody io.Reader
	if model_setting.GetGlobalSettings().PassThroughRequestEnabled || info.ChannelSetting.PassThroughBodyEnabled {
		storage, err := common.GetBodyStorage(c)
		if err != nil {
			return types.NewError(err, types.ErrorCodeReadRequestBodyFailed, types.ErrOptionWithSkipRetry())
		}
		requestBody = common.ReaderOnly(storage)
	} else {
		convertedRequest, err := adaptor.ConvertOpenAIResponsesRequest(c, info, *request)
		if err != nil {
			return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}
		relaycommon.AppendRequestConversionFromRequest(info, convertedRequest)
		jsonData, err := common.Marshal(convertedRequest)
		if err != nil {
			return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}

		// remove disabled fields for OpenAI Responses API
		jsonData, err = relaycommon.RemoveDisabledFields(jsonData, info.ChannelOtherSettings, info.ChannelSetting.PassThroughBodyEnabled)
		if err != nil {
			return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}

		// apply param override
		if len(info.ParamOverride) > 0 {
			jsonData, err = relaycommon.ApplyParamOverrideWithRelayInfo(jsonData, info)
			if err != nil {
				return newAPIErrorFromParamOverride(err)
			}
		}

		logger.LogDebug(c, "requestBody: %s", jsonData)
		body, size, closer, err := relaycommon.NewOutboundJSONBody(jsonData)
		if err != nil {
			return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}
		defer closer.Close()
		jsonData = nil
		info.UpstreamRequestBodySize = size
		requestBody = body
	}

	var httpResp *http.Response
	resp, err := adaptor.DoRequest(c, info, requestBody)
	if err != nil {
		return types.NewOpenAIError(err, types.ErrorCodeDoRequestFailed, http.StatusInternalServerError)
	}

	statusCodeMappingStr := c.GetString("status_code_mapping")

	if resp != nil {
		httpResp = resp.(*http.Response)

		if httpResp.StatusCode != http.StatusOK {
			newAPIError = service.RelayErrorHandler(c.Request.Context(), httpResp, false)
			// reset status code 重置状态码
			service.ResetStatusCode(newAPIError, statusCodeMappingStr)
			return newAPIError
		}
	}

	usage, newAPIError := adaptor.DoResponse(c, httpResp, info)
	if newAPIError != nil {
		// reset status code 重置状态码
		service.ResetStatusCode(newAPIError, statusCodeMappingStr)
		return newAPIError
	}

	usageDto := usage.(*dto.Usage)
	if info.RelayMode == relayconstant.RelayModeResponsesCompact {
		originModelName := info.OriginModelName
		originPriceData := info.PriceData

		_, err := helper.ModelPriceHelper(c, info, info.GetEstimatePromptTokens(), &types.TokenCountMeta{})
		if err != nil {
			info.OriginModelName = originModelName
			info.PriceData = originPriceData
			return types.NewError(err, types.ErrorCodeModelPriceError, types.ErrOptionWithSkipRetry(), types.ErrOptionWithStatusCode(http.StatusBadRequest))
		}
		service.PostTextConsumeQuota(c, info, usageDto, nil)

		info.OriginModelName = originModelName
		info.PriceData = originPriceData
		return nil
	}

	if strings.HasPrefix(info.OriginModelName, "gpt-4o-audio") {
		service.PostAudioConsumeQuota(c, info, usageDto, "")
	} else {
		service.PostTextConsumeQuota(c, info, usageDto, nil)
	}
	return nil
}

func responsesViaChat(c *gin.Context, info *relaycommon.RelayInfo, responsesReq *dto.OpenAIResponsesRequest) (newAPIError *types.NewAPIError) {
	// Start metrics timer
	startTime := time.Now()
	model := info.OriginModelName
	path := "/v1/responses"
	method := "via_chat"
	streaming := "false"
	if info.IsStream {
		streaming = "true"
	}

	defer func() {
		status := "success"
		if newAPIError != nil {
			status = "error"
		}
		duration := time.Since(startTime).Seconds()
		responses_metrics.RequestDuration.WithLabelValues(model, status, path, method, streaming).Observe(duration)
		responses_metrics.RequestTotal.WithLabelValues(model, status, path, method, streaming).Inc()
	}()

	// 1. Load previous session if previous_response_id is set
	var previousMessages []dto.Message
	if responsesReq.PreviousResponseID != "" {
		session, err := service.LoadResponsesSession(responsesReq.PreviousResponseID)
		if err != nil {
			responses_metrics.SessionLoadTotal.WithLabelValues(model, "error").Inc()
			return types.NewErrorWithStatusCode(
				fmt.Errorf("failed to load previous response session: %w", err),
				types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry(),
			)
		}
		if session == nil {
			responses_metrics.SessionLoadTotal.WithLabelValues(model, "error").Inc()
			return types.NewErrorWithStatusCode(
				fmt.Errorf("previous response %q not found or expired", responsesReq.PreviousResponseID),
				types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry(),
			)
		}
		previousMessages = session.Messages
		responses_metrics.SessionLoadTotal.WithLabelValues(model, "success").Inc()
	}

	// 2. 转换请求
	convTimer := responses_metrics.NewConversionTimer(model, path, method)
	chatReq, err := service.ResponsesRequestToChatCompletionsRequest(responsesReq, previousMessages)
	if err != nil {
		convTimer.Stop(false, "invalid_request")
		return types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	convTimer.Stop(true, "")

	// Track custom proxy tool names so response conversion can unwrap them.
	if len(responsesReq.Tools) > 0 {
		if proxyNames := extractCustomProxyToolNames(responsesReq.Tools); len(proxyNames) > 0 {
			c.Set("custom_proxy_tool_names", proxyNames)
		}
	}

	// 3. 处理 system prompt
	applySystemPromptIfNeeded(c, info, chatReq)

	// 3. 记录转换
	info.AppendRequestConversion(types.RelayFormatOpenAI)

	// 4. 保存并修改 relay mode
	savedRelayMode := info.RelayMode
	savedRequestURLPath := info.RequestURLPath
	defer func() {
		info.RelayMode = savedRelayMode
		info.RequestURLPath = savedRequestURLPath
	}()
	info.RelayMode = relayconstant.RelayModeChatCompletions
	info.RequestURLPath = "/v1/chat/completions"

	// 5. 获取 adaptor
	adaptor := GetAdaptor(info.ApiType)
	if adaptor == nil {
		return types.NewError(fmt.Errorf("invalid api type: %d", info.ApiType), types.ErrorCodeInvalidApiType, types.ErrOptionWithSkipRetry())
	}
	adaptor.Init(info)

	// 6. Agentic tool execution loop
	toolkitCfg := toolkit.GetToolkitConfig()
	maxIterations := toolkitCfg.MaxToolLoopIterations
	if maxIterations <= 0 {
		maxIterations = 10
	}
	loopTimeout := toolkitCfg.MaxToolLoopTimeout
	if loopTimeout <= 0 {
		loopTimeout = 300
	}
	statusCodeMappingStr := c.GetString("status_code_mapping")
	var usage *dto.Usage
	var lastChatResp *dto.OpenAITextResponse

	// Create a timeout context for the entire agentic loop
	baseCtx := c.Request.Context()
	loopCtx, loopCancel := context.WithTimeout(baseCtx, time.Duration(loopTimeout)*time.Second)
	defer loopCancel()
	ctx := loopCtx

	totalIterations := 0
	responseWritten := false
	for iteration := 0; iteration < maxIterations; iteration++ {
		// Check if the overall loop timeout has been exceeded
		if err := loopCtx.Err(); err != nil {
			logger.LogDebug(c, "agentic loop timeout exceeded after %d iterations: %v", iteration, err)
			return types.NewErrorWithStatusCode(
				fmt.Errorf("agentic tool loop timed out after %s", time.Duration(loopTimeout)*time.Second),
				types.ErrorCodeChannelResponseTimeExceeded,
				http.StatusGatewayTimeout,
				types.ErrOptionWithSkipRetry(),
			)
		}

		totalIterations = iteration + 1

		// Convert and send request
		convertedRequest, err := adaptor.ConvertOpenAIRequest(c, info, chatReq)
		if err != nil {
			return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}
		relaycommon.AppendRequestConversionFromRequest(info, convertedRequest)

		jsonData, err := common.Marshal(convertedRequest)
		if err != nil {
			return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}
		jsonData, err = relaycommon.RemoveDisabledFields(jsonData, info.ChannelOtherSettings, info.ChannelSetting.PassThroughBodyEnabled)
		if err != nil {
			return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}
		if len(info.ParamOverride) > 0 {
			jsonData, err = relaycommon.ApplyParamOverrideWithRelayInfo(jsonData, info)
			if err != nil {
				return newAPIErrorFromParamOverride(err)
			}
		}

		body, size, closer, err := relaycommon.NewOutboundJSONBody(jsonData)
		if err != nil {
			return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}
		info.UpstreamRequestBodySize = size

		// Send request
		resp, err := adaptor.DoRequest(c, info, body)
		closer.Close()
		if err != nil {
			return types.NewOpenAIError(err, types.ErrorCodeDoRequestFailed, http.StatusInternalServerError)
		}
		if resp == nil {
			return types.NewOpenAIError(nil, types.ErrorCodeBadResponse, http.StatusInternalServerError)
		}

		httpResp := resp.(*http.Response)
		info.IsStream = info.IsStream || strings.HasPrefix(httpResp.Header.Get("Content-Type"), "text/event-stream")

		if httpResp.StatusCode != http.StatusOK {
			newApiErr := service.RelayErrorHandler(c.Request.Context(), httpResp, false)
			service.ResetStatusCode(newApiErr, statusCodeMappingStr)
			return newApiErr
		}

		// Streaming: tool calls are sent to client as function_call items.
		// Client is responsible for executing them (matching OpenAI behavior).
		// Agentic loop only works for non-streaming requests.
		if info.IsStream {
			streamUsage, newApiErr := openaichannel.ChatToResponsesStreamHandler(c, info, httpResp)
			if newApiErr != nil {
				service.ResetStatusCode(newApiErr, statusCodeMappingStr)
				return newApiErr
			}
			usage = streamUsage
			responseWritten = true
			break
		}

		// Non-stream: read full response and check for tool calls
		respBody, err := io.ReadAll(httpResp.Body)
		httpResp.Body.Close()
		if err != nil {
			return types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
		}

		var chatResp dto.OpenAITextResponse
		if err := common.Unmarshal(respBody, &chatResp); err != nil {
			return types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
		}

		if oaiError := chatResp.GetOpenAIError(); oaiError != nil && oaiError.Type != "" {
			return types.WithOpenAIError(*oaiError, httpResp.StatusCode)
		}

		// Check for built-in tool calls
		builtinToolCalls := extractBuiltinToolCalls(&chatResp)
		if len(builtinToolCalls) == 0 {
			// No built-in tools to execute, convert and return
			lastChatResp = &chatResp
			usage = convertAndWriteResponse(c, info, &chatResp)
			responseWritten = true
			break
		}

		// Execute built-in tools and add results to messages
		logger.LogDebug(c, "executing %d built-in tool calls (iteration %d)", len(builtinToolCalls), iteration+1)
		chatReq.Messages = appendToolResultsToMessages(ctx, chatReq.Messages, &chatResp, builtinToolCalls)
		lastChatResp = &chatResp
		usage = &chatResp.Usage
	}

	// Record iteration count
	responses_metrics.IterationCount.WithLabelValues(model).Observe(float64(totalIterations))

	// If loop exhausted max iterations with builtin tool calls still pending,
	// convert the last response as-is (without executing remaining tools).
	if !responseWritten && lastChatResp != nil && !info.IsStream {
		usage = convertAndWriteResponse(c, info, lastChatResp)
	}

	// 7. Save session
	responseID := helper.GetResponseID(c)
	if responseID != "" && usage != nil {
		sessionMessages := buildSessionMessages(previousMessages, chatReq.Messages, lastChatResp)
		if err := service.SaveResponsesSessionWithUser(responseID, &service.ResponsesSessionData{
			Messages: sessionMessages,
			Model:    info.OriginModelName,
		}, info.UserId); err != nil {
			responses_metrics.SessionSaveTotal.WithLabelValues(model, "error").Inc()
		} else {
			responses_metrics.SessionSaveTotal.WithLabelValues(model, "success").Inc()
		}
	}

	// 8. 计费
	service.PostTextConsumeQuota(c, info, usage, nil)
	return nil
}

// extractBuiltinToolCalls extracts tool calls with _builtin_ prefix from the response.
func extractBuiltinToolCalls(resp *dto.OpenAITextResponse) []dto.ToolCallResponse {
	var builtinCalls []dto.ToolCallResponse
	for _, choice := range resp.Choices {
		if len(choice.Message.ToolCalls) == 0 {
			continue
		}
		var toolCalls []dto.ToolCallResponse
		if err := common.Unmarshal(choice.Message.ToolCalls, &toolCalls); err != nil {
			continue
		}
		for _, tc := range toolCalls {
			if toolkit.IsBuiltinTool(tc.Function.Name) {
				builtinCalls = append(builtinCalls, tc)
			}
		}
	}
	return builtinCalls
}

// appendToolResultsToMessages executes built-in tools and appends results as tool messages.
func appendToolResultsToMessages(ctx context.Context, messages []dto.Message, resp *dto.OpenAITextResponse, toolCalls []dto.ToolCallResponse) []dto.Message {
	// First, add the assistant message with tool calls
	for _, choice := range resp.Choices {
		if len(choice.Message.ToolCalls) > 0 {
			assistantMsg := dto.Message{
				Role:    "assistant",
				Content: choice.Message.StringContent(),
			}
			assistantMsg.ToolCalls = choice.Message.ToolCalls
			messages = append(messages, assistantMsg)
			break
		}
	}

	// Execute each tool and add result messages
	for _, tc := range toolCalls {
		var args []byte
		if tc.Function.Arguments != "" {
			args = []byte(tc.Function.Arguments)
		}

		toolStart := time.Now()
		result := toolkit.ExecuteTool(ctx, tc.Function.Name, args, tc.ID)
		toolDuration := time.Since(toolStart).Seconds()

		// Record tool execution metrics - check for errors in output
		status := "success"
		if strings.Contains(result.Output, `"error"`) {
			status = "error"
		}
		responses_metrics.ToolExecutionTotal.WithLabelValues("", tc.Function.Name, status).Inc()
		responses_metrics.ToolExecutionDuration.WithLabelValues("", tc.Function.Name).Observe(toolDuration)

		messages = append(messages, dto.Message{
			Role:       "tool",
			ToolCallId: result.CallID,
			Content:    result.Output,
		})
	}

	return messages
}

// convertAndWriteResponse converts chat response to Responses format and writes to client.
func convertAndWriteResponse(c *gin.Context, info *relaycommon.RelayInfo, chatResp *dto.OpenAITextResponse) *dto.Usage {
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
	relaycommon.NormalizeUsage(usage)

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
		return usage
	}

	service.IOCopyBytesGracefully(c, nil, responseBody)
	return usage
}

// buildSessionMessages constructs the message list for session persistence.
// It includes previous messages, the current conversation (skipping system messages
// that were injected from instructions), and the final assistant response with
// its actual content and tool calls.
func buildSessionMessages(previousMessages []dto.Message, chatMessages []dto.Message, lastResp *dto.OpenAITextResponse) []dto.Message {
	sessionMessages := make([]dto.Message, 0, len(previousMessages)+len(chatMessages)+1)
	sessionMessages = append(sessionMessages, previousMessages...)

	// Skip system messages from chatReq since instructions are separate in Responses API
	inputStart := 0
	if len(chatMessages) > 0 && chatMessages[0].Role == "system" {
		inputStart = 1
	}
	sessionMessages = append(sessionMessages, chatMessages[inputStart:]...)

	// Add the final assistant response with actual content and tool calls
	if lastResp != nil && len(lastResp.Choices) > 0 {
		choice := lastResp.Choices[0]
		assistantMsg := dto.Message{
			Role:    "assistant",
			Content: choice.Message.StringContent(),
		}
		if len(choice.Message.ToolCalls) > 0 {
			assistantMsg.ToolCalls = choice.Message.ToolCalls
			if choice.Message.StringContent() == "" {
				assistantMsg.Content = ""
			}
		}
		sessionMessages = append(sessionMessages, assistantMsg)
	} else {
		// Fallback: minimal assistant placeholder
		sessionMessages = append(sessionMessages, dto.Message{
			Role:    "assistant",
			Content: "",
		})
	}

	return sessionMessages
}

// extractCustomProxyToolNames returns the set of tool names from the request
// that should be treated as custom/freeform proxy tools. These are tools with
// types not recognized by the standard conversion (i.e. not function, mcp,
// namespace, web_search, shell, file_search, code_interpreter).
func extractCustomProxyToolNames(tools json.RawMessage) map[string]bool {
	var toolMaps []map[string]any
	if err := common.Unmarshal(tools, &toolMaps); err != nil {
		return nil
	}
	knownTypes := map[string]bool{
		"function": true, "mcp": true, "namespace": true,
		"web_search_preview": true, "web_search": true,
		"local_shell": true, "shell": true,
		"file_search": true, "code_interpreter": true,
	}
	result := make(map[string]bool)
	for _, tool := range toolMaps {
		t, _ := tool["type"].(string)
		if knownTypes[t] {
			continue
		}
		name, _ := tool["name"].(string)
		if name != "" {
			result[name] = true
		}
	}
	return result
}
