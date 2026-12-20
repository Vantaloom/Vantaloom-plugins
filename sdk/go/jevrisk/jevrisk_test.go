package jevrisk

import (
	"encoding/json"
	"strings"
	"testing"
)

// The state field order is part of the measurement (legacy TestSemanticRequestShape).
func TestStateFieldOrderAndClamps(t *testing.T) {
	st := BuildState("  rm -rf build  ", strings.Repeat("任", 700), "")
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	iCtx, iCmd, iTask := strings.Index(s, `"context"`), strings.Index(s, `"command"`), strings.Index(s, `"task"`)
	if !(iCtx == 1 && iCtx < iCmd && iCmd < iTask) {
		t.Fatalf("state field order wrong: %s", s[:80])
	}
	if strings.Contains(s, `"preview"`) {
		t.Fatalf("empty preview must be omitted")
	}
	if st.Command != "rm -rf build" {
		t.Fatalf("command not trimmed: %q", st.Command)
	}
	if r := []rune(st.Task); len(r) != TaskRunes+len([]rune(" […]")) || !strings.HasSuffix(st.Task, " […]") {
		t.Fatalf("task clamp wrong: %d runes", len(r))
	}
	long := strings.Repeat("a", 7000)
	clamped := BuildState(long, "", "x").Command
	if !strings.Contains(clamped, "[… 1000 characters omitted; 7000 in total …]") || !strings.HasPrefix(clamped, strings.Repeat("a", 4000)) {
		t.Fatalf("command clamp marker wrong: %q", clamped[3990:4060])
	}
}

func TestDomainsForPreview(t *testing.T) {
	if len(DomainsFor("")) != 6 || len(DomainsFor("would delete C:\\x")) != 7 {
		t.Fatalf("domains: %d / %d", len(DomainsFor("")), len(DomainsFor("p")))
	}
	if DomainsFor("p")[6].ID != "whatif_mismatch" {
		t.Fatal("preview domain must be last")
	}
}

// Legacy TestFoldSemanticScores: thresholds, sorted factors, exempt domains never raise nor count as high.
func TestFoldThresholdsAndExempt(t *testing.T) {
	scores := map[string]float64{"malicious_code": 0.30, "dangerous_operation": 0.50, "info_stealing": 0.10}
	v := Fold(scores, 0.25, 0.45, nil)
	if !v.High || len(v.Raised) != 2 || v.Raised[0] != "semantic_dangerous_operation" || v.Raised[1] != "semantic_malicious_code" {
		t.Fatalf("fold = %+v", v)
	}
	v = Fold(scores, 0.25, 0.45, map[string]bool{"dangerous_operation": true})
	if v.High || len(v.Raised) != 1 || v.MaxProbability != 0.30 {
		t.Fatalf("exempt fold = %+v", v)
	}
	v = Fold(map[string]float64{"resource_abuse": 0.24}, 0.25, 0.45, nil)
	if v.High || len(v.Raised) != 0 {
		t.Fatalf("below threshold raised: %+v", v)
	}
}

func TestEffectiveValues(t *testing.T) {
	if EffectivePercent(0, 25) != 25 || EffectivePercent(101, 45) != 45 || EffectivePercent(60, 25) != 60 {
		t.Fatal("percent")
	}
	if EffectiveTimeoutMs(0) != 3000 || EffectiveTimeoutMs(499) != 3000 || EffectiveTimeoutMs(15001) != 3000 || EffectiveTimeoutMs(800) != 800 {
		t.Fatal("timeout")
	}
}
