package adapterkit

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	acphostv1 "vantaloom.dev/proto/gen/vantaloom/plugins/acp_host/v1"
)

// CopySkillFolders copies the conversation's skill folders (PrepareLaunchRequest.skill_folders, official subscription)
// into destDir/<name>/ — a skills directory in the layout the agents load natively (each folder holds a SKILL.md).
// Copies, not links: the agent reads its own snapshot, and the host restarts it when a skill changes.
func CopySkillFolders(folders []*acphostv1.SkillFolder, destDir string) error {
	if err := os.MkdirAll(destDir, 0o700); err != nil {
		return err
	}
	for _, f := range folders {
		name := strings.TrimSpace(f.GetName())
		src := strings.TrimSpace(f.GetDir())
		if name == "" || src == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
			return fmt.Errorf("skill folder %q: bad name", name)
		}
		if err := copyTree(src, filepath.Join(destDir, name)); err != nil {
			return fmt.Errorf("copy skill %q: %w", name, err)
		}
	}
	return nil
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		if !d.Type().IsRegular() {
			return nil // links and devices stay out of an agent's skill snapshot
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			_ = out.Close()
			return err
		}
		return out.Close()
	})
}
