package llmwire

import mgv1 "vantaloom.dev/proto/gen/vantaloom/plugins/model_gateway/v1"

// WithModelTraits merges what the model catalog says the upstream model does not accept (DialectUpstreamTarget
// .model_traits) into the learned quirks, so the first request already leaves it out instead of learning it from a
// 400. A quirk learned from the upstream itself wins over the catalog where they differ (thinking style).
func (q LearnedQuirks) WithModelTraits(t *mgv1.UpstreamModelTraits) LearnedQuirks {
	if t == nil {
		return q
	}
	strip := func(params ...string) {
		if q.StrippedParams == nil {
			q.StrippedParams = map[string]bool{}
		} else {
			cp := make(map[string]bool, len(q.StrippedParams)+len(params))
			for k, v := range q.StrippedParams {
				cp[k] = v
			}
			q.StrippedParams = cp
		}
		for _, p := range params {
			q.StrippedParams[p] = true
		}
	}
	if t.GetRejectsSampling() {
		q.RejectsSampling = true
		strip("temperature", "top_p", "top_k")
	}
	if t.GetRejectsNativeTools() {
		q.RejectsNativeTools = true
	}
	if t.GetRejectsParallelToolCalls() {
		strip("parallel_tool_calls")
	}
	if q.ThinkingModeOverride == "" && t.GetThinkingStyle() != "" {
		q.ThinkingModeOverride = t.GetThinkingStyle()
	}
	return q
}
