package llmwire_test

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	mgv1 "vantaloom.dev/proto/gen/vantaloom/plugins/model_gateway/v1"
	"vantaloom.dev/sdk/go/llmwire"
)

func TestReadSSEStreamLargeFrameAndLF(t *testing.T) {
	bigText := strings.Repeat("x", 150*1024) // > 64KiB bufio.Scanner limit
	rawSSE := ": keep-alive\r\nevent: content_block_delta\r\ndata: " + bigText + "\r\n\r\ndata: [DONE]\n\n"

	var got []string
	err := llmwire.ReadSSEStream(strings.NewReader(rawSSE), 1<<20, func(ev string, data []byte) error {
		got = append(got, ev+"|"+string(data))
		return nil
	})
	if err != nil {
		t.Fatalf("ReadSSEStream failed: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 events, got %d", len(got))
	}
	if got[0] != "content_block_delta|"+bigText {
		t.Fatalf("unexpected large SSE event len=%d", len(got[0]))
	}
	if got[1] != "|[DONE]" {
		t.Fatalf("unexpected terminal event: %q", got[1])
	}

	if norm := llmwire.NormalizeLF("a\r\nb\rc\n"); norm != "a\nb\nc\n" {
		t.Fatalf("NormalizeLF mismatch: %q", norm)
	}
	h := make(http.Header)
	h.Set("Retry-After-Ms", "1250")
	if ms := llmwire.ParseRetryAfterMs(h); ms != 1250 {
		t.Fatalf("expected 1250ms, got %d", ms)
	}
}

func TestZstdRoundTrip(t *testing.T) {
	src := bytes.Repeat([]byte(`{"type":"choice","criteria":{"a":"1","b":"2"}}`), 64)
	comp, err := llmwire.CompressZstd(src)
	if err != nil {
		t.Fatalf("CompressZstd: %v", err)
	}
	if len(comp) >= len(src) {
		t.Fatalf("expected zstd compression shrink: %d >= %d", len(comp), len(src))
	}
	dec, err := llmwire.DecompressZstd(comp, 1<<20)
	if err != nil {
		t.Fatalf("DecompressZstd: %v", err)
	}
	if !bytes.Equal(dec, src) {
		t.Fatalf("round-trip mismatch")
	}
}

func TestThinkTagParserSplitBoundariesAndTruncation(t *testing.T) {
	var p llmwire.ThinkTagParser
	chunks := []string{"  <thi", "nk>\nStep 1: check ", "bounds.</th", "ink>\n\nFinal answer!"}
	var thinkOut, textOut strings.Builder
	for _, c := range chunks {
		th, tx := p.Feed(c)
		thinkOut.WriteString(th)
		textOut.WriteString(tx)
	}
	fTh, fTx := p.Flush()
	thinkOut.WriteString(fTh)
	textOut.WriteString(fTx)

	if thinkOut.String() != "Step 1: check bounds." {
		t.Fatalf("think mismatch: %q", thinkOut.String())
	}
	if textOut.String() != "Final answer!" {
		t.Fatalf("text mismatch: %q", textOut.String())
	}

	// Truncated stream inside <thinking> must recover buffered thoughts on Flush
	var pTrunc llmwire.ThinkTagParser
	th1, tx1 := pTrunc.Feed("<thinking>Partial chain of </thi")
	th2, tx2 := pTrunc.Flush()
	if th1+th2 != "Partial chain of </thi" || tx1+tx2 != "" {
		t.Fatalf("truncated think recovery failed: think=%q text=%q", th1+th2, tx1+tx2)
	}
}

