package harness

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"

	"vantaloom.dev/sdk/go/acp"
	"vantaloom.dev/sdk/go/security"
)

func (r *Registry) recordAudit(def ToolDefinition, req InvokeRequest, decision security.Decision) {
	if r.Audit == nil {
		return
	}
	nodeID := req.NodeID
	if nodeID == "" {
		nodeID = "local"
	}
	owner := def.OwnerPluginID
	if owner == "" {
		owner = "harness"
	}
	_, _ = r.Audit.Append(security.AuditRecord{
		PluginID:   owner,
		SessionID:  req.ConversationID,
		NodeID:     nodeID,
		Action:     "tool.invoke:" + def.Name,
		Risk:       def.RiskLevel,
		Decision:   decision,
		DetailJSON: string(req.Arguments),
	})
}

func (r *Registry) applyAntiLoopBreaker(req InvokeRequest, res InvokeResponse) InvokeResponse {
	var compact bytes.Buffer
	if json.Compact(&compact, req.Arguments) != nil {
		compact.Write(bytes.TrimSpace(req.Arguments))
	}
	argSum := sha256.Sum256(compact.Bytes())
	callKey := req.ToolName + ":" + hex.EncodeToString(argSum[:8])
	streakBucket := req.ConversationID + "::" + req.ToolName

	r.streakMu.Lock()
	defer r.streakMu.Unlock()

	if !res.IsError {
		delete(r.streaks, streakBucket)
		return res
	}
	st := r.streaks[streakBucket]
	if st == nil {
		st = &failStreak{}
		r.streaks[streakBucket] = st
	}
	if st.lastKey == callKey {
		st.count++
	} else {
		st.lastKey = callKey
		st.count = 1
	}
	threshold := int(r.loopBreakThreshold.Load())
	if threshold <= 0 {
		threshold = 2
	}
	if st.count >= threshold {
		res.ContentText += "\n\n[HARNESS CIRCUIT BREAKER] STOP retrying identical arguments — this exact tool call already failed. Read the error message carefully and change your approach or re-read the target state."
	}
	return res
}

// ClearConversation resets transient anti-loop state when a conversation closes.
func (r *Registry) ClearConversation(conversationID string) {
	prefix := conversationID + "::"
	r.streakMu.Lock()
	delete(r.streaks, conversationID)
	for k := range r.streaks {
		if strings.HasPrefix(k, prefix) {
			delete(r.streaks, k)
		}
	}
	r.streakMu.Unlock()
}

// ListTools implements `acp.ToolInvoker` with zero sorting overhead.
func (r *Registry) ListTools(_ context.Context, _ acp.ToolCallContext) ([]acp.ToolSpec, error) {
	return r.catalog.Load().acpSpecs, nil
}

// CallTool implements `acp.ToolInvoker` for `MCP-over-ACP` and Loopback Streamable-HTTP MCP callers.
func (r *Registry) CallTool(ctx context.Context, tc acp.ToolCallContext, name string, args json.RawMessage) (acp.ToolCallResult, error) {
	res, err := r.Invoke(ctx, InvokeRequest{
		ConversationID: tc.ConversationID,
		ACPSessionID:   tc.ACPSessionID,
		ToolCallID:     tc.ToolCallID,
		NodeID:         tc.NodeID,
		ToolName:       name,
		Arguments:      args,
	})
	if err != nil {
		return acp.ToolCallResult{}, err
	}
	return acp.ToolCallResult{
		Content:   []acp.ContentBlock{acp.TextBlock(res.ContentText)},
		IsError:   res.IsError,
		Locations: res.Locations,
	}, nil
}
