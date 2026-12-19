package llmwire

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	mgv1 "vantaloom.dev/proto/gen/vantaloom/plugins/model_gateway/v1"
)

type schemaPropMap map[string]string // propertyName -> JSON schema type ("string"|"integer"|"number"|"boolean"|"array"|"object")

func parseToolSchemaTypes(tools []*mgv1.CanonicalToolDefinition) (map[string]schemaPropMap, map[string]*mgv1.CanonicalToolDefinition) {
	propTypes := make(map[string]schemaPropMap, len(tools))
	byName := make(map[string]*mgv1.CanonicalToolDefinition, len(tools))
	for _, t := range tools {
		if t == nil || strings.TrimSpace(t.GetName()) == "" {
			continue
		}
		name := strings.TrimSpace(t.GetName())
		byName[name] = t
		var raw struct {
			Properties map[string]struct {
				Type any `json:"type"`
			} `json:"properties"`
		}
		pm := make(schemaPropMap)
		if s := strings.TrimSpace(t.GetInputSchemaJson()); s != "" && json.Unmarshal([]byte(s), &raw) == nil {
			for k, v := range raw.Properties {
				switch tv := v.Type.(type) {
				case string:
					pm[k] = strings.ToLower(tv)
				case []any:
					for _, elem := range tv {
						if es, ok := elem.(string); ok && es != "null" {
							pm[k] = strings.ToLower(es)
							break
						}
					}
				}
			}
		}
		propTypes[name] = pm
	}
	return propTypes, byName
}

func coerceXMLParamValue(rawVal string, expectedType string) any {
	trimmed := strings.TrimSpace(rawVal)
	switch expectedType {
	case "integer":
		if n, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
			return n
		}
		if f, err := strconv.ParseFloat(trimmed, 64); err == nil && float64(int64(f)) == f {
			return int64(f)
		}
	case "number":
		if f, err := strconv.ParseFloat(trimmed, 64); err == nil {
			return f
		}
	case "boolean":
		switch strings.ToLower(trimmed) {
		case "true", "1", "yes":
			return true
		case "false", "0", "no":
			return false
		}
	case "array":
		if strings.HasPrefix(trimmed, "[") {
			var arr []any
			if json.Unmarshal([]byte(trimmed), &arr) == nil {
				return arr
			}
		}
	case "object":
		if strings.HasPrefix(trimmed, "{") {
			var obj map[string]any
			if json.Unmarshal([]byte(trimmed), &obj) == nil {
				return obj
			}
		}
	}
	return rawVal
}

func stripSingleOuterNewline(s string) string {
	if strings.HasPrefix(s, "\r\n") {
		s = s[2:]
	} else if strings.HasPrefix(s, "\n") {
		s = s[1:]
	}
	if strings.HasSuffix(s, "\r\n") {
		s = s[:len(s)-2]
	} else if strings.HasSuffix(s, "\n") {
		s = s[:len(s)-1]
	}
	return s
}

var weakToolNameAliases = map[string]string{
	"read":            "vantaloom_read_file",
	"read_file":       "vantaloom_read_file",
	"readfile":        "vantaloom_read_file",
	"view_file":       "vantaloom_read_file",
	"cat":             "vantaloom_read_file",
	"open_file":       "vantaloom_read_file",
	"write":           "vantaloom_write_file",
	"write_file":      "vantaloom_write_file",
	"writefile":       "vantaloom_write_file",
	"create_file":     "vantaloom_write_file",
	"save_file":       "vantaloom_write_file",
	"edit":            "vantaloom_edit_file",
	"edit_file":       "vantaloom_edit_file",
	"editfile":        "vantaloom_edit_file",
	"multi_edit":      "vantaloom_edit_file",
	"multiedit":       "vantaloom_edit_file",
	"str_replace":     "vantaloom_edit_file",
	"replace_in_file": "vantaloom_edit_file",
	"glob":            "vantaloom_glob",
	"find_files":      "vantaloom_glob",
	"list_files":      "vantaloom_glob",
	"file_search":     "vantaloom_glob",
	"grep":            "vantaloom_grep",
	"rg":              "vantaloom_grep",
	"ripgrep":         "vantaloom_grep",
	"search_files":    "vantaloom_grep",
	"search_text":     "vantaloom_grep",
	"exec":            "vantaloom_exec",
	"bash":            "vantaloom_exec",
	"sh":              "vantaloom_exec",
	"shell":           "vantaloom_exec",
	"terminal":        "vantaloom_exec",
	"run_command":     "vantaloom_exec",
	"execute_command": "vantaloom_exec",
	"process_output":  "vantaloom_process_output",
	"shell_output":    "vantaloom_process_output",
	"read_process":    "vantaloom_process_output",
	"process_input":   "vantaloom_process_input",
	"write_stdin":     "vantaloom_process_input",
	"send_input":      "vantaloom_process_input",
	"process_kill":    "vantaloom_process_kill",
	"kill_process":    "vantaloom_process_kill",
	"kill_shell":      "vantaloom_process_kill",
	"todo_write":      "update_plan",
	"todowrite":       "update_plan",
	"update_todo":     "update_plan",
	"plan":            "update_plan",
}

