package openaicompat

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
)

// ResponsesRequestToChatCompletionsRequest converts an OpenAI Responses API request
// into an equivalent Chat Completions API request.
//
// previousMessages, if non-nil, are prepended to the conversation (loaded from
// session storage when previous_response_id is set).
//
// Fields that have no Chat Completions equivalent are either mapped to the
// closest alternative, silently dropped, or rejected with an error.
func ResponsesRequestToChatCompletionsRequest(req *dto.OpenAIResponsesRequest, previousMessages []dto.Message) (*dto.GeneralOpenAIRequest, error) {
	if req == nil {
		return nil, errors.New("request is nil")
	}
	if req.Model == "" {
		return nil, errors.New("model is required")
	}

	// --- Hard-block: features that require server-side state ---
	if len(req.Conversation) > 0 {
		return nil, errors.New("conversation is not supported when forwarding to chat completions")
	}
	if len(req.ContextManagement) > 0 {
		return nil, errors.New("context_management is not supported when forwarding to chat completions")
	}

	out := &dto.GeneralOpenAIRequest{
		Model:       req.Model,
		Stream:      req.Stream,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		User:        req.User,
	}

	// Prepend messages from previous session (if any)
	if len(previousMessages) > 0 {
		out.Messages = append(out.Messages, previousMessages...)
	}

	// instructions -> system message
	if len(req.Instructions) > 0 {
		text, err := parseInstructions(req.Instructions)
		if err != nil {
			return nil, fmt.Errorf("failed to parse instructions: %w", err)
		}
		if text != "" {
			out.Messages = append(out.Messages, dto.Message{
				Role:    "system",
				Content: text,
			})
		}
	}

	// input -> messages + tool_calls + tool results
	if len(req.Input) > 0 {
		messages, err := convertResponsesInputToMessages(req.Input)
		if err != nil {
			return nil, fmt.Errorf("failed to convert input: %w", err)
		}
		out.Messages = append(out.Messages, messages...)
	}

	// tools: Responses format {type, name, description, parameters} -> Chat format {type:"function", function:{name, description, parameters}}
	// Non-function tools (web_search_preview, file_search, code_interpreter, etc.)
	// are converted to equivalent function tools for downstream compatibility.
	if len(req.Tools) > 0 {
		tools, _, err := convertResponsesToolsToChatToolsFiltered(req.Tools)
		if err != nil {
			return nil, fmt.Errorf("failed to convert tools: %w", err)
		}
		if len(tools) > 0 {
			out.Tools = tools
		}
	}

	// tool_choice: direct passthrough
	if len(req.ToolChoice) > 0 {
		out.ToolChoice = req.ToolChoice
	}

	// max_output_tokens -> max_completion_tokens
	if req.MaxOutputTokens != nil {
		out.MaxCompletionTokens = req.MaxOutputTokens
	}

	// text.format -> response_format (best-effort mapping)
	if len(req.Text) > 0 {
		if rf := convertResponsesTextToChatResponseFormat(req.Text); rf != nil {
			out.ResponseFormat = rf
		}
	}

	// reasoning.effort -> reasoning_effort, plus preserve full reasoning object
	if req.Reasoning != nil {
		if req.Reasoning.Effort != "" {
			out.ReasoningEffort = req.Reasoning.Effort
		}
		b, err := common.Marshal(req.Reasoning)
		if err == nil && len(b) > 0 {
			out.Reasoning = b
		}
	}

	// Silently drop fields that have no Chat Completions equivalent:
	// - include, metadata, store, safety_identifier, prompt_cache_key,
	//   prompt_cache_retention, service_tier, truncation, max_tool_calls, prompt

	return out, nil
}

// parseInstructions decodes the instructions field, which may be a JSON string
// or a raw string, into a plain Go string.
func parseInstructions(raw json.RawMessage) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return "", nil
	}

	// If it's a JSON string, unmarshal to get the decoded value.
	if trimmed[0] == '"' {
		var s string
		if err := common.Unmarshal(trimmed, &s); err != nil {
			return "", err
		}
		return s, nil
	}

	// Otherwise treat as raw text.
	return string(raw), nil
}

