package proxy

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"testing"
)

// absentUsageCounts returns the known counts of one provider response.
func absentUsageCounts(t *testing.T, codec, body string) (map[string]string, map[string]journalUnknownReason) {
	t.Helper()
	evidence, terminal := newTextJournalMeter(codec).observe([]byte(body), http.StatusOK, "attempt-absent-usage", ratingTestAcceptanceTime())
	if !terminal {
		t.Fatal("completed response stayed pending")
	}
	known, unknown := map[string]string{}, map[string]journalUnknownReason{}
	for _, quantity := range evidence.Quantities {
		if quantity.UnknownReason != "" {
			unknown[quantity.Dimension] = quantity.UnknownReason
		} else {
			known[quantity.Dimension] = quantity.Value
		}
	}
	return known, unknown
}

func TestHostedTextMeterReadsOmittedZeroCounts(t *testing.T) {
	for _, scenario := range []struct {
		name, codec, usage string
		want               map[string]string
	}{
		{"vertex without cache or tools", CatalogProtocolVertexGenerateContent, `{"promptTokenCount":8,"candidatesTokenCount":1,"totalTokenCount":131,"trafficType":"ON_DEMAND","promptTokensDetails":[{"modality":"TEXT","tokenCount":8}],"candidatesTokensDetails":[{"modality":"TEXT","tokenCount":1}],"thoughtsTokenCount":122}`,
			map[string]string{"input_tokens": "8", "output_tokens": "1", "reasoning_tokens": "122", "cache_read_tokens": "0", "tool_input_tokens": "0"}},
		{"vertex without thoughts", CatalogProtocolVertexGenerateContent, `{"promptTokenCount":8,"candidatesTokenCount":1,"totalTokenCount":9}`,
			map[string]string{"input_tokens": "8", "output_tokens": "1", "reasoning_tokens": "0", "cache_read_tokens": "0", "tool_input_tokens": "0"}},
		{"vertex without visible output", CatalogProtocolVertexGenerateContent, `{"promptTokenCount":8,"thoughtsTokenCount":92,"totalTokenCount":100}`,
			map[string]string{"input_tokens": "8", "output_tokens": "0", "reasoning_tokens": "92", "cache_read_tokens": "0", "tool_input_tokens": "0"}},
		{"vertex with cache", CatalogProtocolVertexGenerateContent, `{"promptTokenCount":8,"candidatesTokenCount":1,"totalTokenCount":9,"cachedContentTokenCount":5}`,
			map[string]string{"input_tokens": "8", "cache_read_tokens": "5", "tool_input_tokens": "0"}},
		{"kimi cache write only", CatalogProtocolOpenAIChatCompletions, `{"completion_tokens":112,"prompt_tokens":373,"total_tokens":485,"completion_tokens_details":{"reasoning_tokens":90},"prompt_tokens_details":{"cache_write_tokens":256}}`,
			map[string]string{"input_tokens": "373", "output_tokens": "112", "cache_read_tokens": "0", "reasoning_tokens": "90"}},
		{"chat completions without details", CatalogProtocolOpenAIChatCompletions, `{"prompt_tokens":8,"completion_tokens":5,"total_tokens":13}`,
			map[string]string{"input_tokens": "8", "output_tokens": "5", "cache_read_tokens": "0"}},
		{"chat completions with null details", CatalogProtocolOpenAIChatCompletions, `{"prompt_tokens":8,"completion_tokens":5,"total_tokens":13,"prompt_tokens_details":null}`,
			map[string]string{"cache_read_tokens": "0"}},
		{"kimi top-level cache read", CatalogProtocolOpenAIChatCompletions, `{"prompt_tokens":8,"completion_tokens":5,"total_tokens":13,"cached_tokens":4}`,
			map[string]string{"input_tokens": "8", "cache_read_tokens": "4"}},
		{"kimi repeated cache read", CatalogProtocolOpenAIChatCompletions, `{"prompt_tokens":8,"completion_tokens":5,"total_tokens":13,"cached_tokens":4,"prompt_tokens_details":{"cached_tokens":4}}`,
			map[string]string{"input_tokens": "8", "cache_read_tokens": "4"}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			known, unknown := absentUsageCounts(t, scenario.codec, absentUsageBody(scenario.codec, scenario.usage))
			for dimension, want := range scenario.want {
				if known[dimension] != want {
					t.Errorf("%s=%q want=%q unknown=%v", dimension, known[dimension], want, unknown)
				}
			}
		})
	}
}

