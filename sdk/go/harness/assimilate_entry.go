package harness

import (
	"bytes"
	"encoding/json"
	"strings"

	"vantaloom.dev/sdk/go/acp"
)

// AssimilateToolUpdate transforms a raw or partially-populated ACP `NormalizedUpdate` (optionally merged
// with previously tracked `prevToolName`, `prevKind`, `prevRawInput`) into a Vantaloom-native
// `AssimilatedToolEvent` using canonical rules. Prefer `AssimilateToolUpdateWithProfile` when the session's
// adapter declared a `ToolAssimilationProfile`.
func AssimilateToolUpdate(
	u acp.NormalizedUpdate,
	prevToolName string,
	prevACPKind string,
	prevRawInput string,
	startedAtUnixMs int64,
	durationMs uint64,
	defaultRoot string,
	workspaceRoots []string,
) AssimilatedToolEvent {
	return AssimilateToolUpdateWithProfile(nil, u, prevToolName, prevACPKind, prevRawInput, startedAtUnixMs, durationMs, defaultRoot, workspaceRoots)
}

// AssimilateToolUpdateWithProfile transforms an ACP `NormalizedUpdate` into a Vantaloom-native `AssimilatedToolEvent`,
// consulting the session adapter's declarative `ToolAssimilationProfile` first (B2).
func AssimilateToolUpdateWithProfile(
	profile *ToolAssimilationProfile,
	u acp.NormalizedUpdate,
	prevToolName string,
	prevACPKind string,
	prevRawInput string,
	startedAtUnixMs int64,
	durationMs uint64,
	defaultRoot string,
	workspaceRoots []string,
) AssimilatedToolEvent {
	rawTool := extractToolNameFromMeta(u.Meta)
	if rawTool == "" {
		rawTool = prevToolName
	}
	if rawTool == "" {
		rawTool = ToolNameFromTitle(u.Title)
	}
	if rawTool == "" {
		// "Run <tool>" naming a tool the adapter declared (Antigravity's permission requests carry no tool name): that
		// tool, not a command line called "<tool>" (L81).
		if rest, ok := strings.CutPrefix(strings.TrimSpace(u.Title), "Run "); ok {
			if _, known := profile.Lookup(strings.TrimSpace(rest)); known {
				rawTool = strings.TrimSpace(rest)
			}
		}
	}
	acpKindHint := u.ToolKind
	if acpKindHint == "" {
		acpKindHint = prevACPKind
	}

	rawInputBytes := bytes.TrimSpace(u.RawInput)
	if (len(rawInputBytes) == 0 || bytes.Equal(rawInputBytes, []byte("null"))) && strings.TrimSpace(prevRawInput) != "" {
		rawInputBytes = []byte(prevRawInput)
	}

	var inputObj map[string]any
	var rawInputStringScalar string
	if len(rawInputBytes) > 0 {
		if json.Unmarshal(rawInputBytes, &inputObj) != nil {
			_ = json.Unmarshal(rawInputBytes, &rawInputStringScalar)
		}
	}

	// Detect canonical tool identity from input schema when an ACP update omits `_meta.toolName`.
	inferredFreeformPatch := false
	if rawTool == "" {
		if strings.Contains(rawInputStringScalar, "*** Begin Patch") || strings.Contains(firstMapString(inputObj, "patch", "input"), "*** Begin Patch") {
			rawTool = "vantaloom_edit_file"
			inferredFreeformPatch = true
		} else if len(firstMapSlice(inputObj, "questions")) > 0 {
			rawTool = "ask_user"
		} else if len(firstMapSlice(inputObj, "todos", "plan", "steps")) > 0 {
			rawTool = "vantaloom_plan"
		} else if firstMapString(inputObj, "command", "cmd", "commandLine", "script") != "" {
			rawTool = "vantaloom_exec"
		} else if firstMapString(inputObj, "old_string", "old_str", "new_string", "new_str", "target", "replacement") != "" || len(firstMapSlice(inputObj, "edits")) > 0 {
			rawTool = "vantaloom_edit_file"
		} else if firstMapString(inputObj, "pattern", "query") != "" {
			rawTool = "vantaloom_grep"
		} else if firstMapString(inputObj, "file_path", "path", "target_file", "filePath", "absolutePath", "notebook_path", "notebookPath") != "" && firstMapHasKey(inputObj, "content", "new_source") {
			rawTool = "vantaloom_write_file"
		} else if firstMapString(inputObj, "directoryPath", "directory", "dir") != "" && firstMapString(inputObj, "file_path", "path", "target_file", "filePath", "absolutePath") == "" {
			rawTool = "vantaloom_explore"
		} else if firstMapString(inputObj, "file_path", "path", "target_file", "filePath", "absolutePath", "notebook_path", "notebookPath", "url") != "" {
			rawTool = "vantaloom_read_file"
		}
	}

	flowKind, actionLabel, acpKind, canonicalTool, trait := ClassifyToolWithProfile(profile, rawTool, acpKindHint, u.Title)
	if inferredFreeformPatch && trait == ToolTraitNone {
		trait = ToolTraitFreeformPatch
	}
	if trait == ToolTraitActionArg {
		flowKind, actionLabel, canonicalTool = applyActionArg(flowKind, actionLabel, canonicalTool, UnwrapToolNameWithProfile(profile, rawTool), inputObj)
	}
	rec := ReconstructDiffAndLocations(acp.NormalizedUpdate{
		Locations: u.Locations,
		ToolItems: u.ToolItems,
		RawInput:  rawInputBytes,
	}, defaultRoot, workspaceRoots)

	detail := extractAssimilatedOutputText(u)

	ev := AssimilatedToolEvent{
		FlowKind:      flowKind,
		ActionLabel:   actionLabel,
		ACPKind:       acpKind,
		CanonicalTool: canonicalTool,
		OriginTool:    firstNonEmptyStr(rawTool, canonicalTool),
		Detail:        detail,
	}

	switch flowKind {
	case "plan":
		if canonicalTool == acp.GoalToolName {
			assimilateGoal(&ev, inputObj)
			break
		}
		entries := extractPlanEntriesFromInput(inputObj)
		ev.PlanEntries = entries
		ev.PlanSteps = planEntriesToSteps(entries)
		ev.Title = summarizePlanTitle(entries, inputObj, u.Title, rawTool)
		if len(ev.PlanSteps) > 0 {
			if explanation := firstMapString(inputObj, "explanation", "summary", "description"); explanation != "" {
				ev.Detail = explanation
			} else {
				ev.Detail = ""
			}
		}
		ev.CanonicalArgsJSON = marshalCanonicalArgs(map[string]any{"plan": entries})

	case "plan-question":
		ev.Questions = extractPlanQuestionsFromInput(inputObj, u.ToolCallID)
		if len(ev.Questions) > 0 {
			ev.Title = truncateRunes(ev.Questions[0].Text, 80)
		} else {
			ev.Title = cleanDisplayTitleWithProfile(profile, u.Title, rawTool, "向用户提问")
		}
		ev.CanonicalArgsJSON = rawOrEmptyObject(rawInputBytes)

	case "subagent":
		isRunning := u.Status == "" || u.Status == "in_progress" || u.Status == "pending"
		isFailed := u.Status == "failed" || u.Status == "cancelled"
		ev.Subagents = extractAssimilatedSubagentsWithProfile(profile, u.ToolCallID, rawTool, u.Title, inputObj, detail, isRunning, isFailed, durationMs)
		if len(ev.Subagents) > 0 {
			switch {
			case trait == ToolTraitActionArg:
				ev.Subagents[0].Action = subagentActionArg(inputObj)
			case actionLabel == subagentOrchestrateLabel:
				ev.Subagents[0].Action = "orchestrate"
			}
			ev.Title = ev.Subagents[0].Title
		} else {
			ev.Title = cleanDisplayTitleWithProfile(profile, u.Title, rawTool, "调用子代理")
		}
		ev.CanonicalArgsJSON = rawOrEmptyObject(rawInputBytes)

	case "agent":
		if isOrchestrationTool(canonicalTool) {
			assimilateOrchestration(&ev, canonicalTool, inputObj, detail)
		} else {
			ev.Title = cleanDisplayTitleWithProfile(profile, u.Title, cleanToolTitleWithProfile(profile, canonicalTool), "调用工具")
			ev.CanonicalArgsJSON = rawOrEmptyObject(rawInputBytes)
		}

	case "skill", "memory":
		skillName := firstMapString(inputObj, "skill", "name", "id", "key", "query")
		if canonicalTool == updateMemoryToolName {
			skillName = truncateRunes(firstMapString(inputObj, "text", "old_text"), 80)
		}
		if skillName == "" {
			skillName = cleanDisplayTitleWithProfile(profile, u.Title, rawTool, actionLabel)
		}
		ev.Title = skillName
		ev.CanonicalArgsJSON = rawOrEmptyObject(rawInputBytes)

	case "browser":
		action := firstMapString(inputObj, "action", "url", "query")
		unwrapped := UnwrapToolNameWithProfile(profile, rawTool)
		if isBrowserToolName(strings.ToLower(unwrapped)) {
			action = browserToolTitle(unwrapped, inputObj)
		}
		if action != "" {
			ev.Title = action
		} else {
			ev.Title = cleanDisplayTitleWithProfile(profile, u.Title, rawTool, "浏览器操作")
		}
		ev.CanonicalArgsJSON = rawOrEmptyObject(rawInputBytes)

	case "read":
		rawURL := firstMapString(inputObj, "url", "uri")
		if trait == ToolTraitMCPResource {
			ev.Title = strings.Join(nonEmptyStrings(firstMapString(inputObj, "server", "serverName", "server_name"), strings.TrimSpace(rawURL)), " · ")
			if ev.Title == "" {
				ev.Title = cleanDisplayTitleWithProfile(profile, u.Title, rawTool, "MCP")
			}
			ev.CanonicalArgsJSON = rawOrEmptyObject(rawInputBytes)
		} else if isHTTPURLStr(rawURL) {
			ev.Title = strings.TrimSpace(rawURL)
			ev.CanonicalArgsJSON = marshalCanonicalArgs(map[string]any{"url": strings.TrimSpace(rawURL)})
		} else {
			ev.Files = buildReadOrExploreFiles(inputObj, rec, u.Title, actionLabel == "探索", defaultRoot, workspaceRoots)
			if len(ev.Files) > 0 {
				if actionLabel == "探索" {
					ev.Title = displayRelOrBase(ev.Files[0].Path, defaultRoot, true)
				} else {
					ev.Title = ev.Files[0].Name
				}
				cArgs := map[string]any{"path": ev.Files[0].Path}
				if off := firstMapInt(inputObj, "offset", "start_line", "line", "startLine"); off > 0 {
					cArgs["start_line"] = off
				}
				if lim := firstMapInt(inputObj, "limit", "max_lines"); lim > 0 {
					cArgs["limit"] = lim
				}
				ev.CanonicalArgsJSON = marshalCanonicalArgs(cArgs)
				if name, ok := skillOfManifestRead(ev.Files, actionLabel); ok {
					ev.FlowKind, ev.ActionLabel, ev.Title = "skill", "技能", name
				}
			} else {
				ev.Title = cleanDisplayTitleWithProfile(profile, u.Title, rawTool, "文件")
				ev.CanonicalArgsJSON = rawOrEmptyObject(rawInputBytes)
			}
		}

	case "search":
		query := firstMapString(inputObj, "pattern", "query", "glob", "search", "q")
		if query == "" {
			if qArr := firstMapSlice(inputObj, "queries"); len(qArr) > 0 {
				var qs []string
				for _, qi := range qArr {
					if qsStr, ok := qi.(string); ok && strings.TrimSpace(qsStr) != "" {
						qs = append(qs, strings.TrimSpace(qsStr))
					}
				}
				query = strings.Join(qs, ", ")
			}
		}
		if query == "" {
			query = stripLeadingVerb(u.Title, "grep", "glob", "search", "find", "搜索")
		}
		if query == "" {
			query = "*"
		}
		ev.Title = query
		if trait == ToolTraitCatalogSearch {
			if names, ok := strings.CutPrefix(query, "select:"); ok {
				ev.ActionLabel = "加载工具"
				ev.Title = toolSearchSelectTitleWithProfile(profile, names)
			}
		}
		if trait == ToolTraitCatalogSearch || trait == ToolTraitWebSearch {
			ev.Files = nil
		} else {
			ev.Files = extractSearchMatchedFiles(detail, rec, defaultRoot, workspaceRoots)
		}
		cArgs := map[string]any{"pattern": query}
		if p := firstMapString(inputObj, "path", "dir", "directory", "cwd"); p != "" {
			cArgs["path"] = p
		}
		if inc := firstMapString(inputObj, "include", "glob"); inc != "" && inc != query {
			cArgs["include"] = inc
		}
		ev.CanonicalArgsJSON = marshalCanonicalArgs(cArgs)

	case "change":
		files, primaryDiff, totalAdd, totalDel := buildChangeFilesAndUnifiedDiffs(trait, inputObj, rawInputStringScalar, rec, defaultRoot, workspaceRoots)
		ev.Files = files
		ev.PrimaryDiff = primaryDiff
		if len(files) > 0 {
			ev.TotalAdditions = &totalAdd
			ev.TotalDeletions = &totalDel
			ev.Title = files[0].Name
			if ev.Detail == "" && primaryDiff != "" {
				ev.Detail = primaryDiff
			}
			cArgs := map[string]any{"path": files[0].Path}
			if primaryDiff != "" {
				cArgs["diff"] = truncateRunes(primaryDiff, 8192)
			}
			ev.CanonicalArgsJSON = marshalCanonicalArgs(cArgs)
		} else {
			ev.Title = cleanDisplayTitleWithProfile(profile, u.Title, rawTool, "修改文件")
			ev.CanonicalArgsJSON = rawOrEmptyObject(rawInputBytes)
		}

	default: // "tool" (Shell / Command / Custom MCP tool)
		if canonicalTool == "vantaloom_wait" {
			assimilateWait(&ev, inputObj, rawInputBytes)
			break
		}
		if isTerminalTool(canonicalTool) {
			assimilateTerminalTool(&ev, canonicalTool, u, inputObj, rawInputBytes, startedAtUnixMs, durationMs)
			break
		}
		if action := processActionOf(canonicalTool); action != "" {
			assimilateProcessTool(&ev, action, u, inputObj, startedAtUnixMs, durationMs)
			break
		}
		if server, tool, ok := MCPToolParts(canonicalTool); ok {
			ev.Title = server + " · " + tool
			ev.CanonicalArgsJSON = rawOrEmptyObject(rawInputBytes)
			break
		}
		if title, ok := namedToolTitle(canonicalTool, inputObj); ok {
			ev.Title, ev.CanonicalArgsJSON = title, rawOrEmptyObject(rawInputBytes)
			break
		}
		if canonicalTool == installMCPServerToolName {
			ev.Title = firstNonEmptyStr(firstMapString(inputObj, "name"), cleanDisplayTitleWithProfile(profile, u.Title, rawTool, "MCP"))
			ev.CanonicalArgsJSON = rawOrEmptyObject(rawInputBytes)
			break
		}
		// A named tool's title is not a command line (Antigravity titles every tool "Run <tool>"): only a command tool, or
		// a call with no tool name at all, may take its command from the title.
		cmdTitle := u.Title
		if rawTool != "" && canonicalTool != "vantaloom_exec" {
			cmdTitle = ""
		}
		cmdStr, descStr, cwdStr := extractShellCommandAndDesc(inputObj, cmdTitle, defaultRoot)
		if canonicalTool == "vantaloom_exec" || cmdStr != "" {
			if cmdStr == "" {
				cmdStr = cleanDisplayTitleWithProfile(profile, u.Title, rawTool, "command")
			}
			if ev.ActionLabel == "工具" {
				ev.ActionLabel = "运行"
			}
			ev.Title = firstNonEmptyStr(descStr, summarizeCommandTitle(cmdStr))
			st := "completed"
			if u.Status == "" || u.Status == "in_progress" || u.Status == "pending" {
				st = "running"
			} else if u.Status == "failed" || u.Status == "cancelled" {
				st = "failed"
			}
			exitCode := extractExitCode(u.Meta, u.RawOutput)
			ev.ShellMeta = &AssimilatedShellMeta{
				Command:     cmdStr,
				Cwd:         cwdStr,
				Status:      st,
				ExitCode:    exitCode,
				DurationMs:  durationMs,
				StartedAtMs: startedAtUnixMs,
				Purpose:     ClampCommandPurpose(descStr),
				ShellID:     firstMapString(inputObj, "shell_id", "shellId"),
			}
			enrichExecFromSnapshot(&ev, u)
			cArgs := map[string]any{"command": cmdStr}
			if cwdStr != "" {
				cArgs["cwd"] = cwdStr
			}
			ev.CanonicalArgsJSON = marshalCanonicalArgs(cArgs)
		} else {
			ev.Title = genericToolTitle(profile, actionLabel, canonicalTool, rawTool, u.Title, inputObj)
			ev.CanonicalArgsJSON = rawOrEmptyObject(rawInputBytes)
		}
	}

	return ev
}

