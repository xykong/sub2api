package service

import (
	"encoding/json"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInjectFunctionCallIDsForClaudeSingleCallResponse(t *testing.T) {
	body := []byte(`{
		"contents": [
			{"role":"model","parts":[{"functionCall":{"name":"read_file","args":{"path":"README.md"}}}]},
			{"role":"user","parts":[{"functionResponse":{"name":"read_file","response":{"content":"ok"}}}]}
		]
	}`)

	updated := injectFunctionIDsForClaude(t, body)
	callID := geminiFunctionCallID(t, updated, 0, 0)
	responseID := geminiFunctionResponseID(t, updated, 1, 0)

	require.NotEmpty(t, callID)
	require.Equal(t, callID, responseID)
}

func TestInjectFunctionCallIDsForClaudeMultipleSameNameCallsUseFIFO(t *testing.T) {
	body := []byte(`{
		"contents": [
			{"role":"model","parts":[
				{"functionCall":{"name":"search","args":{"query":"first"}}},
				{"functionCall":{"name":"search","args":{"query":"second"}}}
			]},
			{"role":"user","parts":[
				{"functionResponse":{"name":"search","response":{"result":"first"}}},
				{"functionResponse":{"name":"search","response":{"result":"second"}}}
			]}
		]
	}`)

	updated := injectFunctionIDsForClaude(t, body)
	firstCallID := geminiFunctionCallID(t, updated, 0, 0)
	secondCallID := geminiFunctionCallID(t, updated, 0, 1)

	require.NotEqual(t, firstCallID, secondCallID)
	require.Equal(t, firstCallID, geminiFunctionResponseID(t, updated, 1, 0))
	require.Equal(t, secondCallID, geminiFunctionResponseID(t, updated, 1, 1))
}

func TestInjectFunctionCallIDsForClaudeExistingIDsPreserved(t *testing.T) {
	body := []byte(`{
		"contents": [
			{"role":"model","parts":[{"functionCall":{"name":"read_file","id":"toolu_existing_call","args":{}}}]},
			{"role":"user","parts":[{"functionResponse":{"name":"read_file","id":"toolu_existing_response","response":{}}}]}
		]
	}`)

	updated := injectFunctionIDsForClaude(t, body)

	require.Equal(t, "toolu_existing_call", geminiFunctionCallID(t, updated, 0, 0))
	require.Equal(t, "toolu_existing_response", geminiFunctionResponseID(t, updated, 1, 0))
}

func TestInjectFunctionCallIDsForClaudeMixedExistingAndMissingIDs(t *testing.T) {
	body := []byte(`{
		"contents": [
			{"role":"model","parts":[
				{"functionCall":{"name":"lookup","id":"toolu_known","args":{"item":"known"}}},
				{"functionCall":{"name":"search","args":{"item":"missing"}}}
			]},
			{"role":"user","parts":[
				{"functionResponse":{"name":"lookup","id":"toolu_response_known","response":{"item":"known"}}},
				{"functionResponse":{"name":"search","response":{"item":"missing"}}}
			]}
		]
	}`)

	updated := injectFunctionIDsForClaude(t, body)
	generatedCallID := geminiFunctionCallID(t, updated, 0, 1)

	require.Equal(t, "toolu_known", geminiFunctionCallID(t, updated, 0, 0))
	require.Equal(t, "toolu_response_known", geminiFunctionResponseID(t, updated, 1, 0))
	require.NotEmpty(t, generatedCallID)
	require.Equal(t, generatedCallID, geminiFunctionResponseID(t, updated, 1, 1))
}

func TestInjectFunctionCallIDsForClaudePlainTextConversationUnchanged(t *testing.T) {
	body := []byte(`{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}`)

	updated := injectFunctionIDsForClaude(t, body)

	require.JSONEq(t, string(body), string(mustMarshalJSON(t, updated)))
}

func TestInjectFunctionCallIDsForClaudeOrphanResponseLeftWithoutID(t *testing.T) {
	body := []byte(`{
		"contents": [
			{"role":"user","parts":[{"functionResponse":{"name":"missing_call","response":{"ok":true}}}]}
		]
	}`)

	updated := injectFunctionIDsForClaude(t, body)
	response := geminiFunctionResponse(t, updated, 0, 0)

	require.NotContains(t, response, "id")
}

func TestInjectFunctionCallIDsForClaudeDeterministic(t *testing.T) {
	body := []byte(`{
		"contents": [
			{"role":"model","parts":[{"functionCall":{"name":"read_file","args":{"path":"README.md"}}}]},
			{"role":"user","parts":[{"functionResponse":{"name":"read_file","response":{"content":"ok"}}}]}
		]
	}`)

	first, err := injectFunctionCallIDsForClaude(body)
	require.NoError(t, err)
	second, err := injectFunctionCallIDsForClaude(body)
	require.NoError(t, err)

	require.JSONEq(t, string(first), string(second))
}

func TestInjectFunctionCallIDsForClaudeIDFormat(t *testing.T) {
	body := []byte(`{
		"contents": [
			{"role":"model","parts":[{"functionCall":{"name":"read_file","args":{}}}]}
		]
	}`)

	updated := injectFunctionIDsForClaude(t, body)
	callID := geminiFunctionCallID(t, updated, 0, 0)

	require.Regexp(t, regexp.MustCompile(`^toolu_[a-z0-9_]+$`), callID)
	require.Len(t, callID, len("toolu_")+24)
}

func TestInjectFunctionCallIDsForClaudeSnakeCaseKeys(t *testing.T) {
	body := []byte(`{
		"contents": [
			{"role":"model","parts":[{"function_call":{"name":"get_weather","args":{"location":"Tokyo"}}}]},
			{"role":"user","parts":[{"function_response":{"name":"get_weather","response":{"temp":22}}}]}
		]
	}`)

	updated := injectFunctionIDsForClaude(t, body)

	callID := geminiPartFieldAnyCase(t, updated, 0, 0, "functionCall", "function_call")
	responseID := geminiPartFieldAnyCase(t, updated, 1, 0, "functionResponse", "function_response")

	require.NotEmpty(t, callID)
	require.Equal(t, callID, responseID)
}

func injectFunctionIDsForClaude(t *testing.T, body []byte) map[string]any {
	t.Helper()

	updatedBody, err := injectFunctionCallIDsForClaude(body)
	require.NoError(t, err)

	var updated map[string]any
	require.NoError(t, json.Unmarshal(updatedBody, &updated))
	return updated
}

func geminiFunctionCallID(t *testing.T, request map[string]any, contentIndex, partIndex int) string {
	t.Helper()
	functionCall := geminiPartField(t, request, contentIndex, partIndex, "functionCall")
	id, _ := functionCall["id"].(string)
	return id
}

func geminiFunctionResponseID(t *testing.T, request map[string]any, contentIndex, partIndex int) string {
	t.Helper()
	functionResponse := geminiFunctionResponse(t, request, contentIndex, partIndex)
	id, _ := functionResponse["id"].(string)
	return id
}

func geminiFunctionResponse(t *testing.T, request map[string]any, contentIndex, partIndex int) map[string]any {
	t.Helper()
	return geminiPartField(t, request, contentIndex, partIndex, "functionResponse")
}

func geminiPartField(t *testing.T, request map[string]any, contentIndex, partIndex int, field string) map[string]any {
	t.Helper()

	contents, ok := request["contents"].([]any)
	require.True(t, ok)
	require.Greater(t, len(contents), contentIndex)

	content, ok := contents[contentIndex].(map[string]any)
	require.True(t, ok)
	parts, ok := content["parts"].([]any)
	require.True(t, ok)
	require.Greater(t, len(parts), partIndex)

	part, ok := parts[partIndex].(map[string]any)
	require.True(t, ok)
	value, ok := part[field].(map[string]any)
	require.True(t, ok)
	return value
}

func geminiPartFieldAnyCase(t *testing.T, request map[string]any, contentIndex, partIndex int, keys ...string) string {
	t.Helper()

	contents, ok := request["contents"].([]any)
	require.True(t, ok)
	require.Greater(t, len(contents), contentIndex)

	content, ok := contents[contentIndex].(map[string]any)
	require.True(t, ok)
	parts, ok := content["parts"].([]any)
	require.True(t, ok)
	require.Greater(t, len(parts), partIndex)

	part, ok := parts[partIndex].(map[string]any)
	require.True(t, ok)

	for _, key := range keys {
		if v, ok := part[key].(map[string]any); ok {
			id, _ := v["id"].(string)
			return id
		}
	}
	t.Fatalf("no matching field found in part for keys %v", keys)
	return ""
}

func mustMarshalJSON(t *testing.T, request map[string]any) []byte {
	t.Helper()
	body, err := json.Marshal(request)
	require.NoError(t, err)
	return body
}
