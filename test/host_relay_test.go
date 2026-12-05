// Injected into the pinned host's providerplugin package by test-host.sh.
package providerplugin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// rc.52 added optional feature toggles to this host-side factory.
func kiroRelayConfig(t *testing.T, factory any, config []byte) *dto.AdvancedCustomConfig {
	t.Helper()
	switch build := factory.(type) {
	case func([]byte) *dto.AdvancedCustomConfig:
		return build(config)
	case func([]byte, map[string]bool) *dto.AdvancedCustomConfig:
		return build(config, nil)
	default:
		t.Fatalf("unknown host ChannelRelayConfig signature %T", factory)
		return nil
	}
}

// Exercises real host request conversion, AWS framing, plugin conversion,
// final client protocol conversion and token accounting. No network or DB.
func TestKiro4NewAPIRelay(t *testing.T) {
	source, err := os.ReadFile(os.Getenv("KIRO_PLUGIN_FILE"))
	require.NoError(t, err)
	plugin, err := jsplugin.CompilePlugin(string(source), jsplugin.Options{})
	require.NoError(t, err)
	oldTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = oldTimeout })
	config := plugin.ChannelConfigFor(json.RawMessage(`{"credentialType":"api_key"}`))
	for _, base := range []string{
		"https://management.us-east-1.kiro.dev", "https://management.eu-central-1.kiro.dev",
		"https://q.us-east-1.amazonaws.com", "https://q.eu-central-1.amazonaws.com",
	} {
		for _, path := range []string{"/v1/messages", "/v1/chat/completions", "/v1/responses"} {
			for _, stream := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s%s/stream=%v", base, path, stream), func(t *testing.T) {
					format := types.RelayFormatOpenAI
					if path == "/v1/messages" {
						format = types.RelayFormatClaude
					}
					if path == "/v1/responses" {
						format = types.RelayFormatOpenAIResponses
					}
					info := &relaycommon.RelayInfo{RelayFormat: format, RelayMode: relayconstant.RelayModeChatCompletions, RequestURLPath: path, OriginModelName: "grok-4.7", IsStream: stream, DisablePing: true, ShouldIncludeUsage: true, ClaudeConvertInfo: &relaycommon.ClaudeConvertInfo{LastMessagesType: relaycommon.LastMessageTypeNone}, ChannelMeta: &relaycommon.ChannelMeta{ApiKey: "fixture-key", ChannelType: constant.ChannelTypeTaskPlugin, ChannelBaseUrl: base, UpstreamModelName: "grok-4.7", ChannelOtherSettings: dto.ChannelOtherSettings{AdvancedCustom: kiroRelayConfig(t, plugin.Meta.ChannelRelayConfig, config), PluginConfig: config}}}
					recorder := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(recorder)
					c.Request = httptest.NewRequest(http.MethodPost, path, nil)
					adaptor := &Adaptor{plugin: plugin, config: config}
					adaptor.Init(info)
					var converted any
					effort := "high"
					if path != "/v1/messages" {
						switch base {
						case "https://management.us-east-1.kiro.dev":
							effort = ""
						case "https://q.eu-central-1.amazonaws.com":
							effort = "none"
						}
					}
					switch path {
					case "/v1/messages":
						var request dto.ClaudeRequest
						require.NoError(t, json.Unmarshal([]byte(`{"model":"grok-4.7","max_tokens":100,
							"messages":[{"role":"user","content":"find it"},
							{"role":"assistant","content":[{"type":"tool_use","id":"mcp:search/1","name":"ToolSearch","input":{}}]},
							{"role":"user","content":[{"type":"tool_result","tool_use_id":"mcp:search/1","content":[{"type":"tool_reference","tool_name":"Read"}]}]}],
							"tools":[{"name":"Read","input_schema":{"type":"object","properties":{}}}],
							"thinking":{"type":"enabled","budget_tokens":20000}}`), &request))
						request.Stream = &stream
						converted, err = adaptor.ConvertClaudeRequest(c, info, &request)
					case "/v1/chat/completions":
						var request dto.GeneralOpenAIRequest
						require.NoError(t, json.Unmarshal([]byte(`{"model":"grok-4.7","messages":[{"role":"user","content":"hello"}]}`), &request))
						request.ReasoningEffort = effort
						request.Stream = &stream
						converted, err = adaptor.ConvertOpenAIRequest(c, info, &request)
					case "/v1/responses":
						var request dto.OpenAIResponsesRequest
						payload := `{"model":"grok-4.7","input":"hello"}`
						if effort != "" {
							payload = fmt.Sprintf(`{"model":"grok-4.7","input":"hello","reasoning":{"effort":%q}}`, effort)
						}
						require.NoError(t, json.Unmarshal([]byte(payload), &request))
						request.Stream = &stream
						converted, err = adaptor.ConvertOpenAIResponsesRequest(c, info, request)
					}
					require.NoError(t, err)
					wire, err := json.Marshal(converted)
					require.NoError(t, err)
					hc := jsplugin.HookContext{BaseURL: info.ChannelBaseUrl, Path: path, Config: config}
					first, err := plugin.CallConvertRequest(context.Background(), hc, jsplugin.ConvertInput{Body: wire, Model: info.UpstreamModelName, Stream: stream})
					require.NoError(t, err)
					if effort == "high" {
						assert.Contains(t, string(first.Body), `"effort":"high"`, string(wire))
					}
					if path == "/v1/messages" {
						// Verify the host's Claude DTO and converter preserve a nested
						// reference, and the JS runtime hashes both ends of the pair.
						state := gjson.GetBytes(first.Body, "conversationState")
						expectedID := "toolu_" + fmt.Sprintf("%x", sha256.Sum256([]byte("mcp:search/1")))[:58]
						assert.Equal(t, expectedID, state.Get("history.1.assistantResponseMessage.toolUses.0.toolUseId").String())
						result := state.Get("currentMessage.userInputMessage.userInputMessageContext.toolResults.0")
						assert.Equal(t, expectedID, result.Get("toolUseId").String())
						assert.JSONEq(t, `[{"type":"tool_reference","tool_name":"Read"}]`, result.Get("content").Raw)
					}
					expectedURL := strings.Replace(base, "https://management.", "https://runtime.", 1) + "/generateAssistantResponse"
					require.Equal(t, expectedURL, first.URL)
					require.NoError(t, jsplugin.ValidateRequestURL(first.URL, base, plugin.Meta.AllowedHosts))
					adaptor.useTarget(first.Path, first.URL)
					actualURL, err := adaptor.GetRequestURL(info)
					require.NoError(t, err)
					assert.Equal(t, expectedURL, actualURL)
					var frames bytes.Buffer
					for _, event := range [][2]string{
						{"reasoningContentEvent", `{"text":"fixture-private-plan","signature":"fixture-signature"}`},
						{"assistantResponseEvent", `{"content":"answer"}`},
						{"toolUseEvent", `{"toolUseId":"a","name":"read","input":"{\"path\":"}`},
						{"toolUseEvent", `{"toolUseId":"b","name":"write","input":"{}","stop":true}`},
						{"toolUseEvent", `{"toolUseId":"a","input":"\"file.txt\"}","stop":true}`},
						{"metadataEvent", `{"tokenUsage":{"uncachedInputTokens":10,"outputTokens":7,"cacheReadInputTokens":20,"cacheWriteInputTokens":3},"stopReason":"TOOL_USE"}`},
					} {
						frames.Write(eventStreamMessage([][2]string{{":message-type", "event"}, {":event-type", event[0]}}, event[1]))
					}
					outcome, err := adaptor.readStep(c, info, &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {eventStreamContentType}}, Body: io.NopCloser(&frames)}, first, first.State, true)
					require.NoError(t, err)
					require.Equal(t, 200, outcome.response.StatusCode)
					usage, apiErr := adaptor.DoResponse(c, outcome.response, info)
					require.Nil(t, apiErr)
					body := recorder.Body.String()
					if effort == "none" || (effort == "" && !stream) {
						assert.NotContains(t, body, "fixture-private-plan")
					} else {
						assert.Contains(t, body, "fixture-private-plan")
					}
					assert.Contains(t, body, "answer")
					assert.Contains(t, body, "read")
					assert.Contains(t, body, "write")
					assert.Contains(t, body, "file.txt")
					counts := usage.(*dto.Usage)
					// The host keeps Anthropic uncached input separately for billing;
					// OpenAI's prompt count includes cache reads and writes.
					prompt := 10
					if path != "/v1/messages" {
						prompt = 33
					}
					assert.Equal(t, prompt, counts.PromptTokens, body)
					details := &counts.PromptTokensDetails
					if path == "/v1/responses" {
						details = counts.InputTokensDetails
					}
					require.NotNil(t, details)
					assert.Equal(t, 20, details.CachedTokens, body)
					assert.Equal(t, 3, details.CacheCreationTokensTotal(), body)
					assert.Equal(t, 7, counts.CompletionTokens, body)
					if stream {
						marker := "[DONE]"
						if path == "/v1/messages" {
							marker = "message_stop"
						}
						if path == "/v1/responses" {
							marker = "response.completed"
						}
						assert.Contains(t, body, marker)
					} else {
						var decoded map[string]any
						require.NoError(t, json.Unmarshal([]byte(body), &decoded))
						if path == "/v1/messages" {
							assert.Equal(t, "message", decoded["type"])
						} else if path == "/v1/chat/completions" {
							assert.Equal(t, "chat.completion", decoded["object"])
						} else {
							assert.Equal(t, "response", decoded["object"])
						}
					}
				})
			}
		}
	}
	testKiroManagementDomains(t, plugin, config)
}

