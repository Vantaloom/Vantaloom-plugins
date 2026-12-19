// Package harness implements Vantaloom v3's Equal-Rights Governed Capability Bus (`M13`):
//   - Builtin plugins (`CategoryBuiltin` / `CategoryCore`) and external `.vtlx` market plugins (`CategoryMarket`)
//     contribute first-class tools and `PreToolUse` / `PostToolUse` onion interceptors through the exact same
//     lock-free `sdk/go/seam` primitives with Cordis supersede & automatic rollback semantics.
//   - Byte-stable `ImmutablePrefix` (`B0_static_system + B1_canonical_sorted_tools`) verified via SHA-256
//     fingerprint to preserve 99%+ LLM KV-cache hit rates (zero per-turn trailing dynamic context blocks!).
//   - Directly implements `acp.ToolInvoker` so `acp.MCPBridge` (`MCP-over-ACP` + Loopback Streamable-HTTP MCP)
//     and native Go callers (`M14`) share 100% identical execution semantics.
package harness

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"vantaloom.dev/sdk/go/acp"
	"vantaloom.dev/sdk/go/seam"
	"vantaloom.dev/sdk/go/security"
)

var (
	ErrToolNotFound       = errors.New("harness: tool not found")
	ErrPrefixHashDrifted  = errors.New("harness: immutable prefix SHA-256 fingerprint drifted unexpectedly")
	ErrPathOutsideRoot    = errors.New("harness: target path escapes authorized workspace root")
	ErrUnreadExistingFile = errors.New("harness: read-before-edit required on existing file")
	ErrStaleFileConflict  = errors.New("harness: stale_read conflict — file modified externally since last read")
	ErrToolDeniedByPolicy = errors.New("harness: tool execution denied by security policy")
)

// ToolDiff represents a structured file change produced by a tool invocation.
type ToolDiff struct {
	Path    string `json:"path"`
	OldText string `json:"oldText"`
	NewText string `json:"newText"`
}

// ToolDefinition declares a single first-class capability tool (equal footing for builtin & `.vtlx` plugins).
type ToolDefinition struct {
	Name                string
	Title               string
	Description         string
	InputSchema         json.RawMessage
	RiskLevel           security.RiskLevel
	ReadOnly            bool
	ParallelSafe        bool
	SupersedeOrder      int
	OwnerPluginID       string
	CrossAgent          bool
	AlwaysLoad          bool
	ProjectSessionsOnly bool
	RemoteMachinesOnly  bool
	Handler             ToolHandler
}

// InvokeRequest is passed through the lock-free `seam.Seam` onion pipeline on every tool call.
type InvokeRequest struct {
	ConversationID  string
	ACPSessionID    string
	ToolCallID      string
	NodeID          string
	WorkspaceRoot   string
	WorkspaceRoots  []string
	ToolName        string
	Arguments       json.RawMessage
	PreAuthorized   bool
	ModeID          string
	RoundID         string
	AgentKind       string
	ReadableDirs    []string
	AgentNativeAuto bool
	CallerNodeID    string
	TargetNodeID    string
	ReadOnlyMount   bool
	LocalProcessEnv map[string]string
}

// InvokeResponse is the unified result returned from a tool handler and post-augmented by `Seam` wrappers.
type InvokeResponse struct {
	ContentText string
	IsError     bool
	Diff        *ToolDiff
	Locations   []acp.ToolCallLocation
	Images      []ToolImage
	Changes     []ToolFileChange
}

// ToolFileChange is one file a tool changed (real before / after diff from the file history).
type ToolFileChange struct {
	Path        string
	Kind        string // created / modified / deleted
	UnifiedDiff string
	Additions   int
	Deletions   int
	MutationID  string
	NodeID      string
}

// ToolImage is an image a tool hands back to the model.
type ToolImage struct {
	MimeType      string
	Data          []byte
	Width, Height int
}

// ToolHandler executes a registered capability tool.
type ToolHandler func(ctx context.Context, req InvokeRequest) (InvokeResponse, error)

type compiledCatalog struct {
	sortedDefs    []ToolDefinition
	byName        map[string]ToolDefinition
	acpSpecs      []acp.ToolSpec
	canonicalJSON []byte
	toolsSHA256   string
}

type failStreak struct {
	lastKey string
	count   int
}