// convertResponsesInputToMessages converts the Responses API `input` field
// (json.RawMessage) into Chat Completions messages.
//
// Input can be:
//   - a string: treated as a single user message
//   - an array of items: each item is either a message (role+content) or a
//     function_call / function_call_output item
func convertResponsesInputToMessages(input json.RawMessage) ([]dto.Message, error) {
	if len(input) == 0 {
		return nil, nil
	}

	// input as a plain string -> single user message
	if common.GetJsonType(input) == "string" {
		var s string
		if err := common.Unmarshal(input, &s); err != nil {
			return nil, err
		}
		return []dto.Message{{Role: "user", Content: s}}, nil
	}

	if common.GetJsonType(input) != "array" {
		return nil, fmt.Errorf("unexpected input type: %s", common.GetJsonType(input))
	}

	var items []map[string]any
	if err := common.Unmarshal(input, &items); err != nil {
		return nil, err
	}

	var messages []dto.Message

	for _, item := range items {
		itemType, _ := item["type"].(string)
		role, _ := item["role"].(string)

		// function_call -> collect as tool_calls on the preceding assistant message
		if itemType == "function_call" {
			tc := buildToolCallFromFunctionCall(item)
			if tc == nil {
				continue
			}
			// If the last message is an assistant message, append tool_calls to it.
			if len(messages) > 0 && messages[len(messages)-1].Role == "assistant" {
				appendToolCall(&messages[len(messages)-1], tc)
			} else {
				// Create a new assistant message to hold the tool call.
				msg := dto.Message{Role: "assistant", Content: ""}
				appendToolCall(&msg, tc)
				messages = append(messages, msg)
			}
			continue
		}

		// function_call_output -> tool role message
		if itemType == "function_call_output" {
			callID, _ := item["call_id"].(string)
			output := extractOutputText(item["output"])
			messages = append(messages, dto.Message{
				Role:       "tool",
				ToolCallId: callID,
				Content:    output,
			})
			continue
		}

		// Message items (role=user or role=assistant)
		if role == "" {
			// Items without a role and without a known type are skipped.
			continue
		}

		msg := dto.Message{Role: role}
		content, hasContent := item["content"]

		if !hasContent || content == nil {
			msg.Content = ""
			messages = append(messages, msg)
			continue
		}

		switch v := content.(type) {
		case string:
			msg.Content = v
			messages = append(messages, msg)

		case []any:
			chatParts, err := convertResponsesContentParts(v, role)
			if err != nil {
				return nil, err
			}
			msg.Content = toAnySlice(chatParts)
			messages = append(messages, msg)

		default:
			// Marshal and unmarshal to normalize
			b, err := common.Marshal(content)
			if err != nil {
				return nil, err
			}
			if common.GetJsonType(b) == "string" {
				var s string
				_ = common.Unmarshal(b, &s)
				msg.Content = s
			} else {
				msg.Content = content
			}
			messages = append(messages, msg)
		}
	}

	return messages, nil
}

// convertResponsesContentParts converts Responses API content parts to Chat
// Completions media content parts.
//
// Responses types -> Chat types:
//   - input_text      -> text
//   - output_text     -> text  (assistant)
//   - input_image     -> image_url
//   - input_audio     -> input_audio
//   - input_file      -> file
//   - input_video     -> video_url
func convertResponsesContentParts(parts []any, role string) ([]dto.MediaContent, error) {
	result := make([]dto.MediaContent, 0, len(parts))

	for _, partAny := range parts {
		part, ok := partAny.(map[string]any)
		if !ok {
			continue
		}
		partType, _ := part["type"].(string)

		switch partType {
		case "input_text", "output_text":
			text, _ := part["text"].(string)
			result = append(result, dto.MediaContent{
				Type: dto.ContentTypeText,
				Text: text,
			})

		case "input_image":
			// Responses: {type: "input_image", image_url: "<url>"} or {type: "input_image", image_url: {url: "...", detail: "..."}}
			// Chat:      {type: "image_url", image_url: {url: "...", detail: "..."}}
			imageUrl := normalizeResponsesImageURL(part["image_url"])
			result = append(result, dto.MediaContent{
				Type:     dto.ContentTypeImageURL,
				ImageUrl: imageUrl,
			})

		case "input_audio":
			// Responses: {type: "input_audio", input_audio: {data: "...", format: "..."}}
			// Chat:      {type: "input_audio", input_audio: {data: "...", format: "..."}}
			result = append(result, dto.MediaContent{
				Type:       dto.ContentTypeInputAudio,
				InputAudio: part["input_audio"],
			})

		case "input_file":
			// Responses: {type: "input_file", file_url: "..."} or {type: "input_file", file: {...}}
			// Chat:      {type: "file", file: {file_id: "...", file_data: "...", filename: "..."}}
			file := normalizeResponsesFile(part)
			result = append(result, dto.MediaContent{
				Type: dto.ContentTypeFile,
				File: file,
			})

		case "input_video":
			// Responses: {type: "input_video", video_url: "..."}
			// Chat:      {type: "video_url", video_url: "..."}
			videoUrl := part["video_url"]
			if s, ok := videoUrl.(string); ok {
				result = append(result, dto.MediaContent{
					Type:     dto.ContentTypeVideoUrl,
					VideoUrl: &dto.MessageVideoUrl{Url: s},
				})
			} else if m, ok := videoUrl.(map[string]any); ok {
				url, _ := m["url"].(string)
				result = append(result, dto.MediaContent{
					Type:     dto.ContentTypeVideoUrl,
					VideoUrl: &dto.MessageVideoUrl{Url: url},
				})
			}

		default:
			// Pass through unknown types as-is.
			mc := dto.MediaContent{Type: partType}
			if text, ok := part["text"].(string); ok {
				mc.Text = text
			}
			result = append(result, mc)
		}
	}

	return result, nil
}

