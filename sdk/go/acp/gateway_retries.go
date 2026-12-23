package acp

// AgentMetaGatewayRetries advertises support for MetaGatewayRetries on session/prompt.
// When true, the selected channel already manages HTTP retries. An adapter must
// not restart the exhausted budget on an HTTP failure. No credentials or policy
// details cross this boundary. Absent means the client's normal behaviour.
const (
	AgentMetaGatewayRetries = "vantaloom.gatewayRetries"
	MetaGatewayRetries      = "vantaloom/gatewayRetries"
)