func TestToolArgumentsAndLoneSurrogates(t *testing.T) {
	// Valid emoji surrogate pair preserved; lone `\ud83d` healed to `\ufffd`
	in := `{"ok":"\ud83d\ude00","broken":"\ud83d"}`
	got := llmwire.WireSafeToolArguments(in)
	if !strings.Contains(got, `\ud83d\ude00`) || !strings.Contains(got, `\ufffd`) {
		t.Fatalf("surrogate healing unexpected: %s", got)
	}

	// Concatenated JSON objects repaired
	concat := `{"a":1}{"b":"two"}`
	rep := llmwire.WireSafeToolArguments(concat)
	if !strings.Contains(rep, `"a":1`) || !strings.Contains(rep, `"b":"two"`) {
		t.Fatalf("concatenated JSON repair failed: %s", rep)
	}

	// ToolCallAccumulator `.delta` + `.done` authoritative replacement (no double append!)
	var acc llmwire.ToolCallAccumulator
	acc.MergeDelta(0, "call_1", "fc_1", "run_cmd", `{"cmd":"ec`, false, "sig_1", "")
	acc.MergeDelta(0, "", "", "", `ho hi"}`, false, "", "")
	item, suffix := acc.CompleteAt(0, "call_1", "fc_1", "run_cmd", `{"cmd":"echo hi"}`, false)
	if suffix != "" {
		t.Fatalf("expected empty suffix after complete deltas, got %q", suffix)
	}
	if item.Arguments() != `{"cmd":"echo hi"}` {
		t.Fatalf("CompleteAt double-appended: %s", item.Arguments())
	}
}

func TestSanitizeCanonicalTranscriptAndLearner(t *testing.T) {
	msgs := []*mgv1.CanonicalMessage{
		// Orphan tool result should be dropped
		{
			Role: mgv1.CanonicalRole_CANONICAL_ROLE_TOOL,
			Blocks: []*mgv1.CanonicalContentBlock{
				{Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TOOL_RESULT, ToolCallId: "orphan_1", Text: "stale"},
			},
		},
		{
			Role: mgv1.CanonicalRole_CANONICAL_ROLE_USER,
			Blocks: []*mgv1.CanonicalContentBlock{
				{Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TEXT, Text: "Run two tools"},
			},
		},
		{
			Role: mgv1.CanonicalRole_CANONICAL_ROLE_ASSISTANT,
			Blocks: []*mgv1.CanonicalContentBlock{
				{
					Kind:          mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_REDACTED_THINKING,
					RedactedData:  "enc_foreign",
					SummaryTexts:  []string{"Summary kept"},
					SourceRouteId: "route-a",
				},
				{
					Kind:          mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TOOL_USE,
					ToolCallId:    "functions.bash:0",
					ToolName:      "bash",
					ArgumentsJson: "",
				},
				{
					Kind:          mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TOOL_USE,
					ToolCallId:    "dangling_2",
					ToolName:      "read",
					ArgumentsJson: `{"p":"a"}`,
				},
			},
		},
		// Only answers the first tool call; second tool call is dangling before trailing assistant prefill!
		{
			Role: mgv1.CanonicalRole_CANONICAL_ROLE_USER,
			Blocks: []*mgv1.CanonicalContentBlock{
				{Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TEXT, Text: "Also check status"},
				{Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TOOL_RESULT, ToolCallId: "functions.bash:0", Text: "ok"},
			},
		},
		{
			Role: mgv1.CanonicalRole_CANONICAL_ROLE_ASSISTANT,
			Blocks: []*mgv1.CanonicalContentBlock{
				{Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TEXT, Text: "{"},
			},
			Prefill: true,
		},
	}

	cleaned := llmwire.SanitizeCanonicalTranscript(msgs, llmwire.SanitizeOptions{
		ToolIDPrefix:             "toolu_",
		MergeConsecutiveUser:     true,
		DisallowAssistantPrefill: true,
		ActiveRouteID:            "route-b",
	})

	// Last message must be rewritten to USER continuation reminder (DisallowAssistantPrefill)
	if cleaned[len(cleaned)-1].GetRole() != mgv1.CanonicalRole_CANONICAL_ROLE_USER {
		t.Fatalf("expected trailing assistant prefill to be followed by USER reminder, got %v", cleaned[len(cleaned)-1].GetRole())
	}
	// Foreign encrypted reasoning downgraded to readable summary thinking block
	assistantBlocks := cleaned[1].GetBlocks()
	if assistantBlocks[0].GetKind() != mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_THINKING || assistantBlocks[0].GetRedactedData() != "" {
		t.Fatalf("expected foreign encrypted reasoning stripped to summary, got %+v", assistantBlocks[0])
	}
	// Tool call ID sanitized from `functions.bash:0` -> `functions_bash_0` and empty args -> `{}`
	if assistantBlocks[1].GetToolCallId() != "functions_bash_0" || assistantBlocks[1].GetArgumentsJson() != "{}" {
		t.Fatalf("unexpected sanitized tool use: %+v", assistantBlocks[1])
	}

	// CapabilityLearner self-healing checks
	learner := llmwire.NewCapabilityLearner()
	if !learner.LearnFromHTTP400("r1", "glm-4.7", `{"error":{"message":"Invalid thinking.type 'adaptive': input should be 'enabled' or 'disabled'"}}`) {
		t.Fatalf("expected adaptive->enabled learning")
	}
	if snap := learner.Snapshot("r1", "glm-4.7"); snap.ThinkingModeOverride != "enabled" {
		t.Fatalf("expected enabled override, got %+v", snap)
	}
	if !learner.LearnFromHTTP400("r2", "gpt-5", `{"error":{"message":"Unsupported parameter: 'temperature' is not supported with this model."}}`) {
		t.Fatalf("expected temperature rejection learning")
	}
	if snap := learner.Snapshot("r2", "gpt-5"); !snap.StrippedParams["temperature"] {
		t.Fatalf("expected temperature stripped, got %+v", snap)
	}
	if !learner.LearnFromHTTP400("r3", "deepseek-r1-distill", `{"error":{"message":"This model does not support tools or function calling."}}`) {
		t.Fatalf("expected RejectsNativeTools learning")
	}
	if snap := learner.Snapshot("r3", "deepseek-r1-distill"); !snap.RejectsNativeTools {
		t.Fatalf("expected RejectsNativeTools=true")
	}
}

