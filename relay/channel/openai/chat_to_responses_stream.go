package openai

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
)

// ChatToResponsesStreamHandler converts an upstream chat completions SSE stream
// into an OpenAI Responses API SSE stream format.
//
// It reads the upstream response as a stream of ChatCompletionsStreamResponse chunks
// and emits Responses API stream events (response.output_item.added,
// response.output_text.delta, response.reasoning_summary_text.delta,
// response.function_call_arguments.delta, response.output_item.done,
// response.completed, etc.).
func ChatToResponsesStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}

	defer service.CloseResponseBodyGracefully(resp)

	responseId := helper.GetResponseID(c)
	stateMachine := NewReasoningStateMachine(responseId)
	stateMachine.SetModel(info.UpstreamModelName)

	// Get custom proxy tool names from context (set by responsesViaChat)
	var customProxyNames map[string]bool
	if v, ok := c.Get("custom_proxy_tool_names"); ok {
		customProxyNames, _ = v.(map[string]bool)
	}

	var (
		usage             = &dto.Usage{}
		outputTextBuilder strings.Builder
		usageTextBuilder  strings.Builder
		streamErr         *types.NewAPIError
		finishReason      string
		// Tool call tracking
		toolCallIDs []string
		toolCallIDSet       map[string]bool
		toolCallName        map[string]string
		toolCallArgs        map[string]string
		toolCallStarted     map[string]bool
	)

	toolCallIDSet = make(map[string]bool)
	toolCallName = make(map[string]string)
	toolCallArgs = make(map[string]string)
	toolCallStarted = make(map[string]bool)

	// writeSSEEvent writes a ResponsesStreamEvent as an SSE frame to the client.
	writeSSEEvent := func(event ResponsesStreamEvent) bool {
		if streamErr != nil {
			return false
		}
		jsonData, err := common.Marshal(event.Data)
		if err != nil {
			streamErr = types.NewOpenAIError(err, types.ErrorCodeJsonMarshalFailed, http.StatusInternalServerError)
			return false
		}
		c.Render(-1, common.CustomEvent{Data: fmt.Sprintf("event: %s\n", event.Event)})
		c.Render(-1, common.CustomEvent{Data: fmt.Sprintf("data: %s", string(jsonData))})
		_ = helper.FlushWriter(c)
		return true
	}

	// Emit response.created event at the start of the stream
	createdAt := time.Now().Unix()
	createdEvent := ResponsesStreamEvent{
		Event: "response.created",
		Data: map[string]any{
			"type": "response.created",
			"response": map[string]any{
				"id":         responseId,
				"object":     "response",
				"created_at": createdAt,
				"model":      info.UpstreamModelName,
				"output":     []any{},
				"status":     "in_progress",
				"usage": map[string]any{
					"input_tokens":  0,
					"output_tokens": 0,
					"total_tokens":  0,
				},
			},
		},
	}
	if !writeSSEEvent(createdEvent) {
		return nil, streamErr
	}

	// Emit response.in_progress event
	inProgressEvent := ResponsesStreamEvent{
		Event: "response.in_progress",
		Data: map[string]any{
			"type": "response.in_progress",
			"response": map[string]any{
				"id":         responseId,
				"object":     "response",
				"created_at": createdAt,
				"model":      info.UpstreamModelName,
				"output":     []any{},
				"status":     "in_progress",
				"usage": map[string]any{
					"input_tokens":  0,
					"output_tokens": 0,
					"total_tokens":  0,
				},
			},
		},
	}
	if !writeSSEEvent(inProgressEvent) {
		return nil, streamErr
	}

	// emitEvents writes multiple SSE events in order, stopping on error.
	emitEvents := func(events []ResponsesStreamEvent) bool {
		for _, event := range events {
			if !writeSSEEvent(event) {
				return false
			}
		}
		return true
	}

	// handleToolCalls processes tool calls from a stream chunk, emitting
	// response.output_item.added and response.function_call_arguments.delta events.
	handleToolCalls := func(toolCalls []dto.ToolCallResponse) bool {
		for _, tc := range toolCalls {
			callID := tc.ID
			if callID == "" {
				// If no ID is provided, try to use the index to match an existing call
				if tc.Index != nil && *tc.Index < len(toolCallIDs) {
					callID = toolCallIDs[*tc.Index]
				}
				if callID == "" {
					continue
				}
			}

			// Track new tool call
			if !toolCallIDSet[callID] {
				toolCallIDSet[callID] = true
				toolCallIDs = append(toolCallIDs, callID)
				toolCallArgs[callID] = ""
				toolCallStarted[callID] = false
			}

			if tc.Function.Name != "" {
				toolCallName[callID] = tc.Function.Name
			}

			// Emit response.output_item.added if this is the first time we see this tool call
			isProxy := customProxyNames != nil && customProxyNames[toolCallName[callID]]
			if !toolCallStarted[callID] {
				toolCallStarted[callID] = true
				idx := indexOf(toolCallIDs, callID)
				if idx < 0 {
					continue
				}
				itemOutputIndex := stateMachine.GetOutputIndex() + idx
				itemType := "function_call"
				itemExtra := map[string]any{
					"id":        callID,
					"type":      itemType,
					"call_id":   callID,
					"name":      toolCallName[callID],
					"arguments": "",
					"status":    "in_progress",
				}
				if isProxy {
					itemType = "custom_tool_call"
					itemExtra = map[string]any{
						"id":      callID,
						"type":    itemType,
						"call_id": callID,
						"name":    toolCallName[callID],
						"input":   "",
						"status":  "in_progress",
					}
				}
				addedEvent := ResponsesStreamEvent{
					Event: "response.output_item.added",
					Data: map[string]any{
						"type":         "response.output_item.added",
						"output_index": itemOutputIndex,
						"item":         itemExtra,
					},
				}
				if !writeSSEEvent(addedEvent) {
					return false
				}
			}

			// Update name if provided
			if tc.Function.Name != "" {
				toolCallName[callID] = tc.Function.Name
			}

			// Emit delta event for new arguments
			argsDelta := tc.Function.Arguments
			if argsDelta != "" {
				toolCallArgs[callID] += argsDelta
				idx := indexOf(toolCallIDs, callID)
				if idx < 0 {
					continue
				}
				itemOutputIndex := stateMachine.GetOutputIndex() + idx
				var deltaEvent ResponsesStreamEvent
				if isProxy {
					// Pass raw JSON delta fragments as-is; the done event
					// will extract the final input from accumulated arguments.
					deltaEvent = ResponsesStreamEvent{
						Event: "response.custom_tool_call_input.delta",
						Data: map[string]any{
							"type":         "response.custom_tool_call_input.delta",
							"item_id":      callID,
							"call_id":      callID,
							"output_index": itemOutputIndex,
							"delta":        argsDelta,
						},
					}
				} else {
					deltaEvent = ResponsesStreamEvent{
						Event: "response.function_call_arguments.delta",
						Data: map[string]any{
							"type":          "response.function_call_arguments.delta",
							"item_id":       callID,
							"output_index":  itemOutputIndex,
							"content_index": 0,
							"delta":         argsDelta,
						},
					}
				}
				if !writeSSEEvent(deltaEvent) {
					return false
				}
			}
		}
		return true
	}

	helper.StreamScannerHandler(c, resp, info, func(data string, sr *helper.StreamResult) {
		if streamErr != nil {
			sr.Stop(streamErr)
			return
		}

		var chunk dto.ChatCompletionsStreamResponse
		if err := common.UnmarshalJsonStr(data, &chunk); err != nil {
			logger.LogError(c, "failed to unmarshal chat completions stream chunk: "+err.Error())
			sr.Error(err)
			return
		}

		if len(chunk.Choices) == 0 {
			// No choices — might be a usage-only chunk at the end
			if chunk.Usage != nil {
				usage = chunk.Usage
			}
			return
		}

		choice := chunk.Choices[0]
		delta := choice.Delta

		// Process reasoning content
		reasoningDelta := delta.GetReasoningContent()
		// Process text content
		contentDelta := delta.GetContentString()

		// Feed to state machine for reasoning/content transitions
		if reasoningDelta != "" || contentDelta != "" {
			events := stateMachine.ProcessChunk(reasoningDelta, contentDelta)
			if !emitEvents(events) {
				sr.Stop(streamErr)
				return
			}

			if contentDelta != "" {
				outputTextBuilder.WriteString(contentDelta)
				usageTextBuilder.WriteString(contentDelta)
			}
			if reasoningDelta != "" {
				usageTextBuilder.WriteString(reasoningDelta)
			}
		}

		// Process tool calls
		if len(delta.ToolCalls) > 0 {
			if !handleToolCalls(delta.ToolCalls) {
				sr.Stop(streamErr)
				return
			}
		}

		// Check for finish reason
		if choice.FinishReason != nil && *choice.FinishReason != "" {
			finishReason = *choice.FinishReason
			if chunk.Usage != nil {
				usage = chunk.Usage
			}

			// Close any pending tool calls
			for _, callID := range toolCallIDs {
				if toolCallStarted[callID] {
					idx := indexOf(toolCallIDs, callID)
					if idx < 0 {
						continue
					}
					itemOutputIndex := stateMachine.GetOutputIndex() + idx
					isProxy := customProxyNames != nil && customProxyNames[toolCallName[callID]]
					var doneItem map[string]any
					if isProxy {
						doneItem = map[string]any{
							"id":      callID,
							"type":    "custom_tool_call",
							"call_id": callID,
							"name":    toolCallName[callID],
							"input":   relaycommon.ExtractProxyToolInput(toolCallArgs[callID]),
							"status":  "completed",
						}
					} else {
						doneItem = map[string]any{
							"id":        callID,
							"type":      "function_call",
							"call_id":   callID,
							"name":      toolCallName[callID],
							"arguments": toolCallArgs[callID],
							"status":    "completed",
						}
					}
					doneEvent := ResponsesStreamEvent{
						Event: "response.output_item.done",
						Data: map[string]any{
							"type":         "response.output_item.done",
							"output_index": itemOutputIndex,
							"item":         doneItem,
						},
					}
					if !writeSSEEvent(doneEvent) {
						sr.Stop(streamErr)
						return
					}
				}
			}

			// Finish the state machine (emits response.output_item.done for message + response.completed)
			finishEvents := stateMachine.Finish(usage)
			if !emitEvents(finishEvents) {
				sr.Stop(streamErr)
				return
			}

			sr.Done()
		}
	})

	if streamErr != nil {
		return nil, streamErr
	}

	// If the stream ended without a finish_reason, still emit final events
	if finishReason == "" {
		// Close any pending tool calls
		for _, callID := range toolCallIDs {
			if toolCallStarted[callID] {
				idx := indexOf(toolCallIDs, callID)
				if idx < 0 {
					continue
				}
				itemOutputIndex := stateMachine.GetOutputIndex() + idx
				isProxy := customProxyNames != nil && customProxyNames[toolCallName[callID]]
				var doneItem map[string]any
				if isProxy {
					doneItem = map[string]any{
						"id":      callID,
						"type":    "custom_tool_call",
						"call_id": callID,
						"name":    toolCallName[callID],
						"input":   relaycommon.ExtractProxyToolInput(toolCallArgs[callID]),
						"status":  "completed",
					}
				} else {
					doneItem = map[string]any{
						"id":        callID,
						"type":      "function_call",
						"call_id":   callID,
						"name":      toolCallName[callID],
						"arguments": toolCallArgs[callID],
						"status":    "completed",
					}
				}
				doneEvent := ResponsesStreamEvent{
					Event: "response.output_item.done",
					Data: map[string]any{
						"type":         "response.output_item.done",
						"output_index": itemOutputIndex,
						"item":         doneItem,
					},
				}
				if !writeSSEEvent(doneEvent) {
					return nil, streamErr
				}
			}
		}

		finishEvents := stateMachine.Finish(usage)
		if !emitEvents(finishEvents) {
			return nil, streamErr
		}
	}

	// Estimate usage if not provided
	if usage.TotalTokens == 0 {
		usage = service.ResponseText2Usage(c, usageTextBuilder.String(), info.UpstreamModelName, info.GetEstimatePromptTokens())
	}

	return usage, nil
}

// indexOf returns the index of the first occurrence of val in slice, or -1 if not found.
func indexOf(slice []string, val string) int {
	for i, v := range slice {
		if v == val {
			return i
		}
	}
	return -1
}