// normalizeResponsesImageURL converts Responses API image_url field to Chat
// Completions format.
// Responses allows image_url to be a plain string URL or an object.
// Chat expects an object {url, detail}.
func normalizeResponsesImageURL(v any) any {
	if v == nil {
		return nil
	}
	switch val := v.(type) {
	case string:
		return &dto.MessageImageUrl{Url: val}
	case map[string]any:
		url, _ := val["url"].(string)
		detail, _ := val["detail"].(string)
		return &dto.MessageImageUrl{Url: url, Detail: detail}
	case *dto.MessageImageUrl:
		return val
	default:
		return v
	}
}

// normalizeResponsesFile converts Responses API file fields to Chat Completions
// file format.
// Responses may have file_url (string) or file (object).
// Chat expects {file_id} or {filename, file_data}.
func normalizeResponsesFile(part map[string]any) *dto.MessageFile {
	// Check file_url (string)
	if fileURL, ok := part["file_url"].(string); ok && fileURL != "" {
		return &dto.MessageFile{FileId: fileURL}
	}
	// Check file (object)
	if fileObj, ok := part["file"].(map[string]any); ok {
		out := &dto.MessageFile{}
		if id, ok := fileObj["file_id"].(string); ok {
			out.FileId = id
		}
		if name, ok := fileObj["filename"].(string); ok {
			out.FileName = name
		}
		if data, ok := fileObj["file_data"].(string); ok {
			out.FileData = data
		}
		return out
	}
	return &dto.MessageFile{}
}

// buildToolCallFromFunctionCall creates a ToolCallRequest from a Responses API
// function_call item.
func buildToolCallFromFunctionCall(item map[string]any) *dto.ToolCallRequest {
	name, _ := item["name"].(string)
	if name == "" {
		return nil
	}
	callID, _ := item["call_id"].(string)
	arguments, _ := item["arguments"].(string)

	return &dto.ToolCallRequest{
		ID:   callID,
		Type: "function",
		Function: dto.FunctionRequest{
			Name:      name,
			Arguments: arguments,
		},
	}
}

// appendToolCall appends a tool call to a message's ToolCalls field.
func appendToolCall(msg *dto.Message, tc *dto.ToolCallRequest) {
	existing := msg.ParseToolCalls()
	existing = append(existing, *tc)
	b, err := common.Marshal(existing)
	if err != nil {
		return
	}
	msg.ToolCalls = b
}

// extractOutputText extracts a plain string from the function_call_output
// `output` field, which may be a string or a JSON-encoded string.
func extractOutputText(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, err := common.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}

