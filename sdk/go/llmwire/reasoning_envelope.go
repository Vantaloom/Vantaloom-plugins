package llmwire

import (
	"encoding/base64"
	"encoding/json"
	"strings"
)

// The reasoning envelope carries opaque reasoning from a non-Responses upstream through a Responses client. Codex
// replays a reasoning item's `encrypted_content` as it got it, also to a non-OpenAI provider, so the gateway seals there
// what it needs to send the reasoning back to its own kind of upstream next turn: an Anthropic thinking block's text and
// signature (without them, thinking + tools fails on the second turn), or Anthropic redacted_thinking data. A real
// OpenAI encrypted_content never starts with the prefix.

// ReasoningEnvelopePrefix starts a sealed envelope.
const ReasoningEnvelopePrefix = "vtl1."

// ReasoningEnvelope is what a sealed reasoning item holds.
type ReasoningEnvelope struct {
	// Thinking text exactly as the upstream produced it (a signature covers it).
	Thinking string `json:"t,omitempty"`
	// Anthropic thinking signature.
	Signature string `json:"s,omitempty"`
	// Anthropic redacted_thinking data.
	Redacted string `json:"r,omitempty"`
	// Dialect and route that produced it.
	Dialect string `json:"d"`
	Route   string `json:"rt,omitempty"`
}

// SealReasoning packs an envelope into an encrypted_content string.
func SealReasoning(env ReasoningEnvelope) string {
	raw, _ := json.Marshal(env)
	return ReasoningEnvelopePrefix + base64.RawURLEncoding.EncodeToString(raw)
}

// OpenReasoning reads an envelope back; ok is false for anything that is not one (a real OpenAI encrypted_content).
func OpenReasoning(s string) (ReasoningEnvelope, bool) {
	if !strings.HasPrefix(s, ReasoningEnvelopePrefix) {
		return ReasoningEnvelope{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(s, ReasoningEnvelopePrefix))
	if err != nil {
		return ReasoningEnvelope{}, false
	}
	var env ReasoningEnvelope
	if json.Unmarshal(raw, &env) != nil || env.Dialect == "" {
		return ReasoningEnvelope{}, false
	}
	return env, true
}

// NeedsReasoningEnvelope: reasoning from this dialect carries something a Responses client cannot hand back otherwise.
func NeedsReasoningEnvelope(sourceDialect, signature, redacted string) bool {
	if sourceDialect == "" || sourceDialect == "openai-responses" {
		return false
	}
	return signature != "" || redacted != ""
}
