package node

import (
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	commonv1 "vantaloom.dev/proto/gen/vantaloom/common/v1"
)

// ParseWorkspaceURI parses a workspace root string.
// Accepts plain local paths as well as "machine://<nodeId>/<path>" (or "vantaloom://<nodeId>/<path>").
// IMPORTANT: Never calls filepath.Clean on remote paths so POSIX/Windows separators stay intact across OSes.
func ParseWorkspaceURI(raw string, selfNodeID string) (nodeID string, nativePath string, isRemote bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return LocalID, "", false
	}
	lower := strings.ToLower(trimmed)
	var rest string
	switch {
	case strings.HasPrefix(lower, "machine://"):
		rest = trimmed[len("machine://"):]
	case strings.HasPrefix(lower, "vantaloom://") && !strings.HasPrefix(lower, "vantaloom://sessions/") && !strings.HasPrefix(lower, "vantaloom://machines/"):
		rest = trimmed[len("vantaloom://"):]
	default:
		return LocalID, trimmed, false
	}

	slash := strings.IndexByte(rest, '/')
	var hostPart, pathPart string
	if slash < 0 {
		hostPart = rest
		pathPart = "/"
	} else {
		hostPart = rest[:slash]
		pathPart = rest[slash+1:]
	}
	if decodedHost, err := url.PathUnescape(hostPart); err == nil && decodedHost != "" {
		hostPart = decodedHost
	}
	if decodedPath, err := url.PathUnescape(pathPart); err == nil {
		pathPart = decodedPath
	}

	normalizedPath := normalizeRemoteNativePath(pathPart)
	cleanHost := NormalizeID(hostPart)
	if IsLocal(cleanHost, selfNodeID) {
		return LocalID, normalizedPath, false
	}
	return cleanHost, normalizedPath, true
}

func normalizeRemoteNativePath(p string) string {
	if p == "" {
		return "/"
	}
	// Strip leading slashes before a Windows drive letter, e.g. "/D:/repo" or "D:/repo".
	stripped := strings.TrimLeft(p, "/")
	if len(stripped) >= 2 && ((stripped[0] >= 'A' && stripped[0] <= 'Z') || (stripped[0] >= 'a' && stripped[0] <= 'z')) && stripped[1] == ':' {
		if len(stripped) == 2 {
			return stripped + `\`
		}
		return stripped
	}
	if strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "/") {
		return p
	}
	return "/" + p
}

// FormatWorkspaceURI encodes a remote machine workspace path into canonical "machine://<nodeId>/<path>".
func FormatWorkspaceURI(nodeID, nativePath string) string {
	cleanNode := NormalizeID(nodeID)
	p := strings.TrimSpace(nativePath)
	if cleanNode == LocalID {
		return p
	}
	p = strings.TrimPrefix(p, "/")
	return "machine://" + cleanNode + "/" + p
}

// PartitionWorkspaces separates workspace roots and explicit remote mounts into:
//   - localRoots: cleaned with the current OS's filepath.Clean (safe for local cwd & --add-dir)
//   - remoteMounts: explicit mounts, including local read-only paths which cannot be writable roots
//   - remoteNodeIDs: sorted/ordered unique remote node IDs referenced by any remote mount
func PartitionWorkspaces(
	rawRoots []string,
	explicitRemote []*commonv1.MachinePath,
	selfNodeID string,
) (localRoots []string, remoteMounts []*commonv1.MachinePath, remoteNodeIDs []string) {
	seenLocal := make(map[string]bool)
	var localReadOnly map[string]bool
	type remoteKey struct {
		node string
		path string
	}
	seenRemote := make(map[remoteKey]int)

	addLocal := func(p string) {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			return
		}
		cleaned := filepath.Clean(trimmed)
		if !seenLocal[cleaned] {
			seenLocal[cleaned] = true
			localRoots = append(localRoots, cleaned)
		}
	}

	addRemote := func(nodeID, path, label string, readOnly bool) {
		cleanNode := NormalizeID(nodeID)
		cleanPath := strings.TrimSpace(path)
		if cleanPath == "" {
			return
		}
		local := IsLocal(cleanNode, selfNodeID)
		if local {
			if !readOnly {
				addLocal(cleanPath)
				return
			}
			// Keep the restriction even when the URI and the explicit
			// mount use different aliases for this machine.
			cleanNode = NormalizeID(selfNodeID)
			cleanPath = filepath.Clean(cleanPath)
			if localReadOnly == nil {
				localReadOnly = make(map[string]bool)
			}
			localReadOnly[cleanPath] = true
		}
		key := remoteKey{node: cleanNode, path: cleanPath}
		if idx, exists := seenRemote[key]; exists {
			if label != "" && remoteMounts[idx].Label == "" {
				remoteMounts[idx].Label = label
			}
			if readOnly {
				remoteMounts[idx].ReadOnly = true
			}
			return
		}
		seenRemote[key] = len(remoteMounts)
		remoteMounts = append(remoteMounts, &commonv1.MachinePath{
			NodeId:   cleanNode,
			Path:     cleanPath,
			Label:    label,
			ReadOnly: readOnly,
		})
		if !local && !slices.Contains(remoteNodeIDs, cleanNode) {
			remoteNodeIDs = append(remoteNodeIDs, cleanNode)
		}
	}

	for _, raw := range rawRoots {
		nID, p, isRemote := ParseWorkspaceURI(raw, selfNodeID)
		if isRemote {
			addRemote(nID, p, "", false)
		} else {
			addLocal(p)
		}
	}
	for _, m := range explicitRemote {
		if m == nil {
			continue
		}
		addRemote(m.GetNodeId(), m.GetPath(), m.GetLabel(), m.GetReadOnly())
	}
	if len(localReadOnly) > 0 {
		localRoots = slices.DeleteFunc(localRoots, func(path string) bool { return localReadOnly[path] })
	}
	return localRoots, remoteMounts, remoteNodeIDs
}

// ValidatePortableRelPath validates a forward-slash relative path received from a peer or archive entry
// before joining it onto a destination directory across operating systems (e.g. Linux -> Windows).
// It rejects empty paths, leading/trailing slashes, empty/dot/dot-dot segments, backslashes, colons,
// control characters (< 0x20), and Windows reserved device basenames (CON, PRN, AUX, NUL, COM1..9, LPT1..9).
func ValidatePortableRelPath(rel string) error {
	if rel == "" {
		return fmt.Errorf("relative path must not be empty")
	}
	if strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, `\`) {
		return fmt.Errorf("relative path %q must not start with a path separator", rel)
	}
	if strings.HasSuffix(rel, "/") || strings.HasSuffix(rel, `\`) {
		return fmt.Errorf("relative path %q must not end with a path separator", rel)
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("relative path %q contains invalid traversal segment %q", rel, seg)
		}
		for i := 0; i < len(seg); i++ {
			b := seg[i]
			if b < 0x20 || b == '\\' || b == ':' {
				return fmt.Errorf("relative path %q contains unsafe character in segment %q", rel, seg)
			}
		}
		if isWindowsReservedDeviceSegment(seg) {
			return fmt.Errorf("relative path %q contains Windows reserved device segment %q", rel, seg)
		}
	}
	return nil
}

func isWindowsReservedDeviceSegment(seg string) bool {
	stem := seg
	if dot := strings.IndexByte(stem, '.'); dot >= 0 {
		stem = stem[:dot]
	}
	stem = strings.TrimRight(stem, " .")
	switch strings.ToUpper(stem) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	default:
		return false
	}
}