// Registry is the lock-free equal-rights capability registry & execution pipeline.
type Registry struct {
	contribs *seam.ContributionList[ToolDefinition]
	pipeline *seam.Seam[InvokeRequest, InvokeResponse]
	catalog  atomic.Pointer[compiledCatalog]

	streakMu sync.Mutex
	streaks  map[string]*failStreak

	PolicyEvaluator func(ctx context.Context, def ToolDefinition, req InvokeRequest) (security.Decision, string)
	ApprovalGate    func(ctx context.Context, def ToolDefinition, req InvokeRequest, summary string) (ApprovalVerdict, error)
	Audit           *security.AuditLedger

	loopBreakThreshold atomic.Int32
	maxOutputBytes     atomic.Int32

	Observer func(req InvokeRequest, res InvokeResponse, def ToolDefinition)
}

// NewRegistry constructs an empty Equal-Rights Capability Bus with an atomic `Seam` pipeline.
func NewRegistry() *Registry {
	r := &Registry{
		contribs: seam.NewContributionList[ToolDefinition]("harness.tools"),
		streaks:  make(map[string]*failStreak),
	}
	r.loopBreakThreshold.Store(2)
	r.maxOutputBytes.Store(32 * 1024)
	r.rebuildCatalog()
	r.contribs.Subscribe(r.rebuildCatalog)

	r.pipeline = seam.NewSeam[InvokeRequest, InvokeResponse]("harness.invoke", func(ctx context.Context, req InvokeRequest) (InvokeResponse, error) {
		cat := r.catalog.Load()
		def, ok := cat.byName[req.ToolName]
		if !ok || def.Handler == nil {
			return InvokeResponse{}, fmt.Errorf("%w: %s", ErrToolNotFound, req.ToolName)
		}
		return def.Handler(ctx, req)
	})
	return r
}

// ContributeTool registers a tool into the bus.
func (r *Registry) ContributeTool(def ToolDefinition) func() {
	name := strings.TrimSpace(def.Name)
	def.Name = name
	if len(bytes.TrimSpace(def.InputSchema)) == 0 {
		def.InputSchema = json.RawMessage(`{"type":"object","properties":{}}`)
	} else {
		var compact bytes.Buffer
		if json.Compact(&compact, def.InputSchema) == nil {
			def.InputSchema = append(json.RawMessage(nil), compact.Bytes()...)
		}
	}
	if def.RiskLevel == "" {
		if def.ReadOnly {
			def.RiskLevel = security.RiskReadOnly
		} else {
			def.RiskLevel = security.RiskWorkspaceWrite
		}
	}
	contribKey := def.OwnerPluginID + "::" + name
	return r.contribs.Contribute(seam.ContributionItem[ToolDefinition]{
		ID:    contribKey,
		Owner: def.OwnerPluginID,
		Order: def.SupersedeOrder,
		Value: def,
	})
}

type NextHandler = seam.Handler[InvokeRequest, InvokeResponse]
type Interceptor = seam.Wrapper[InvokeRequest, InvokeResponse]

// Wrap registers an ordered `PreToolUse` / `PostToolUse` `ResultAugmenter` interceptor on the zero-lock `Seam`.
func (r *Registry) Wrap(owner string, order int, w Interceptor) func() {
	return r.pipeline.Wrap(owner, order, w)
}

func (r *Registry) rebuildCatalog() {
	items := r.contribs.Items()
	winners := make(map[string]ToolDefinition, len(items))
	for _, it := range items {
		winners[it.Value.Name] = it.Value
	}
	defs := make([]ToolDefinition, 0, len(winners))
	for _, d := range winners {
		defs = append(defs, d)
	}
	slices.SortFunc(defs, func(a, b ToolDefinition) int {
		return cmp.Compare(a.Name, b.Name)
	})

	byName := make(map[string]ToolDefinition, len(defs))
	specs := make([]acp.ToolSpec, 0, len(defs))
	for _, d := range defs {
		byName[d.Name] = d
		specs = append(specs, acp.ToolSpec{
			Name:        d.Name,
			Title:       d.Title,
			Description: d.Description,
			InputSchema: d.InputSchema,
		})
	}
	canonBytes, _ := json.Marshal(specs)
	sum := sha256.Sum256(canonBytes)

	snap := &compiledCatalog{
		sortedDefs:    defs,
		byName:        byName,
		acpSpecs:      specs,
		canonicalJSON: canonBytes,
		toolsSHA256:   hex.EncodeToString(sum[:]),
	}
	r.catalog.Store(snap)
}

func (r *Registry) Tools() []ToolDefinition {
	return r.catalog.Load().sortedDefs
}