// convertResponsesToolsToChatToolsFiltered converts Responses API tools to Chat
// Completions format. Known non-function tool types (web_search_preview,
// web_search, local_shell, shell, file_search, code_interpreter) are converted
// to equivalent function tools. Truly unknown tool types are filtered out.
// It returns the converted tools and a list of filtered tool type names.
func convertResponsesToolsToChatToolsFiltered(tools json.RawMessage) ([]dto.ToolCallRequest, []string, error) {
	var toolMaps []map[string]any
	if err := common.Unmarshal(tools, &toolMaps); err != nil {
		return nil, nil, err
	}

	result := make([]dto.ToolCallRequest, 0, len(toolMaps))
	var filtered []string

	for _, tool := range toolMaps {
		toolType, _ := tool["type"].(string)

		switch toolType {
		case "function":
			fn := dto.FunctionRequest{}
			if name, ok := tool["name"].(string); ok {
				fn.Name = name
			}
			if desc, ok := tool["description"].(string); ok {
				fn.Description = desc
			}
			if params, ok := tool["parameters"]; ok {
				fn.Parameters = params
			}
			result = append(result, dto.ToolCallRequest{
				Type:     "function",
				Function: fn,
			})

		case "mcp":
			// MCP tool -> function tool with name "mcp__{server_label}__{name}"
			serverLabel, _ := tool["server_label"].(string)
			name, _ := tool["name"].(string)
			if serverLabel == "" || name == "" {
				filtered = append(filtered, toolType)
				continue
			}
			fn := dto.FunctionRequest{
				Name: fmt.Sprintf("mcp__%s__%s", serverLabel, name),
			}
			if desc, ok := tool["description"].(string); ok {
				fn.Description = desc
			}
			if params, ok := tool["parameters"]; ok {
				fn.Parameters = params
			}
			result = append(result, dto.ToolCallRequest{
				Type:     "function",
				Function: fn,
			})

		case "namespace":
			// Namespace -> recursively expand tools with prefix "{namespace_name}__{tool_name}"
			nsName, _ := tool["name"].(string)
			if nsName == "" {
				filtered = append(filtered, toolType)
				continue
			}
			nsToolsRaw, ok := tool["tools"].([]any)
			if !ok {
				filtered = append(filtered, toolType)
				continue
			}
			nsToolsBytes, err := common.Marshal(nsToolsRaw)
			if err != nil {
				filtered = append(filtered, toolType)
				continue
			}
			childTools, childFiltered, err := convertResponsesToolsToChatToolsFiltered(nsToolsBytes)
			if err != nil {
				filtered = append(filtered, toolType)
				continue
			}
			filtered = append(filtered, childFiltered...)
			for i := range childTools {
				childTools[i].Function.Name = fmt.Sprintf("%s__%s", nsName, childTools[i].Function.Name)
			}
			result = append(result, childTools...)

		case "web_search_preview", "web_search":
			result = append(result, dto.ToolCallRequest{
				Type: "function",
				Function: dto.FunctionRequest{
					Name:        "_builtin_web_search",
					Description: "Search the web for information",
					Parameters: map[string]any{
						"type": "object",
						"properties": map[string]any{
							"query": map[string]any{"type": "string", "description": "Search query"},
						},
						"required": []string{"query"},
					},
				},
			})

		case "local_shell", "shell":
			result = append(result, dto.ToolCallRequest{
				Type: "function",
				Function: dto.FunctionRequest{
					Name:        "_builtin_shell",
					Description: "Execute a shell command",
					Parameters: map[string]any{
						"type": "object",
						"properties": map[string]any{
							"command": map[string]any{"type": "string", "description": "Shell command to execute"},
						},
						"required": []string{"command"},
					},
				},
			})

		case "file_search":
			result = append(result, dto.ToolCallRequest{
				Type: "function",
				Function: dto.FunctionRequest{
					Name:        "_builtin_file_search",
					Description: "Search files by content",
					Parameters: map[string]any{
						"type": "object",
						"properties": map[string]any{
							"query":    map[string]any{"type": "string", "description": "Search query"},
							"file_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
						},
						"required": []string{"query"},
					},
				},
			})

		case "code_interpreter":
			result = append(result, dto.ToolCallRequest{
				Type: "function",
				Function: dto.FunctionRequest{
					Name:        "_builtin_code_interpreter",
					Description: "Execute Python code",
					Parameters: map[string]any{
						"type": "object",
						"properties": map[string]any{
							"code": map[string]any{"type": "string", "description": "Python code to execute"},
						},
						"required": []string{"code"},
					},
				},
			})

		default:
			// Unknown tool types are filtered out.
			filtered = append(filtered, toolType)
		}
	}

	return result, filtered, nil
}

// convertResponsesTextToChatResponseFormat maps Responses API text.format to
// Chat Completions response_format.
//
// Responses: {"format": {"type": "json_schema", ...}}
// Chat:      {"type": "json_schema", "json_schema": {...}}
func convertResponsesTextToChatResponseFormat(text json.RawMessage) *dto.ResponseFormat {
	var textObj map[string]any
	if err := common.Unmarshal(text, &textObj); err != nil {
		return nil
	}
	format, ok := textObj["format"].(map[string]any)
	if !ok {
		return nil
	}
	formatType, _ := format["type"].(string)
	if formatType == "" || formatType == "text" {
		return nil
	}

	rf := &dto.ResponseFormat{Type: formatType}
	if formatType == "json_schema" {
		// Re-wrap as {"json_schema": {...}} for Chat Completions
		schema := make(map[string]any)
		for k, v := range format {
			if k == "type" {
				continue
			}
			schema[k] = v
		}
		if len(schema) > 0 {
			b, _ := common.Marshal(schema)
			rf.JsonSchema = b
		}
	}
	return rf
}

// toAnySlice converts a typed slice to []any for assignment to Message.Content.
func toAnySlice(parts []dto.MediaContent) []any {
	result := make([]any, len(parts))
	for i, p := range parts {
		result[i] = p
	}
	return result
}