func TestXMLToolCallsAll5DialectsAndAliasCoercion(t *testing.T) {
	tools := []*mgv1.CanonicalToolDefinition{
		{
			Name:            "vantaloom_read_file",
			Description:     "Read file",
			InputSchemaJson: `{"type":"object","properties":{"path":{"type":"string"},"line":{"type":"integer"},"limit":{"type":"integer"}},"required":["path"]}`,
		},
		{
			Name:            "vantaloom_edit_file",
			Description:     "Edit file",
			InputSchemaJson: `{"type":"object","properties":{"path":{"type":"string"},"old_string":{"type":"string"},"new_string":{"type":"string"},"replace_all":{"type":"boolean"}},"required":["path"]}`,
		},
		{
			Name:            "vantaloom_exec",
			Description:     "Exec command",
			InputSchemaJson: `{"type":"object","properties":{"command":{"type":"string"},"wait_ms":{"type":"integer"}},"required":["command"]}`,
		},
	}

	// 1. Qwen3-Coder / StepFun / Vantaloom XML WITH literal `</parameter>` inside code body + weak param aliases + integer/bool coercion!
	qwenText := "Let me patch the XML parser:\n<tool_call>\n<function=edit_file>\n<parameter=file_path>parser.go</parameter>\n<parameter=old_str>tag := \"</parameter>\"</parameter>\n<parameter=new_str>tag := \"</parameter>\"\n// updated</parameter>\n<parameter=replace_all>true</parameter>\n</function>\n</tool_call>"

	var filter llmwire.StreamingToolTagFilter
	var vis strings.Builder
	for i := 0; i < len(qwenText); i += 7 {
		end := i + 7
		if end > len(qwenText) {
			end = len(qwenText)
		}
		vis.WriteString(filter.Feed(qwenText[i:end]))
	}
	vis.WriteString(filter.FlushVisible())
	if strings.Contains(vis.String(), "<tool_call>") || strings.Contains(vis.String(), "<function=") {
		t.Fatalf("StreamingToolTagFilter leaked XML tag into visible text: %q", vis.String())
	}

	clean, calls := llmwire.RecoverTextToolCalls(filter.FullText(), tools)
	if strings.TrimSpace(clean) != "Let me patch the XML parser:" {
		t.Fatalf("unexpected cleaned text: %q", clean)
	}
	if len(calls) != 1 || calls[0].Name != "vantaloom_edit_file" {
		t.Fatalf("expected vantaloom_edit_file, got %+v", calls)
	}
	if !strings.Contains(calls[0].ArgumentsJSON, `"path":"parser.go"`) ||
		!strings.Contains(calls[0].ArgumentsJSON, `</parameter>`) ||
		!strings.Contains(calls[0].ArgumentsJSON, `"replace_all":true`) {
		t.Fatalf("nested </parameter> or alias/bool coercion failed: %s", calls[0].ArgumentsJSON)
	}

	// 2. Hermes JSON-in-XML + `start_line` / `end_line` -> `line` / `limit` coercion
	hermesText := `<tool_call>{"name":"read","arguments":{"filepath":"main.go","start_line":"10","end_line":29}}</tool_call>`
	_, hCalls := llmwire.RecoverTextToolCalls(hermesText, tools)
	if len(hCalls) != 1 || hCalls[0].Name != "vantaloom_read_file" {
		t.Fatalf("Hermes parse failed: %+v", hCalls)
	}
	if !strings.Contains(hCalls[0].ArgumentsJSON, `"line":10`) || !strings.Contains(hCalls[0].ArgumentsJSON, `"limit":20`) {
		t.Fatalf("start_line/end_line coercion failed: %s", hCalls[0].ArgumentsJSON)
	}

	// 3. Anthropic / GLM / MiniMax `<function_calls><invoke>`
	antmlText := "Running build:\n<function_calls><invoke name=\"bash\"><parameter name=\"cmd\">go test ./...</parameter><parameter name=\"wait_ms\">5000</parameter></invoke></function_calls>"
	_, aCalls := llmwire.RecoverTextToolCalls(antmlText, tools)
	if len(aCalls) != 1 || aCalls[0].Name != "vantaloom_exec" || !strings.Contains(aCalls[0].ArgumentsJSON, `"wait_ms":5000`) {
		t.Fatalf("antml invoke parse failed: %+v", aCalls)
	}

	// 4. DeepSeek raw token leak
	dsText := "Checking:<｜tool▁calls▁begin｜><｜tool▁call▁begin｜>function<｜tool▁sep｜>vantaloom_read_file\n```json\n{\"path\":\"go.mod\",}\n```<｜tool▁call▁end｜><｜tool▁calls▁end｜>"
	_, dsCalls := llmwire.RecoverTextToolCalls(dsText, tools)
	if len(dsCalls) != 1 || dsCalls[0].Name != "vantaloom_read_file" || !strings.Contains(dsCalls[0].ArgumentsJSON, `"path":"go.mod"`) {
		t.Fatalf("DeepSeek raw token parse failed: %+v", dsCalls)
	}

	// 5. Fenced ```tool_call
	fenced := "```tool_call\n{\"name\":\"exec\",\"arguments\":{\"command\":\"pwd\"}}\n```"
	_, fCalls := llmwire.RecoverTextToolCalls(fenced, tools)
	if len(fCalls) != 1 || fCalls[0].Name != "vantaloom_exec" {
		t.Fatalf("fenced tool_call parse failed: %+v", fCalls)
	}
}