func TestHostedTextMeterKeepsUnprovenCountsUnknown(t *testing.T) {
	for _, scenario := range []struct {
		name, codec, usage string
		dimensions         []string
	}{
		{"vertex without total", CatalogProtocolVertexGenerateContent, `{"promptTokenCount":8,"candidatesTokenCount":1}`, []string{"cache_read_tokens", "tool_input_tokens", "reasoning_tokens"}},
		{"vertex total has other tokens", CatalogProtocolVertexGenerateContent, `{"promptTokenCount":8,"candidatesTokenCount":1,"totalTokenCount":20}`, []string{"cache_read_tokens", "tool_input_tokens", "reasoning_tokens"}},
		{"vertex malformed total", CatalogProtocolVertexGenerateContent, `{"promptTokenCount":8,"candidatesTokenCount":1,"totalTokenCount":"9"}`, []string{"cache_read_tokens", "tool_input_tokens"}},
		{"vertex cache details without count", CatalogProtocolVertexGenerateContent, `{"promptTokenCount":8,"candidatesTokenCount":1,"totalTokenCount":9,"cacheTokensDetails":[{"modality":"TEXT","tokenCount":5}]}`, []string{"cache_read_tokens"}},
		{"vertex null cache count", CatalogProtocolVertexGenerateContent, `{"promptTokenCount":8,"candidatesTokenCount":1,"totalTokenCount":9,"cachedContentTokenCount":null}`, []string{"cache_read_tokens"}},
		{"vertex without input", CatalogProtocolVertexGenerateContent, `{"candidatesTokenCount":1,"totalTokenCount":1}`, []string{"input_tokens", "cache_read_tokens"}},
		{"vertex without usage", CatalogProtocolVertexGenerateContent, `{}`, []string{"input_tokens", "output_tokens", "cache_read_tokens"}},
		{"chat completions without input", CatalogProtocolOpenAIChatCompletions, `{"completion_tokens":5}`, []string{"input_tokens", "cache_read_tokens"}},
		{"chat completions without output", CatalogProtocolOpenAIChatCompletions, `{"prompt_tokens":8}`, []string{"output_tokens"}},
		{"chat completions null cache count", CatalogProtocolOpenAIChatCompletions, `{"prompt_tokens":8,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":null}}`, []string{"cache_read_tokens"}},
		{"chat completions malformed top-level cache", CatalogProtocolOpenAIChatCompletions, `{"prompt_tokens":8,"completion_tokens":5,"cached_tokens":"4"}`, []string{"cache_read_tokens"}},
		{"chat completions contradictory cache counts", CatalogProtocolOpenAIChatCompletions, `{"prompt_tokens":8,"completion_tokens":5,"cached_tokens":4,"prompt_tokens_details":{"cached_tokens":2}}`, []string{"cache_read_tokens"}},
		{"responses without cache count", CatalogProtocolOpenAIResponses, `{"input_tokens":8,"output_tokens":5}`, []string{"cache_read_tokens"}},
		{"anthropic without cache count", CatalogProtocolAnthropicMessages, `{"input_tokens":8,"output_tokens":5}`, []string{"cache_read_tokens", "cache_write_tokens"}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			known, unknown := absentUsageCounts(t, scenario.codec, absentUsageBody(scenario.codec, scenario.usage))
			for _, dimension := range scenario.dimensions {
				if unknown[dimension] == "" {
					t.Errorf("%s=%q without proof", dimension, known[dimension])
				}
			}
		})
	}
}

func absentUsageBody(codec, usage string) string {
	field := "usage"
	if codec == CatalogProtocolVertexGenerateContent {
		field = "usageMetadata"
	}
	return `{"` + field + `":` + usage + `}`
}

// Every retained live Vertex response must produce a complete set of counts.
func TestHostedTextMeterReadsRetainedVertexResponses(t *testing.T) {
	for _, name := range []string{"vertex-gemini-2026-09-07.json", "gemini-vertex-capacity-2026-09-08-session-2.json"} {
		t.Run(name, func(t *testing.T) {
			encoded, err := os.ReadFile("../../docs/evidence/" + name)
			if err != nil {
				t.Fatal(err)
			}
			var evidence any
			if err := json.Unmarshal(encoded, &evidence); err != nil {
				t.Fatal(err)
			}
			responses := retainedVertexUsage(evidence)
			if len(responses) == 0 {
				t.Fatal("retained evidence has no usage")
			}
			for _, usage := range responses {
				body, err := json.Marshal(map[string]any{"usageMetadata": usage})
				if err != nil {
					t.Fatal(err)
				}
				known, unknown := absentUsageCounts(t, CatalogProtocolVertexGenerateContent, string(body))
				for _, dimension := range []string{"input_tokens", "output_tokens", "cache_read_tokens", "tool_input_tokens", "reasoning_tokens"} {
					if known[dimension] == "" {
						t.Fatalf("usage=%s unknown=%v", body, unknown)
					}
				}
			}
		})
	}
}

func retainedVertexUsage(value any) []map[string]any {
	found := []map[string]any{}
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			found = append(found, retainedVertexUsage(item)...)
		}
	case map[string]any:
		if _, usage := typed["promptTokenCount"]; usage {
			return []map[string]any{typed}
		}
		names := make([]string, 0, len(typed))
		for name := range typed {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			found = append(found, retainedVertexUsage(typed[name])...)
		}
	}
	return found
}
