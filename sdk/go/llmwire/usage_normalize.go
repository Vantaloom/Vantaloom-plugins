package llmwire

// Canonical usage (CanonicalUsage) is counted the Anthropic way: InputTokens is the prompt WITHOUT cached tokens,
// CacheReadTokens / CacheWriteTokens are apart, PromptTokens is the whole prompt. OpenAI's prompt_tokens / input_tokens
// INCLUDE cached tokens, so an OpenAI-style answer is split here; an inbound encoder then writes what its protocol
// means: Responses / Chat the whole prompt with cached_tokens inside it, Anthropic input_tokens without the cache.
// Before L76 an OpenAI upstream's total went out as Anthropic input_tokens and the cache was counted twice (§4 #40).

// OpenAIUsage splits an OpenAI-style prompt count into the canonical uncached input and the whole prompt. A relay that
// already reports the prompt without the cache (cached > total) is taken as it is.
func OpenAIUsage(promptTotal, cacheRead, cacheWrite uint64) (input, prompt uint64) {
	cached := cacheRead + cacheWrite
	if cached > promptTotal {
		return promptTotal, promptTotal + cached
	}
	return promptTotal - cached, promptTotal
}
