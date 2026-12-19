package harness

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"vantaloom.dev/sdk/go/acp"
)

func extractSearchMatchedFiles(output string, rec ReconstructedArtifact, defaultRoot string, workspaceRoots []string) []AssimilatedFile {
	var files []AssimilatedFile
	seen := make(map[string]struct{})
	const maxFiles = 24

	addCandidate := func(rawPath string, lineNum int) {
		if len(files) >= maxFiles {
			return
		}
		rawPath = strings.TrimSpace(strings.Trim(rawPath, `"'`))
		if !looksLikeFilePath(rawPath) {
			return
		}
		resolved := normalizeWorkspaceFilePath(rawPath, defaultRoot, workspaceRoots)
		key := strings.ToLower(resolved)
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		lines := ""
		if lineNum > 0 {
			lines = strconv.Itoa(lineNum)
		}
		files = append(files, AssimilatedFile{
			ID:    "s-" + strconv.Itoa(len(files)+1),
			Name:  filepath.Base(resolved),
			Path:  filepath.ToSlash(resolved),
			Lines: lines,
		})
	}

	for _, loc := range rec.Locations {
		addCandidate(loc.Path, loc.Line)
	}

	for _, rawLine := range strings.Split(output, "\n") {
		if len(files) >= maxFiles {
			break
		}
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "[") || strings.HasPrefix(line, "Found ") || strings.HasPrefix(line, "No matches") {
			continue
		}
		// Match `path:123:content` or `D:\path\file.go:123:content`
		pathPart, lineNum := parseFileAndLineFromSearchHit(line)
		if pathPart != "" {
			addCandidate(pathPart, lineNum)
		}
	}
	return files
}

func parseFileAndLineFromSearchHit(line string) (string, int) {
	// Skip Windows drive colon (`C:\...`) at index 1 when searching for `:line:`
	searchFrom := 0
	if len(line) >= 3 && line[1] == ':' && (line[2] == '\\' || line[2] == '/') {
		searchFrom = 3
	}
	relIdx := strings.IndexByte(line[searchFrom:], ':')
	if relIdx < 0 {
		if looksLikeFilePath(line) && !strings.ContainsAny(line, " \t") {
			return line, 0
		}
		return "", 0
	}
	colon1 := searchFrom + relIdx
	candidatePath := line[:colon1]
	rest := line[colon1+1:]
	endDigits := 0
	for endDigits < len(rest) && rest[endDigits] >= '0' && rest[endDigits] <= '9' {
		endDigits++
	}
	if endDigits > 0 {
		n, _ := strconv.Atoi(rest[:endDigits])
		return candidatePath, n
	}
	return "", 0
}

func extractShellCommandAndDesc(inputObj map[string]any, rawTitle, defaultRoot string) (cmd, desc, cwd string) {
	if inputObj != nil {
		desc = firstMapString(inputObj, "purpose", "description", "desc", "summary", "toolSummary")
		cwd = firstMapString(inputObj, "cwd", "workdir", "working_directory", "directory")
		if s := firstMapString(inputObj, "command", "cmd", "commandLine", "script"); s != "" {
			cmd = unwrapShellCommandString(s)
		} else if arr := firstMapSlice(inputObj, "command"); len(arr) > 0 {
			cmd = unwrapShellCommandArray(arr)
		} else if arr := firstMapSlice(inputObj, "cmd"); len(arr) > 0 {
			cmd = unwrapShellCommandArray(arr)
		} else if ws, ok := inputObj["ws"].(map[string]any); ok {
			// A watcher of a WebSocket instead of a command's output (Claude Code Monitor `ws.url`).
			cmd = strings.TrimSpace(firstMapString(ws, "url"))
		}
	}
	if cwd == "" {
		cwd = defaultRoot
	}
	if cmd == "" {
		t := strings.TrimSpace(rawTitle)
		for _, pfx := range []string{"Bash:", "Bash ", "Run ", "Terminal: ", "Command: ", "exec_command: "} {
			if strings.HasPrefix(t, pfx) {
				cmd = unwrapShellCommandString(strings.TrimSpace(strings.TrimPrefix(t, pfx)))
				break
			}
		}
	}
	return cmd, desc, cwd
}