var weakParamAliases = map[string][]string{
	"path":        {"file_path", "filepath", "target_file", "filename", "file"},
	"old_string":  {"old_str", "oldText", "old_text", "target", "search", "find"},
	"new_string":  {"new_str", "newText", "new_text", "replacement", "replace"},
	"replace_all": {"replaceAll", "all"},
	"command":     {"cmd", "script", "command_line", "commandLine"},
	"cwd":         {"workdir", "working_directory", "workingDirectory", "directory"},
	"dir":         {"directory", "folder", "cwd", "path"},
	"line":        {"start_line", "startLine", "offset", "from_line"},
	"limit":       {"num_lines", "max_lines", "line_count", "count"},
	"pattern":     {"query", "regex", "glob", "search"},
	"shell_id":    {"shellId", "terminal_id", "terminalId", "pid", "session_id"},
	"from_offset": {"fromOffset", "offset", "cursor"},
	"wait_ms":     {"waitMs", "timeout_ms", "timeoutMs"},
	"input":       {"stdin", "text", "data"},
}

// NormalizeWeakModelToolCall resolves common weak-model tool name hallucinations (e.g. `bash` -> `vantaloom_exec`,
// `read_file` -> `vantaloom_read_file`) and parameter key aliases (`file_path` -> `path`, `old_str` -> `old_string`)
// against the active `tools` schema catalog without ever overriding an exact registered tool or property!
func NormalizeWeakModelToolCall(rawName string, rawArgsJSON string, tools []*mgv1.CanonicalToolDefinition) (string, string) {
	name := strings.TrimSpace(rawName)
	propTypes, byName := parseToolSchemaTypes(tools)

	if _, exact := byName[name]; !exact {
		lower := strings.ToLower(name)
		// Case-insensitive exact match first
		for regName := range byName {
			if strings.ToLower(regName) == lower {
				name = regName
				break
			}
		}
		if _, exactAfterCase := byName[name]; !exactAfterCase {
			if target, ok := weakToolNameAliases[lower]; ok {
				if _, targetRegistered := byName[target]; targetRegistered || len(byName) == 0 {
					name = target
				}
			} else if _, hasPrefixed := byName["vantaloom_"+lower]; hasPrefixed {
				name = "vantaloom_" + lower
			}
		}
	}

	repaired := WireSafeToolArguments(rawArgsJSON)
	var obj map[string]any
	if json.Unmarshal([]byte(repaired), &obj) != nil || obj == nil {
		return name, repaired
	}

	schemaProps := propTypes[name]
	if len(schemaProps) > 0 {
		changed := false
		for canonicalKey, expectedType := range schemaProps {
			if existing, exists := obj[canonicalKey]; exists {
				// Coerce stringified primitives ("100" -> 100, "true" -> true) when weak models quote numbers/booleans!
				if strVal, isStr := existing.(string); isStr && expectedType != "string" && expectedType != "" {
					coerced := coerceXMLParamValue(strVal, expectedType)
					if _, stillStr := coerced.(string); !stillStr {
						obj[canonicalKey] = coerced
						changed = true
					}
				}
				continue
			}
			for _, alias := range weakParamAliases[canonicalKey] {
				if _, aliasIsSchemaProp := schemaProps[alias]; aliasIsSchemaProp {
					continue
				}
				if val, hasAlias := obj[alias]; hasAlias {
					if strVal, isStr := val.(string); isStr && expectedType != "string" && expectedType != "" {
						val = coerceXMLParamValue(strVal, expectedType)
					}
					obj[canonicalKey] = val
					delete(obj, alias)
					changed = true
					break
				}
			}
		}
		// Special convenience for `vantaloom_read_file`: if weak model sent `end_line` + `line` (or `start_line`) without `limit`, compute `limit = end_line - line + 1`!
		if name == "vantaloom_read_file" {
			if _, hasLimit := obj["limit"]; !hasLimit {
				for _, endKey := range []string{"end_line", "endLine", "to_line"} {
					if rawEnd, ok := obj[endKey]; ok {
						endInt := toInt64(rawEnd)
						startInt := int64(1)
						if rawStart, hasS := obj["line"]; hasS {
							if s := toInt64(rawStart); s > 0 {
								startInt = s
							}
						}
						if endInt >= startInt {
							obj["limit"] = endInt - startInt + 1
							delete(obj, endKey)
							changed = true
						}
						break
					}
				}
			}
		}
		if changed {
			if b, err := marshalJSONNoEscape(obj); err == nil {
				return name, string(b)
			}
		}
	}
	return name, repaired
}

func marshalJSONNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	out := buf.Bytes()
	if len(out) > 0 && out[len(out)-1] == '\n' {
		out = out[:len(out)-1]
	}
	return out, nil
}

func toInt64(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case float64:
		return int64(x)
	case json.Number:
		n, _ := x.Int64()
		return n
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n
	default:
		return 0
	}
}
