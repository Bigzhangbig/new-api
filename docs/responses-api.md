# OpenAI Responses API 代理文档

## 目录

- [1. 概述](#1-概述)
- [2. 认证](#2-认证)
- [3. 端点详情](#3-端点详情)
  - [POST /v1/responses](#post-v1responses)
  - [POST /v1/responses/compact](#post-v1responsescompact)
- [4. 响应格式](#4-响应格式)
- [5. 流式响应](#5-流式响应)
- [6. 多轮对话](#6-多轮对话)
- [7. 工具调用](#7-工具调用)
- [8. 转换策略](#8-转换策略)
- [9. 限制和注意事项](#9-限制和注意事项)

---

## 1. 概述

### OpenAI Responses API 是什么

OpenAI Responses API 是 OpenAI 推出的新一代 API 接口，用于创建模型响应。相比传统的 Chat Completions API，Responses API 在以下方面有所增强:

- 原生支持多轮对话（通过 `previous_response_id` 实现会话上下文传递）
- 更丰富的工具类型（函数调用、网页搜索、文件搜索、代码解释器、Shell 执行、MCP 工具、命名空间工具）
- 内置推理（reasoning）支持
- 更灵活的输入格式（支持字符串和结构化数组）

### 本项目如何代理/转发该 API

本项目作为 AI API 网关/代理，在 `POST /v1/responses` 端点上提供以下能力:

1. **原生透传**: 当上游渠道（channel）原生支持 Responses API 时，直接透传请求和响应
2. **Responses -> Chat Completions 转换**: 当上游渠道仅支持 Chat Completions API 时，自动将 Responses 请求转换为 Chat Completions 格式发送，并将响应转换回 Responses 格式返回
3. **Chat Completions -> Responses 转换**: 对于原生返回 Chat Completions 格式的响应，自动转换为 Responses 格式
4. **内置工具代理执行**: 支持在服务端代理执行 `web_search`、`code_interpreter`、`shell`、`file_search` 等内置工具
5. **会话管理**: 通过 Redis 存储会话状态，支持 `previous_response_id` 多轮对话

转换行为由管理员通过策略配置控制（参见[转换策略](#8-转换策略)章节）。

### 支持的端点

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/v1/responses` | 创建模型响应 |
| POST | `/v1/responses/compact` | 压缩长对话（Compaction） |

---

## 2. 认证

所有 Requests API 端点均使用 Bearer Token 认证。在请求头中传入 API Key:

```
Authorization: Bearer sk-xxxxxxxxxxxxxxxxxxxxxxxx
```

### curl 示例

```bash
curl -X POST https://your-gateway.com/v1/responses \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer sk-your-api-key-here" \
  -d '{
    "model": "gpt-4o",
    "input": "你好，请介绍一下你自己。"
  }'
```

### Python 示例

```python
import requests

response = requests.post(
    "https://your-gateway.com/v1/responses",
    headers={
        "Content-Type": "application/json",
        "Authorization": "Bearer sk-your-api-key-here",
    },
    json={
        "model": "gpt-4o",
        "input": "你好，请介绍一下你自己。",
    },
)

print(response.json())
```

---

## 3. 端点详情

### POST /v1/responses

创建一个模型响应。支持文本生成、多轮对话、工具调用、推理等功能。

#### 请求参数

| 参数 | 类型 | 必需 | 说明 |
|------|------|------|------|
| `model` | string | 是 | 模型名称，如 `"gpt-4o"`、`"o3-mini"` 等 |
| `input` | json.RawMessage | 否 | 输入内容。可以是字符串或数组（详见下方说明） |
| `instructions` | json.RawMessage | 否 | 系统指令，控制模型的行为 |
| `tools` | json.RawMessage | 否 | 工具列表（详见[工具调用](#7-工具调用)章节） |
| `tool_choice` | json.RawMessage | 否 | 工具选择策略，如 `"auto"`、`"none"` 或指定工具名 |
| `stream` | bool | 否 | 是否启用流式响应，默认 `false` |
| `stream_options` | object | 否 | 流式选项，如 `{"include_usage": true}` |
| `temperature` | float64 | 否 | 温度参数，范围 0-2，控制输出随机性 |
| `top_p` | float64 | 否 | Top-p 采样参数，范围 0-1 |
| `max_output_tokens` | uint | 否 | 最大输出 token 数 |
| `reasoning` | object | 否 | 推理配置，包含 `effort`（`"low"`/`"medium"`/`"high"`）和 `summary`（`"auto"`/`"concise"`/`"detailed"`） |
| `previous_response_id` | string | 否 | 前一次响应的 ID，用于多轮对话（详见[多轮对话](#6-多轮对话)章节） |
| `text` | json.RawMessage | 否 | 文本输出格式配置，支持 `json_schema` 等格式 |
| `metadata` | json.RawMessage | 否 | 自定义元数据，透传到上游 |
| `store` | bool | 否 | 是否允许上游存储请求/响应数据，默认 `true` |
| `user` | json.RawMessage | 否 | 用户标识，用于滥用检测 |
| `include` | json.RawMessage | 否 | 控制响应中包含哪些额外信息 |
| `parallel_tool_calls` | json.RawMessage | 否 | 是否允许并行工具调用 |
| `truncation` | json.RawMessage | 输入截断策略 |
| `max_tool_calls` | uint | 否 | 最大工具调用次数 |
| `conversation` | json.RawMessage | 否 | 服务端会话状态（需上游支持） |
| `context_management` | json.RawMessage | 否 | 上下文管理策略（需上游支持） |

#### input 参数详解

`input` 字段支持两种格式:

**1. 纯字符串** -- 直接作为用户输入:

```json
{
  "model": "gpt-4o",
  "input": "请解释什么是机器学习？"
}
```

**2. 结构化数组** -- 支持多条消息和工具调用结果:

```json
{
  "model": "gpt-4o",
  "input": [
    {
      "role": "user",
      "content": "请帮我查一下北京的天气"
    },
    {
      "type": "function_call",
      "call_id": "call_001",
      "name": "get_weather",
      "arguments": "{\"city\": \"北京\"}"
    },
    {
      "type": "function_call_output",
      "call_id": "call_001",
      "output": "{\"temperature\": 22, \"condition\": \"晴\"}"
    },
    {
      "role": "assistant",
      "content": "北京今天晴，气温 22 度。"
    }
  ]
}
```

数组中的元素类型:

| 类型 | 说明 |
|------|------|
| `role: "user"` | 用户消息 |
| `role: "assistant"` | 助手消息 |
| `type: "function_call"` | 函数调用结果 |
| `type: "function_call_output"` | 函数调用输出 |

#### instructions 参数

`instructions` 字段用于设置系统指令，控制模型的行为。可以是 JSON 字符串或原始文本:

```json
{
  "model": "gpt-4o",
  "instructions": "你是一个专业的中文翻译助手。请将用户输入的英文翻译成中文。",
  "input": "Hello, how are you?"
}
```

#### reasoning 参数

用于控制模型的推理深度:

```json
{
  "model": "o3-mini",
  "reasoning": {
    "effort": "high",
    "summary": "detailed"
  },
  "input": "请分析这个数学问题..."
}
```

#### 完整请求示例

```json
{
  "model": "gpt-4o",
  "instructions": "你是一个有帮助的AI助手。",
  "input": "请帮我搜索最新的AI技术进展。",
  "tools": [
    {
      "type": "web_search_preview"
    }
  ],
  "temperature": 0.7,
  "max_output_tokens": 2048,
  "stream": false,
  "metadata": {
    "request_id": "my-custom-id-123"
  }
}
```

### POST /v1/responses/compact

对长对话进行压缩（Compaction），减少上下文长度以降低 token 消耗。该端点仅支持 OpenAI 和 Codex 类型的上游渠道。

#### 请求参数

| 参数 | 类型 | 必需 | 说明 |
|------|------|------|------|
| `model` | string | 是 | 模型名称 |
| `input` | json.RawMessage | 否 | 需要压缩的输入内容 |
| `instructions` | json.RawMessage | 否 | 系统指令 |
| `previous_response_id` | string | 否 | 前一次响应的 ID，用于加载会话上下文 |

#### 请求示例

```json
{
  "model": "gpt-4o",
  "input": [
    {"role": "user", "content": "你好"},
    {"role": "assistant", "content": "你好！有什么我可以帮你的吗？"},
    {"role": "user", "content": "请帮我总结一下这段长文本..."}
  ]
}
```

---

## 4. 响应格式

### OpenAIResponsesResponse 结构

成功的响应返回以下 JSON 结构:

```json
{
  "id": "resp_abc123def456",
  "object": "response",
  "created_at": 1717000000,
  "status": "completed",
  "model": "gpt-4o",
  "output": [
    {
      "type": "message",
      "id": "msg_abc123def456",
      "status": "completed",
      "role": "assistant",
      "content": [
        {
          "type": "output_text",
          "text": "你好！我是 OpenAI 开发的 AI 助手。",
          "annotations": []
        }
      ]
    }
  ],
  "usage": {
    "input_tokens": 50,
    "output_tokens": 30,
    "total_tokens": 80,
    "input_tokens_details": {
      "cached_tokens": 0,
      "image_tokens": 0
    },
    "output_tokens_details": {
      "reasoning_tokens": 0
    }
  },
  "temperature": 0.7,
  "max_output_tokens": 2048,
  "store": true,
  "parallel_tool_calls": true
}
```

#### 响应字段说明

| 字段 | 类型 | 说明 |
|------|------|------|
| `id` | string | 响应的唯一标识 |
| `object` | string | 固定值 `"response"` |
| `created_at` | int | 创建时间的 Unix 时间戳 |
| `status` | string | 响应状态: `"completed"` / `"in_progress"` / `"failed"` |
| `model` | string | 使用的模型名称 |
| `output` | array | 输出项列表（详见下方） |
| `usage` | object | Token 使用量统计 |
| `error` | object | 错误信息（仅在失败时出现） |
| `incomplete_details` | object | 不完整详情（推理未完成时出现） |

### ResponsesOutput 类型

输出项有两种主要类型:

**message 类型** -- 文本输出:

```json
{
  "type": "message",
  "id": "msg_abc123",
  "status": "completed",
  "role": "assistant",
  "content": [
    {
      "type": "output_text",
      "text": "这是模型生成的文本内容。",
      "annotations": []
    }
  ]
}
```

**function_call 类型** -- 函数调用:

```json
{
  "type": "function_call",
  "id": "fc_abc123",
  "status": "completed",
  "call_id": "call_abc123",
  "name": "get_weather",
  "arguments": "{\"city\": \"北京\"}"
}
```

**image_generation_call 类型** -- 图像生成调用:

```json
{
  "type": "image_generation_call",
  "id": "img_abc123",
  "status": "completed",
  "quality": "low",
  "size": "1024x1024"
}
```

### Usage 结构

```json
{
  "input_tokens": 50,
  "output_tokens": 30,
  "total_tokens": 80,
  "prompt_tokens": 50,
  "completion_tokens": 30,
  "input_tokens_details": {
    "cached_tokens": 10,
    "image_tokens": 0,
    "audio_tokens": 0
  },
  "output_tokens_details": {
    "reasoning_tokens": 15
  }
}
```

> **注意**: `input_tokens`/`output_tokens` 和 `prompt_tokens`/`completion_tokens` 是两套字段名，对应不同版本的 API。网关会自动在两套字段之间同步数据。

### 错误响应

当请求失败时，返回标准 OpenAI 错误格式:

```json
{
  "error": {
    "message": "Invalid request: model is required",
    "type": "invalid_request_error",
    "code": "invalid_request",
    "param": null
  }
}
```

---

## 5. 流式响应

当请求参数 `stream: true` 时，响应以 Server-Sent Events (SSE) 格式返回。

### SSE 事件格式

每个事件由两行组成:

```
event: <事件类型>
data: <JSON 数据>
```

### 支持的事件类型

| 事件类型 | 说明 |
|----------|------|
| `response.created` | 响应已创建，包含初始响应对象 |
| `response.in_progress` | 响应正在处理中 |
| `response.output_item.added` | 新的输出项已添加（如消息或函数调用） |
| `response.output_text.delta` | 文本输出的增量内容 |
| `response.reasoning_summary_text.delta` | 推理摘要的增量内容 |
| `response.function_call_arguments.delta` | 函数调用参数的增量内容 |
| `response.function_call_arguments.done` | 函数调用参数已完成 |
| `response.output_item.done` | 输出项已完成 |
| `response.completed` | 整个响应已完成 |
| `response.error` | 响应过程中发生错误 |
| `response.failed` | 响应失败 |

### 流式响应示例

```
event: response.created
data: {"type":"response.created","response":{"id":"resp_abc123","object":"response","created_at":1717000000,"model":"gpt-4o","output":[],"status":"in_progress"}}

event: response.in_progress
data: {"type":"response.in_progress","response":{"id":"resp_abc123","object":"response","created_at":1717000000,"model":"gpt-4o","output":[],"status":"in_progress"}}

event: response.output_item.added
data: {"type":"response.output_item.added","output_index":0,"item":{"id":"msg_abc123","type":"message","role":"assistant","status":"in_progress","content":[]}}

event: response.output_text.delta
data: {"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"你好"}

event: response.output_text.delta
data: {"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"！"}

event: response.output_item.done
data: {"type":"response.output_item.done","output_index":0,"item":{"id":"msg_abc123","type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","text":"你好！"}]}}

event: response.completed
data: {"type":"response.completed","response":{"id":"resp_abc123","object":"response","created_at":1717000000,"model":"gpt-4o","status":"completed","usage":{"input_tokens":50,"output_tokens":30,"total_tokens":80}}}
```

### curl 流式请求示例

```bash
curl -X POST https://your-gateway.com/v1/responses \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer sk-your-api-key-here" \
  -d '{
    "model": "gpt-4o",
    "input": "请写一首关于春天的诗",
    "stream": true,
    "stream_options": {"include_usage": true}
  }'
```

### Python 流式请求示例

```python
import requests

response = requests.post(
    "https://your-gateway.com/v1/responses",
    headers={
        "Content-Type": "application/json",
        "Authorization": "Bearer sk-your-api-key-here",
    },
    json={
        "model": "gpt-4o",
        "input": "请写一首关于春天的诗",
        "stream": True,
        "stream_options": {"include_usage": True},
    },
    stream=True,
)

for line in response.iter_lines():
    if line:
        line = line.decode("utf-8")
        if line.startswith("event: "):
            event_type = line[len("event: "):]
        elif line.startswith("data: "):
            import json
            data = json.loads(line[len("data: "):])
            print(f"[{event_type}] {data}")
```

---

## 6. 多轮对话

Responses API 通过 `previous_response_id` 字段原生支持多轮对话，无需在客户端手动管理对话历史。

### 工作原理

1. 客户端发送第一次请求，获得响应（包含 `id` 字段）
2. 后续请求中设置 `previous_response_id` 为上一次响应的 ID
3. 网关自动从 Redis 中加载之前的对话历史，并将其作为上下文传递给模型

### Redis 会话存储

- 会话数据存储在 Redis 中，**TTL 为 30 分钟**
- 超过 30 分钟未使用的会话将自动过期
- 会话数据包含完整的对话历史（messages 列表）和模型信息

### 多轮对话示例

**第一轮:**

```bash
curl -X POST https://your-gateway.com/v1/responses \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer sk-your-api-key-here" \
  -d '{
    "model": "gpt-4o",
    "input": "我想学习Python编程"
  }'
```

响应:

```json
{
  "id": "resp_001",
  "object": "response",
  "status": "completed",
  "model": "gpt-4o",
  "output": [
    {
      "type": "message",
      "id": "msg_001",
      "status": "completed",
      "role": "assistant",
      "content": [
        {
          "type": "output_text",
          "text": "Python是一门非常适合初学者的编程语言！建议你从以下几个方面开始学习..."
        }
      ]
    }
  ],
  "usage": { "input_tokens": 20, "output_tokens": 100, "total_tokens": 120 }
}
```

**第二轮:**

```bash
curl -X POST https://your-gateway.com/v1/responses \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer sk-your-api-key-here" \
  -d '{
    "model": "gpt-4o",
    "input": "能给我一些具体的练习项目吗？",
    "previous_response_id": "resp_001"
  }'
```

### Python 多轮对话示例

```python
import requests

API_URL = "https://your-gateway.com/v1/responses"
HEADERS = {
    "Content-Type": "application/json",
    "Authorization": "Bearer sk-your-api-key-here",
}

# 第一轮
resp1 = requests.post(API_URL, headers=HEADERS, json={
    "model": "gpt-4o",
    "input": "我想学习Python编程",
}).json()

print(f"Response 1 ID: {resp1['id']}")

# 第二轮 - 使用 previous_response_id
resp2 = requests.post(API_URL, headers=HEADERS, json={
    "model": "gpt-4o",
    "input": "能给我一些具体的练习项目吗？",
    "previous_response_id": resp1["id"],
}).json()

print(f"Response 2: {resp2['output'][0]['content'][0]['text']}")
```

---

## 7. 工具调用

Responses API 支持丰富的工具类型，模型可以调用这些工具来获取实时信息或执行操作。

### 支持的工具类型

| 类型 | 说明 |
|------|------|
| `function` | 自定义函数调用 |
| `web_search_preview` | 网页搜索（实时信息） |
| `file_search` | 文件搜索（语义搜索上传的文件） |
| `code_interpreter` | 代码解释器（在沙箱中执行 Python 代码） |
| `local_shell` / `shell` | Shell 命令执行 |
| `mcp` | MCP (Model Context Protocol) 工具 |
| `namespace` | 命名空间工具（嵌套工具组） |

### 内置工具代理执行

当通过 Chat Completions 转换路径（`responsesViaChat`）处理时，网关支持在服务端代理执行以下内置工具:

- **`_builtin_web_search`**: 网页搜索
- **`_builtin_code_interpreter`**: 代码解释器
- **`_builtin_shell`**: Shell 命令执行
- **`_builtin_file_search`**: 文件搜索

代理执行的工作流程:

1. 模型返回包含 `_builtin_*` 前缀的工具调用
2. 网关在服务端执行该工具
3. 将工具执行结果追加到消息历史中
4. 重新发送请求给模型
5. 重复直到模型返回最终答案或达到最大迭代次数（默认 10 次）

> **注意**: 流式请求不支持内置工具代理执行。流式模式下，工具调用会以 `function_call` 输出项的形式返回给客户端，由客户端自行执行。

### function 工具调用示例

**请求:**

```json
{
  "model": "gpt-4o",
  "input": "北京今天的天气怎么样？",
  "tools": [
    {
      "type": "function",
      "function": {
        "name": "get_weather",
        "description": "获取指定城市的天气信息",
        "parameters": {
          "type": "object",
          "properties": {
            "city": {
              "type": "string",
              "description": "城市名称"
            }
          },
          "required": ["city"]
        }
      }
    }
  ],
  "tool_choice": "auto"
}
```

**响应（模型决定调用工具）:**

```json
{
  "id": "resp_tool_001",
  "object": "response",
  "status": "completed",
  "model": "gpt-4o",
  "output": [
    {
      "type": "function_call",
      "id": "fc_001",
      "status": "completed",
      "call_id": "call_001",
      "name": "get_weather",
      "arguments": "{\"city\": \"北京\"}"
    }
  ],
  "usage": { "input_tokens": 80, "output_tokens": 25, "total_tokens": 105 }
}
```

**客户端执行工具后继续对话:**

```json
{
  "model": "gpt-4o",
  "input": [
    {
      "role": "user",
      "content": "北京今天的天气怎么样？"
    },
    {
      "type": "function_call",
      "call_id": "call_001",
      "name": "get_weather",
      "arguments": "{\"city\": \"北京\"}"
    },
    {
      "type": "function_call_output",
      "call_id": "call_001",
      "output": "{\"temperature\": 22, \"condition\": \"晴\", \"humidity\": 45}"
    }
  ],
  "tools": [
    {
      "type": "function",
      "function": {
        "name": "get_weather",
        "description": "获取指定城市的天气信息",
        "parameters": {
          "type": "object",
          "properties": {
            "city": { "type": "string" }
          },
          "required": ["city"]
        }
      }
    }
  ]
}
```

### web_search_preview 工具示例

```json
{
  "model": "gpt-4o",
  "input": "OpenAI 最新发布了什么模型？",
  "tools": [
    {
      "type": "web_search_preview"
    }
  ]
}
```

### MCP 工具示例

MCP 工具需要指定 `server_label` 和 `name`:

```json
{
  "model": "gpt-4o",
  "input": "帮我查询用户的订单信息",
  "tools": [
    {
      "type": "mcp",
      "server_label": "order-server",
      "name": "get_order",
      "description": "查询用户的订单详情",
      "parameters": {
        "type": "object",
        "properties": {
          "order_id": { "type": "string" }
        },
        "required": ["order_id"]
      }
    }
  ]
}
```

### namespace 命名空间工具示例

命名空间工具允许将多个工具分组，转换后工具名以 `{namespace}__{tool_name}` 格式呈现:

```json
{
  "tools": [
    {
      "type": "namespace",
      "name": "database",
      "tools": [
        {
          "type": "function",
          "function": {
            "name": "query",
            "description": "执行数据库查询"
          }
        },
        {
          "type": "function",
          "function": {
            "name": "update",
            "description": "更新数据库记录"
          }
        }
      ]
    }
  ]
}
```

转换后将生成 `database__query` 和 `database__update` 两个函数工具。

### Python 完整工具调用示例

```python
import requests
import json

API_URL = "https://your-gateway.com/v1/responses"
HEADERS = {
    "Content-Type": "application/json",
    "Authorization": "Bearer sk-your-api-key-here",
}

# 定义工具
tools = [
    {
        "type": "function",
        "function": {
            "name": "calculate",
            "description": "执行数学计算",
            "parameters": {
                "type": "object",
                "properties": {
                    "expression": {
                        "type": "string",
                        "description": "数学表达式，如 '2 + 3 * 4'"
                    }
                },
                "required": ["expression"]
            }
        }
    }
]

# 第一次请求 - 模型决定调用工具
resp1 = requests.post(API_URL, headers=HEADERS, json={
    "model": "gpt-4o",
    "input": "请计算 (15 * 23) + 42",
    "tools": tools,
}).json()

# 解析工具调用
output = resp1["output"][0]
if output["type"] == "function_call":
    call_id = output["call_id"]
    name = output["name"]
    args = json.loads(output["arguments"])

    # 执行工具（这里模拟计算）
    if name == "calculate":
        result = str(eval(args["expression"]))
    else:
        result = "未知工具"

    # 第二次请求 - 带上工具执行结果
    resp2 = requests.post(API_URL, headers=HEADERS, json={
        "model": "gpt-4o",
        "input": [
            {"role": "user", "content": "请计算 (15 * 23) + 42"},
            {
                "type": "function_call",
                "call_id": call_id,
                "name": name,
                "arguments": output["arguments"],
            },
            {
                "type": "function_call_output",
                "call_id": call_id,
                "output": result,
            },
        ],
        "tools": tools,
    }).json()

    # 获取最终回答
    final_text = resp2["output"][0]["content"][0]["text"]
    print(f"计算结果: {final_text}")
```

---

## 8. 转换策略

### Responses -> Chat Completions 转换

当上游渠道不支持原生 Responses API 时，网关会自动将请求转换为 Chat Completions 格式。转换映射关系:

| Responses 字段 | Chat Completions 字段 | 说明 |
|----------------|----------------------|------|
| `input` (string) | `messages` (user) | 单条用户消息 |
| `input` (array) | `messages` | 结构化消息数组 |
| `instructions` | `messages` (system) | 系统指令转为 system 角色消息 |
| `tools` (function) | `tools` (function) | 函数工具直接映射 |
| `tools` (web_search) | `tools` (_builtin_web_search) | 内置工具转为等效函数 |
| `tools` (mcp) | `tools` (mcp__{server}__{name}) | MCP 工具展开为函数 |
| `tools` (namespace) | `tools` ({ns}__{name}) | 命名空间工具递归展开 |
| `tool_choice` | `tool_choice` | 直接透传 |
| `max_output_tokens` | `max_completion_tokens` | 字段名映射 |
| `text.format` | `response_format` | 格式映射 |
| `reasoning` | `reasoning_effort` | 推理参数映射 |
| `temperature` | `temperature` | 直接透传 |
| `top_p` | `top_p` | 直接透传 |
| `previous_response_id` | (会话历史) | 从 Redis 加载历史消息 |

**不支持的字段**（转换时静默丢弃）:

- `conversation` -- 服务端会话状态
- `context_management` -- 上下文管理
- `include`, `metadata`, `store`, `safety_identifier`
- `prompt_cache_key`, `prompt_cache_retention`, `service_tier`
- `truncation`, `max_tool_calls`, `prompt`

### Chat Completions -> Responses 转换

当上游返回 Chat Completions 格式时，网关自动将其转换为 Responses 格式:

- `choices[].message.content` -> `output[].type="message"` + `content[].type="output_text"`
- `choices[].message.tool_calls` -> `output[].type="function_call"`
- `usage` 字段自动同步到 Responses 格式的 `usage` 结构

### 内置工具映射

当通过 Chat Completions 转换路径时，内置工具会被映射为以下函数名:

| Responses 工具类型 | 映射后的函数名 |
|-------------------|---------------|
| `web_search_preview` / `web_search` | `_builtin_web_search` |
| `code_interpreter` | `_builtin_code_interpreter` |
| `local_shell` / `shell` | `_builtin_shell` |
| `file_search` | `_builtin_file_search` |

网关会在服务端自动执行这些工具，并将结果追加到对话历史中。

---

## 9. 限制和注意事项

### 会话过期

- `previous_response_id` 对应的会话数据存储在 Redis 中，**TTL 为 30 分钟**
- 超过 30 分钟后会话自动过期，使用过期的 `previous_response_id` 会返回 400 错误

### 流式模式限制

- 流式请求不支持内置工具代理执行（`_builtin_*` 工具），工具调用会以 `function_call` 输出项返回客户端
- 流式响应中的 `usage` 信息在 `response.completed` 事件中返回

### 工具调用限制

- 内置工具代理执行的最大迭代次数默认为 **10 次**，可通过管理后台配置
- MCP 工具的 `server_label` 和 `name` 必须只包含字母、数字、连字符、下划线和点号
- 未知的工具类型在转换为 Chat Completions 时会被静默过滤

### 字段过滤

以下字段默认会被过滤（可通过渠道设置 `allow_*` 开关启用）:

| 字段 | 默认行为 | 渠道设置 |
|------|---------|---------|
| `service_tier` | 过滤 | `allow_service_tier` |
| `safety_identifier` | 过滤 | `allow_safety_identifier` |
| `store` | 允许 | `disable_store`（可禁用） |

### 不支持的特性

- `conversation` 字段（服务端会话状态）在 Chat Completions 转换路径下不支持
- `context_management` 字段在 Chat Completions 转换路径下不支持
- `background` 字段（后台运行推理）暂不支持

### 错误处理

当发生错误时，网关返回标准 OpenAI 错误格式。常见的错误码:

| HTTP 状态码 | 错误码 | 说明 |
|------------|--------|------|
| 400 | `invalid_request` | 请求参数错误 |
| 401 | `authentication_error` | 认证失败 |
| 429 | `rate_limit_exceeded` | 请求频率超限 |
| 500 | `server_error` | 服务器内部错误 |

### 多渠道兼容

网关支持 40+ 上游 AI 提供商。不同的提供商对 Responses API 的原生支持程度不同:

- **原生支持**: OpenAI 官方 API、部分兼容渠道
- **自动转换**: 不支持 Responses API 的渠道会自动转换为 Chat Completions 格式
- **策略控制**: 管理员可通过后台配置转换策略，按渠道、模型、规则灵活控制

### 计费

- 每次请求会根据实际 token 使用量进行计费
- 内置工具代理执行产生的额外 token 也会被计入
- Compaction 请求按输入 token 计费