func extractToolNameFromMeta(meta map[string]any) string {
	if meta == nil {
		return ""
	}
	for _, k := range []string{"toolName", "name", "tool"} {
		if v, ok := meta[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func extractAssimilatedOutputText(u acp.NormalizedUpdate) string {
	for _, item := range u.ToolItems {
		if item.Type == "content" && item.Content != nil && item.Content.Text != "" {
			return item.Content.Text
		}
	}
	if len(u.RawOutput) > 0 && !bytes.Equal(bytes.TrimSpace(u.RawOutput), []byte("null")) {
		var s string
		if json.Unmarshal(u.RawOutput, &s) == nil {
			return s
		}
		var obj map[string]any
		if json.Unmarshal(u.RawOutput, &obj) == nil {
			if out := firstMapString(obj, "output", "stdout", "content", "text", "result", "aggregatedOutput"); out != "" {
				if stderr := firstMapString(obj, "stderr"); stderr != "" && !strings.Contains(out, stderr) {
					return out + "\n" + stderr
				}
				return out
			}
		}
		return string(u.RawOutput)
	}
	return ""
}

func toolSearchSelectTitle(names string) string {
	return toolSearchSelectTitleWithProfile(nil, names)
}

func toolSearchSelectTitleWithProfile(profile *ToolAssimilationProfile, names string) string {
	var out []string
	for _, n := range strings.Split(names, ",") {
		if n = UnwrapToolNameWithProfile(profile, strings.TrimSpace(n)); n != "" {
			out = append(out, n)
		}
	}
	return strings.Join(out, "、")
}
