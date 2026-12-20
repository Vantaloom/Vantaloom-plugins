package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// CommandHost lives in the account's resident PTY process. Only the terminal
// plugin calls it, over the same authenticated loopback channel as PTY RPCs.
const CommandPath = "/internal/commands"

type CommandHost struct {
	supervisor *ProcessSupervisor
	events     chan ProcessEvent
}

func NewCommandHost() *CommandHost {
	h := &CommandHost{supervisor: NewProcessSupervisor(), events: make(chan ProcessEvent, 256)}
	h.supervisor.SetEventHandler(func(ev ProcessEvent) {
		select {
		case h.events <- ev:
		default: // Keep the most recent notifications during a long disconnect.
			select {
			case <-h.events:
			default:
			}
			select {
			case h.events <- ev:
			default:
			}
		}
	})
	return h
}

func (h *CommandHost) Close() { h.supervisor.CloseAll() }

type commandRequest struct {
	Action, Conversation, Shell, Input string
	Spec                               ExecSpec
	Offset                             uint64
	Wait                               time.Duration
	Limit                              int
	CloseInput                         bool
}

type commandResult struct {
	Snapshot ExecSnapshot
	List     []ExecSnapshot
	Running  []RunningProcess
	Failed   int
	ExitCode int
	Event    *ProcessEvent
	Error    string
	Code     string
}

func (h *CommandHost) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var q commandRequest
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	if q.Conversation != "" {
		ctx = WithConversationID(ctx, q.Conversation)
	}
	var res commandResult
	var err error
	s := h.supervisor
	switch q.Action {
	case "start":
		res.Snapshot, err = s.Start(ctx, q.Spec)
	case "output":
		res.Snapshot, err = s.ReadOutput(ctx, q.Shell, q.Offset, q.Wait, q.Limit)
	case "input":
		err = s.WriteInputContext(ctx, q.Shell, q.Input, q.CloseInput)
	case "wait":
		res.ExitCode, err = s.WaitForExit(ctx, q.Shell)
	case "stop":
		err = s.KillContext(ctx, q.Shell)
	case "detach":
		s.Detach(q.Shell)
	case "list":
		res.List = s.ListConversation(q.Conversation)
	case "running":
		res.Running, res.Failed = s.RunningProcesses()
	case "event":
		select {
		case ev := <-h.events:
			res.Event = &ev
		case <-ctx.Done():
			return
		case <-time.After(25 * time.Second):
		}
	default:
		http.Error(w, "unknown command operation", http.StatusBadRequest)
		return
	}
	if err != nil {
		res.Error = err.Error()
		switch {
		case errors.Is(err, ErrUnknownShell):
			res.Code = "unknown"
		case errors.Is(err, ErrShellConversationMismatch):
			res.Code = "owner"
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

type CommandClient struct {
	HTTP     *http.Client
	Endpoint func(context.Context) (address, token string, err error)
}

func (c *CommandClient) call(ctx context.Context, q commandRequest) (commandResult, error) {
	var res commandResult
	addr, token, err := c.Endpoint(ctx)
	if err != nil {
		return res, err
	}
	if conv, ok := ConversationIDFromContext(ctx); ok {
		q.Conversation = conv
	}
	data, err := json.Marshal(q)
	if err != nil {
		return res, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+addr+CommandPath, bytes.NewReader(data))
	if err != nil {
		return res, err
	}
	req.Header.Set("X-Vtl-Pty-Token", token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return res, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return res, fmt.Errorf("command host: %s", resp.Status)
	}
	if err = json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return res, err
	}
	switch res.Code {
	case "unknown":
		return res, ErrUnknownShell
	case "owner":
		return res, ErrShellConversationMismatch
	}
	if res.Error != "" {
		return res, errors.New(res.Error)
	}
	return res, nil
}

func (c *CommandClient) Start(ctx context.Context, spec ExecSpec) (ExecSnapshot, error) {
	res, err := c.call(ctx, commandRequest{Action: "start", Spec: spec})
	return res.Snapshot, err
}
func (c *CommandClient) ReadOutput(ctx context.Context, id string, offset uint64, wait time.Duration, limit int) (ExecSnapshot, error) {
	res, err := c.call(ctx, commandRequest{Action: "output", Shell: id, Offset: offset, Wait: wait, Limit: limit})
	return res.Snapshot, err
}
func (c *CommandClient) WriteInputContext(ctx context.Context, id, input string, closeInput bool) error {
	_, err := c.call(ctx, commandRequest{Action: "input", Shell: id, Input: input, CloseInput: closeInput})
	return err
}
func (c *CommandClient) KillContext(ctx context.Context, id string) error {
	_, err := c.call(ctx, commandRequest{Action: "stop", Shell: id})
	return err
}
func (c *CommandClient) Detach(id string) {
	_, _ = c.call(context.Background(), commandRequest{Action: "detach", Shell: id})
}
func (c *CommandClient) List(ctx context.Context, conv string) ([]ExecSnapshot, error) {
	res, err := c.call(ctx, commandRequest{Action: "list", Conversation: conv})
	return res.List, err
}
func (c *CommandClient) Running(ctx context.Context) ([]RunningProcess, int, error) {
	res, err := c.call(ctx, commandRequest{Action: "running"})
	return res.Running, res.Failed, err
}
func (c *CommandClient) NextEvent(ctx context.Context) (*ProcessEvent, error) {
	res, err := c.call(ctx, commandRequest{Action: "event"})
	return res.Event, err
}

func (c *CommandClient) WaitForExit(ctx context.Context, id string) (int, error) {
	res, err := c.call(ctx, commandRequest{Action: "wait", Shell: id})
	return res.ExitCode, err
}