func (r *Registry) Lookup(name string) (ToolDefinition, bool) {
	d, ok := r.catalog.Load().byName[name]
	return d, ok
}

func (r *Registry) ToolsFingerprint() string {
	return r.catalog.Load().toolsSHA256
}

func (r *Registry) ComputeImmutablePrefixHash(staticSystemContract string) string {
	cat := r.catalog.Load()
	h := sha256.New()
	h.Write([]byte(staticSystemContract))
	h.Write([]byte("\n---\n"))
	h.Write(cat.canonicalJSON)
	return hex.EncodeToString(h.Sum(nil))
}

func (r *Registry) VerifyPrefixFingerprint(staticSystemContract, expectedHex string) error {
	actual := r.ComputeImmutablePrefixHash(staticSystemContract)
	if actual != expectedHex {
		return fmt.Errorf("%w: expected %s, got %s", ErrPrefixHashDrifted, expectedHex, actual)
	}
	return nil
}

func (r *Registry) SetThresholds(loopBreak int, maxOutputBytes int) {
	if loopBreak > 0 {
		r.loopBreakThreshold.Store(int32(loopBreak))
	}
	if maxOutputBytes > 0 {
		r.maxOutputBytes.Store(int32(maxOutputBytes))
	}
}

func (r *Registry) Invoke(ctx context.Context, req InvokeRequest) (InvokeResponse, error) {
	if len(bytes.TrimSpace(req.Arguments)) == 0 {
		req.Arguments = json.RawMessage(`{}`)
	}

	def, found := r.Lookup(req.ToolName)
	decision := security.DecisionAllow
	approvalNote := ""
	if found {
		isReadOnlyTool := def.ReadOnly || def.RiskLevel == security.RiskReadOnly
		askedApproval := false
		reason := ""
		if r.PolicyEvaluator != nil {
			decision, reason = r.PolicyEvaluator(ctx, def, req)
		}
		switch decision {
		case security.DecisionAllow:
		case security.DecisionDeny:
			msg := fmt.Sprintf("%v: %s", ErrToolDeniedByPolicy, def.Name)
			if reason != "" {
				msg += " (" + reason + ")"
			}
			r.recordAudit(def, req, security.DecisionDeny)
			return InvokeResponse{ContentText: msg, IsError: true}, nil
		case security.DecisionAskOnce, security.DecisionAskAlways:
			if req.PreAuthorized {
				decision = security.DecisionAllow
			} else {
				askedApproval = true
				if r.ApprovalGate == nil {
					r.recordAudit(def, req, security.DecisionDeny)
					err := fmt.Errorf("%w: %s requires approval (%s) but ApprovalGate is not configured", ErrToolDeniedByPolicy, def.Name, decision)
					return InvokeResponse{ContentText: err.Error(), IsError: true}, err
				}
				verdict, gErr := r.ApprovalGate(ctx, def, req, reason)
				if gErr != nil {
					return InvokeResponse{}, gErr
				}
				if !verdict.Approved {
					r.recordAudit(def, req, security.DecisionDeny)
					text := verdict.ResultText
					if text == "" {
						text = RejectedByUserText(def.Name, verdict.Note)
					}
					return InvokeResponse{ContentText: text, IsError: true}, nil
				}
				approvalNote = verdict.Note
				decision = security.DecisionAllow
			}
		default:
			r.recordAudit(def, req, security.DecisionDeny)
			err := fmt.Errorf("%w: %s blocked by unrecognized policy decision %q", ErrToolDeniedByPolicy, def.Name, decision)
			return InvokeResponse{ContentText: err.Error(), IsError: true}, err
		}
		if !isReadOnlyTool || askedApproval {
			r.recordAudit(def, req, decision)
		}
	}

	res, err := r.pipeline.Invoke(ctx, req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return InvokeResponse{}, err
		}
		res = InvokeResponse{
			ContentText: err.Error(),
			IsError:     true,
		}
	}

	if maxB := int(r.maxOutputBytes.Load()); maxB > 0 && len(res.ContentText) > maxB {
		res.ContentText = res.ContentText[:maxB] + fmt.Sprintf("\n... [output truncated at %d bytes by editable harness policy]", maxB)
	}
	res.ContentText = AppendApprovalNote(res.ContentText, approvalNote)

	if req.ConversationID != "" {
		res = r.applyAntiLoopBreaker(req, res)
	}

	if obs := r.Observer; obs != nil && found {
		obs(req, res, def)
	}
	return res, nil
}