func TestBrokenProxyAccumulatorAndSanitizeEdgeCases(t *testing.T) {
	// Broken proxy cumulative-prefix replay + redundant full-JSON resend
	var acc llmwire.ToolCallAccumulator
	acc.MergeDelta(0, "c1", "", "read", `{"pa`, false, "", "")
	acc.MergeDelta(0, "c1", "", "", `{"path":`, false, "", "")
	acc.MergeDelta(0, "c1", "", "", `{"path":"a.go"}`, false, "", "")
	acc.MergeDelta(0, "c1", "", "", `{"path":"a.go"}`, false, "", "")
	if got := acc.Items()[0].Arguments(); got != `{"path":"a.go"}` {
		t.Fatalf("cumulative-prefix / duplicate resend corrupted arguments: %s", got)
	}

	// Backward `{` salvage & double-stringified JSON repair
	if got := llmwire.WireSafeToolArguments(`{"pa{"path":"b.go",}`); got != `{"path":"b.go"}` {
		t.Fatalf("backward { + trailing comma salvage failed: %s", got)
	}
	if got := llmwire.WireSafeToolArguments(`"{\"path\":\"c.go\"}"`); got != `{"path":"c.go"}` {
		t.Fatalf("double-stringified JSON unwrap failed: %s", got)
	}

	// Sanitize edge cases:
	// 1) Parallel empty-ID `""` tool calls mapped FIFO (`call_0`, `call_0_d1`),
	// 2) Interleaved USER message inside parallel tool batch floated AFTER both TOOL_RESULTs,
	// 3) Historical bodyless thinking-only ASSISTANT turn stripped!
	msgs := []*mgv1.CanonicalMessage{
		{
			Role: mgv1.CanonicalRole_CANONICAL_ROLE_USER,
			Blocks: []*mgv1.CanonicalContentBlock{
				{Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TEXT, Text: "Start"},
			},
		},
		// Interrupted bodyless thinking-only historical assistant turn -> must be stripped!
		{
			Role: mgv1.CanonicalRole_CANONICAL_ROLE_ASSISTANT,
			Blocks: []*mgv1.CanonicalContentBlock{
				{Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_THINKING, Thinking: "Interrupted CoT..."},
			},
		},
		{
			Role: mgv1.CanonicalRole_CANONICAL_ROLE_ASSISTANT,
			Blocks: []*mgv1.CanonicalContentBlock{
				{Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TOOL_USE, ToolCallId: "", ToolName: "r1", ArgumentsJson: `{}`},
				{Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TOOL_USE, ToolCallId: "", ToolName: "r2", ArgumentsJson: `{}`},
			},
		},
		{
			Role: mgv1.CanonicalRole_CANONICAL_ROLE_TOOL,
			Blocks: []*mgv1.CanonicalContentBlock{
				{Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TOOL_RESULT, ToolCallId: "", Text: "res1"},
			},
		},
		// Interleaved async user nudge mid-batch!
		{
			Role: mgv1.CanonicalRole_CANONICAL_ROLE_USER,
			Blocks: []*mgv1.CanonicalContentBlock{
				{Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TEXT, Text: "nudge"},
			},
		},
		{
			Role: mgv1.CanonicalRole_CANONICAL_ROLE_TOOL,
			Blocks: []*mgv1.CanonicalContentBlock{
				{Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TOOL_RESULT, ToolCallId: "", Text: "res2"},
			},
		},
	}

	out := llmwire.SanitizeCanonicalTranscript(msgs, llmwire.SanitizeOptions{
		ToolIDPrefix:         "call_",
		MergeConsecutiveUser: true,
	})
	// Expected sequence: USER("Start"), ASSISTANT(call_0, call_0_d1), TOOL(res1->call_0), TOOL(res2->call_0_d1), USER("nudge")
	if len(out) != 5 {
		t.Fatalf("expected 5 sanitized messages, got %d: %+v", len(out), out)
	}
	if out[2].GetBlocks()[0].GetText() != "res1" || out[2].GetBlocks()[0].GetToolCallId() != "call_0" {
		t.Fatalf("expected first empty-ID tool result mapped to call_0, got %+v", out[2].GetBlocks()[0])
	}
	if out[3].GetBlocks()[0].GetText() != "res2" || out[3].GetBlocks()[0].GetToolCallId() != "call_0_d1" {
		t.Fatalf("expected second empty-ID tool result preserved and mapped to call_0_d1, got %+v", out[3].GetBlocks()[0])
	}
	if out[4].GetRole() != mgv1.CanonicalRole_CANONICAL_ROLE_USER || out[4].GetBlocks()[0].GetText() != "nudge" {
		t.Fatalf("expected interleaved user nudge floated after tool batch, got %+v", out[4])
	}
}