func unwrapShellCommandArray(arr []any) string {
	parts := make([]string, 0, len(arr))
	for _, item := range arr {
		if s, ok := item.(string); ok {
			parts = append(parts, s)
		}
	}
	if len(parts) >= 3 {
		exe := strings.ToLower(filepath.Base(parts[0]))
		flag := strings.ToLower(parts[1])
		if (exe == "bash" || exe == "sh" || exe == "zsh" || exe == "bash.exe") && (flag == "-c" || flag == "-lc") {
			return strings.TrimSpace(parts[2])
		}
		if (exe == "cmd" || exe == "cmd.exe") && (flag == "/c" || flag == "/d") {
			return strings.TrimSpace(strings.Join(parts[2:], " "))
		}
		for i := 1; i < len(parts)-1; i++ {
			f := strings.ToLower(parts[i])
			if (strings.Contains(exe, "pwsh") || strings.Contains(exe, "powershell")) && (f == "-command" || f == "-c") {
				return strings.TrimSpace(parts[i+1])
			}
		}
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

func unwrapShellCommandString(s string) string {
	s = strings.TrimSpace(s)
	for _, wrapper := range []string{
		"/bin/bash -lc ",
		"/bin/zsh -lc ",
		"bash -lc ",
		"sh -c ",
		"powershell.exe -NoProfile -Command ",
		"pwsh -NoProfile -Command ",
		"cmd.exe /c ",
	} {
		if strings.HasPrefix(s, wrapper) {
			inner := strings.TrimSpace(strings.TrimPrefix(s, wrapper))
			if len(inner) >= 2 && ((inner[0] == '\'' && inner[len(inner)-1] == '\'') || (inner[0] == '"' && inner[len(inner)-1] == '"')) {
				return inner[1 : len(inner)-1]
			}
			return inner
		}
	}
	// Unwrap Codex/Windows quoted full shell paths such as `"D:\...\pwsh.exe" -Command "..."` or `pwsh.exe -NoProfile -Command "..."`
	lower := strings.ToLower(s)
	if strings.Contains(lower, "pwsh") || strings.Contains(lower, "powershell") {
		for _, flag := range []string{" -command ", " -c "} {
			if idx := strings.Index(lower, flag); idx > 0 {
				head := strings.Trim(s[:idx], `"' `)
				base := strings.ToLower(filepath.Base(strings.Fields(head)[0]))
				if base == "pwsh" || base == "pwsh.exe" || base == "powershell" || base == "powershell.exe" {
					inner := strings.TrimSpace(s[idx+len(flag):])
					if len(inner) >= 2 && ((inner[0] == '"' && inner[len(inner)-1] == '"') || (inner[0] == '\'' && inner[len(inner)-1] == '\'')) {
						inner = strings.ReplaceAll(inner[1:len(inner)-1], `\"`, `"`)
					}
					return inner
				}
			}
		}
	}
	return s
}

func summarizeCommandTitle(cmd string) string {
	firstLine := strings.TrimSpace(strings.SplitN(cmd, "\n", 2)[0])
	return truncateRunes(firstLine, 120)
}

func extractExitCode(meta map[string]any, rawOutput json.RawMessage) *int {
	if meta != nil {
		if v, ok := meta["exitCode"]; ok {
			if code, ok2 := anyToInt(v); ok2 {
				return &code
			}
		}
	}
	if len(rawOutput) > 0 {
		var obj map[string]any
		if json.Unmarshal(rawOutput, &obj) == nil {
			for _, k := range []string{"exitCode", "exit_code", "returncode"} {
				if v, ok := obj[k]; ok {
					if code, ok2 := anyToInt(v); ok2 {
						return &code
					}
				}
			}
		}
	}
	return nil
}

func extractPlanEntriesFromInput(inputObj map[string]any) []acp.PlanEntry {
	if inputObj == nil {
		return nil
	}
	var out []acp.PlanEntry
	// Claude `TodoWrite` (`todos`), Codex `update_plan` (`plan`), Antigravity `update_steps` (`steps`), lists under `milestones` / `tasks`
	for _, key := range []string{"todos", "plan", "steps", "entries", "milestones", "tasks"} {
		arr, ok := inputObj[key].([]any)
		if !ok {
			continue
		}
		for _, raw := range arr {
			m, _ := raw.(map[string]any)
			if m == nil {
				continue
			}
			content := firstMapString(m, "content", "step", "title", "text", "subject", "description")
			if content == "" {
				continue
			}
			st := strings.ToLower(firstMapString(m, "status", "state"))
			switch st {
			case "completed", "done", "skipped":
				st = "completed"
			case "in_progress", "inprogress", "running", "doing", "active":
				st = "in_progress"
			default:
				st = "pending"
			}
			out = append(out, acp.PlanEntry{
				Content:  content,
				Status:   st,
				Priority: firstMapString(m, "priority"),
			})
		}
		if len(out) > 0 {
			break
		}
	}
	// Single-item task tools (`TaskCreate`, `TaskUpdate`). Goals are not plan steps: they are goal rows
	// (assimilate_goal.go), so their `goal` / `objective` keys are not read here.
	if len(out) == 0 {
		if single := firstMapString(inputObj, "subject", "title"); single != "" {
			st := strings.ToLower(firstMapString(inputObj, "status", "state"))
			switch st {
			case "completed", "done":
				st = "completed"
			case "in_progress", "inprogress", "running", "active":
				st = "in_progress"
			default:
				st = "pending"
			}
			out = append(out, acp.PlanEntry{Content: single, Status: st})
		}
	}
	return out
}

func planEntriesToSteps(entries []acp.PlanEntry) []AssimilatedPlanStep {
	if len(entries) == 0 {
		return nil
	}
	steps := make([]AssimilatedPlanStep, 0, len(entries))
	for _, e := range entries {
		txt := strings.TrimSpace(e.Content)
		if txt == "" {
			continue
		}
		st := "pending"
		switch e.Status {
		case "completed", "done":
			st = "completed"
		case "in_progress":
			st = "in_progress"
		}
		steps = append(steps, AssimilatedPlanStep{
			Text:   txt,
			Status: st,
		})
	}
	return steps
}

func summarizePlanTitle(entries []acp.PlanEntry, inputObj map[string]any, rawTitle, rawTool string) string {
	for _, e := range entries {
		if e.Status == "in_progress" && strings.TrimSpace(e.Content) != "" {
			return truncateRunes(strings.TrimSpace(e.Content), 72)
		}
	}
	for _, e := range entries {
		if e.Status == "pending" && strings.TrimSpace(e.Content) != "" {
			return truncateRunes(strings.TrimSpace(e.Content), 72)
		}
	}
	if len(entries) > 0 {
		return truncateRunes(strings.TrimSpace(entries[len(entries)-1].Content), 72)
	}
	if g := firstMapString(inputObj, "subject", "title", "explanation"); g != "" {
		return truncateRunes(g, 72)
	}
	return cleanDisplayTitle(rawTitle, rawTool, "更新计划")
}

func extractPlanQuestionsFromInput(inputObj map[string]any, callID string) []AssimilatedPlanQuestion {
	if inputObj == nil {
		return nil
	}
	var out []AssimilatedPlanQuestion
	parseOpts := func(rawOpts []any) []string {
		var opts []string
		for _, ro := range rawOpts {
			switch v := ro.(type) {
			case string:
				if strings.TrimSpace(v) != "" {
					opts = append(opts, strings.TrimSpace(v))
				}
			case map[string]any:
				lbl := firstMapString(v, "label", "title", "text", "value")
				desc := firstMapString(v, "description")
				if lbl != "" {
					if desc != "" {
						opts = append(opts, lbl+" — "+desc)
					} else {
						opts = append(opts, lbl)
					}
				}
			}
		}
		return opts
	}

	if qArr := firstMapSlice(inputObj, "questions"); len(qArr) > 0 {
		for idx, rq := range qArr {
			qm, _ := rq.(map[string]any)
			if qm == nil {
				continue
			}
			qText := firstMapString(qm, "question", "text", "prompt", "title")
			if qText == "" {
				continue
			}
			qID := firstMapString(qm, "id", "header")
			if qID == "" {
				qID = callID + "-q" + strconv.Itoa(idx+1)
			}
			out = append(out, AssimilatedPlanQuestion{
				ID:      qID,
				Text:    qText,
				Options: parseOpts(firstMapSlice(qm, "options", "choices")),
			})
		}
	}
	if len(out) == 0 {
		if qText := firstMapString(inputObj, "question", "prompt", "message"); qText != "" {
			out = append(out, AssimilatedPlanQuestion{
				ID:      firstNonEmptyStr(callID, "q-1"),
				Text:    qText,
				Options: parseOpts(firstMapSlice(inputObj, "options", "choices")),
			})
		}
	}
	return out
}

// opaqueIDRe: a bare id (a UUID or a long hex token), not a name a person reads.
var opaqueIDRe = regexp.MustCompile(`^(?:[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}|[0-9a-fA-F]{16,})$`)

func extractAssimilatedSubagents(
	callID string,
	rawTool string,
	adapterTitle string,
	inputObj map[string]any,
	outputDetail string,
	isRunning bool,
	isFailed bool,
	durationMs uint64,
) []AssimilatedSubagent {
	return extractAssimilatedSubagentsWithProfile(nil, callID, rawTool, adapterTitle, inputObj, outputDetail, isRunning, isFailed, durationMs)
}

func extractAssimilatedSubagentsWithProfile(
	profile *ToolAssimilationProfile,
	callID string,
	rawTool string,
	adapterTitle string,
	inputObj map[string]any,
	outputDetail string,
	isRunning bool,
	isFailed bool,
	durationMs uint64,
) []AssimilatedSubagent {
	status := "completed"
	if isRunning {
		status = "running"
	} else if isFailed {
		status = "failed"
	}
	cleanTool := UnwrapToolNameWithProfile(profile, rawTool)
	subType := firstMapString(inputObj, "subagent_type", "subagentType", "typeName", "TypeName", "agent_type", "tool", "action")
	if subType == "" {
		subType = cleanTool
	}
	name := firstMapString(inputObj, "name", "to", "role", "Role", "recipient", "Recipient")
	opaqueName := name != "" && opaqueIDRe.MatchString(name)
	title := firstMapString(inputObj, "description", "Description", "role", "Role", "title", "brief", "subject")
	if title == "" {
		if name != "" && !opaqueName {
			title = name
		} else {
			title = cleanToolTitle(cleanTool)
		}
	}
	model := firstMapString(inputObj, "model", "Model")
	prompt := firstMapString(inputObj, "prompt", "Prompt", "message", "Message", "brief", "result")
	// Nothing in the input names it: a detached dispatch reads as its task's first line; any other call takes
	// the adapter's title when that says more than the tool name.
	if (title == "" || title == cleanToolTitle(cleanTool)) && (name == "" || opaqueName) {
		at := strings.TrimSpace(adapterTitle)
		switch {
		case (profile.IsDetachedSubagentDispatch(cleanTool) || opaqueName) && strings.TrimSpace(prompt) != "":
			title = truncateRunes(strings.TrimSpace(strings.SplitN(strings.TrimSpace(prompt), "\n", 2)[0]), 80)
		case at != "" && !strings.EqualFold(at, cleanTool) && !strings.EqualFold(at, rawTool) && at != cleanToolTitle(cleanTool) &&
			!strings.EqualFold(at, "Run "+rawTool):
			title = truncateRunes(at, 80)
		}
	}
	bg := false
	if inputObj != nil {
		for _, k := range []string{"run_in_background", "background", "async"} {
			if b, ok := inputObj[k].(bool); ok && b {
				bg = true
			}
		}
	}
	id := firstMapString(inputObj, "agent_id", "conversationId", "Recipient", "recipient")
	if id == "" {
		if rArr := firstMapSlice(inputObj, "receiverThreadIds"); len(rArr) > 0 {
			if s, ok := rArr[0].(string); ok && strings.TrimSpace(s) != "" {
				id = strings.TrimSpace(s)
			}
		}
	}
	if id == "" {
		id = firstNonEmptyStr(callID, "subagent-1")
	}
	res := ""
	if !isRunning {
		res = strings.TrimSpace(outputDetail)
	}
	return []AssimilatedSubagent{{
		ID:           id,
		Title:        truncateRunes(title, 96),
		SubagentType: subType,
		Name:         name,
		Model:        model,
		Detail:       truncateRunes(prompt, 240),
		Status:       status,
		Result:       truncateRunes(res, 4000),
		IsRunning:    isRunning,
		Background:   bg,
		Inline:       true,
		RuntimeMs:    durationMs,
	}}
}