// Management goes through the real host entry points, including the first
// model fetch that bypasses convertRequest and all signed follow-up requests.
func testKiroManagementDomains(t *testing.T, plugin *jsplugin.LoadedPlugin, config json.RawMessage) {
	for _, pair := range [][2]string{
		{"management.us-east-1.kiro.dev", "management.eu-central-1.kiro.dev"},
		{"management.eu-central-1.kiro.dev", "management.us-east-1.kiro.dev"},
		{"q.us-east-1.amazonaws.com", "q.eu-central-1.amazonaws.com"},
		{"q.eu-central-1.amazonaws.com", "q.us-east-1.amazonaws.com"},
	} {
		t.Run("management/"+pair[0], func(t *testing.T) {
			info := &relaycommon.RelayInfo{RequestURLPath: "/v1/models", ChannelMeta: &relaycommon.ChannelMeta{
				ApiKey: "fixture-key", ChannelType: constant.ChannelTypeTaskPlugin, ChannelBaseUrl: "https://" + pair[0],
				ChannelOtherSettings: dto.ChannelOtherSettings{AdvancedCustom: kiroRelayConfig(t, plugin.Meta.ChannelRelayConfig, config), PluginConfig: config},
			}}
			var requests []string
			client := ManagementClient{
				Override: func(http.Header, string) error { return nil },
				Send: func(r *http.Request) (*http.Response, error) {
					requests = append(requests, r.URL.String())
					require.Equal(t, http.MethodGet, r.Method)
					require.Equal(t, "Bearer fixture-key", r.Header.Get("Authorization"))
					require.Equal(t, "API_KEY", r.Header.Get("tokentype"))
					require.Contains(t, []string{pair[0], pair[1]}, r.URL.Host)
					wantVersion := "1.6.42"
					if r.URL.Path == "/getUsageLimits" && len(requests) == 1 {
						wantVersion = "0.9.2"
					}
					for _, header := range []string{"User-Agent", "x-amz-user-agent"} {
						require.Contains(t, r.Header.Get(header), "KiroIDE-"+wantVersion+"-")
					}
					status, body := http.StatusOK, ""
					switch {
					case r.URL.Path == "/getUsageLimits" && len(requests) == 1:
						status, body = http.StatusForbidden, `{"reason":"FEATURE_NOT_SUPPORTED"}`
					case r.URL.Host == pair[0]:
						status, body = http.StatusForbidden, "Forbidden"
					case r.URL.Path == "/ListAvailableModels" && r.URL.Query().Get("nextToken") == "":
						body = `{"models":null,"nextToken":"page/2"}`
					case r.URL.Path == "/ListAvailableModels":
						require.Equal(t, "page/2", r.URL.Query().Get("nextToken"))
						body = `{"models":[{"modelId":"auto"}]}`
					case r.URL.Path == "/getUsageLimits":
						body = `{"usageBreakdownList":[{"currentUsageWithPrecision":1.25,"usageLimitWithPrecision":500,"bonuses":null}]}`
					default:
						t.Fatalf("unexpected management path %s", r.URL.Path)
					}
					return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
				},
			}
			models, err := FetchModelList(context.Background(), plugin, info, client)
			require.NoError(t, err)
			assert.Contains(t, string(models), `"id":"auto"`)
			require.Len(t, requests, 3)
			first, err := url.Parse(requests[0])
			require.NoError(t, err)
			assert.Equal(t, pair[0], first.Host)
			assert.Equal(t, "/ListAvailableModels", first.Path)
			requests = nil
			balance, err := QueryBalance(context.Background(), plugin, info, client)
			require.NoError(t, err)
			require.Len(t, balance.Windows, 1)
			assert.Equal(t, 1.25, balance.Windows[0].Used)
			require.Len(t, requests, 3)
			require.Equal(t, requests[0], requests[1])
			first, err = url.Parse(requests[0])
			require.NoError(t, err)
			assert.Equal(t, pair[0], first.Host)
			assert.Equal(t, "/getUsageLimits", first.Path)
		})
	}
}
