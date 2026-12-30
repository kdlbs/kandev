package plugins

import (
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/plugins/manifest"
)

const (
	uiStagePrefix  = ".stage-"
	uiStageMarker  = ".stage.json"
	uiStagePayload = ".payload"
)

var uiStageBundle = regexp.MustCompile(`^[A-Za-z0-9_-]{1,252}[.]js$`)

type uiStage struct {
	Attempt string
	ID      string
	Version string
	Bundle  string
}

func beginUIStage(root *os.Root, attempt string, m *manifest.Manifest) error {
	if err := root.Mkdir(attempt, 0700); err != nil {
		return err
	}
	// Reserve the exact writable paths before extracting any package files.
	marker := uiStage{filepath.Base(attempt), m.ID, m.Version, filepath.Base(m.UI.Bundle)}
	if err := writeUIJSON(root, filepath.Join(attempt, uiStageMarker), marker); err != nil {
		_ = root.Remove(attempt)
		return err
	}
	if err := syncUIFolder(root, attempt); err != nil {
		return err
	}
	return syncUIFolder(root, uiDir)
}

func cleanUIStage(root *os.Root, attempt string) error {
	name := filepath.Base(attempt)
	token, ok := strings.CutPrefix(name, uiStagePrefix)
	if !ok || uuid.Validate(token) != nil {
		return errUIConflict
	}
	info, err := root.Lstat(attempt)
	if err != nil || !info.IsDir() {
		return errUIConflict
	}
	stage, err := root.OpenRoot(attempt)
	if err != nil {
		return err
	}
	err = clearUIStage(stage, info, name)
	if closeErr := stage.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return root.Remove(attempt)
}

func clearUIStage(stage *os.Root, expected fs.FileInfo, name string) error {
	info, err := stage.Stat(".")
	if err != nil || !os.SameFile(info, expected) {
		return errUIConflict
	}
	data, err := uiRead(stage, uiStageMarker, 4096)
	var marker uiStage
	if err != nil || json.Unmarshal(data, &marker) != nil || marker.Attempt != name ||
		!uiID.MatchString(marker.ID) || !uiID.MatchString(marker.Version) || !uiStageBundle.MatchString(marker.Bundle) {
		return errUIConflict
	}
	files, err := uiStageEntries(stage, marker)
	if err != nil {
		return err
	}
	for _, name := range slices.Backward(files) {
		if err := stage.Remove(name); err != nil {
			return err
		}
	}
	// Keep the marker until all owned payload paths are gone.
	if err := syncUIFolder(stage, "."); err != nil {
		return err
	}
	return stage.Remove(uiStageMarker)
}

func uiStageEntries(stage *os.Root, marker uiStage) ([]string, error) {
	versions := path.Join(marker.ID, "versions")
	version := path.Join(versions, marker.Version)
	allowed := map[string]bool{
		uiStageMarker: false, marker.ID: true, versions: true, path.Join(marker.ID, uiRecordFile): false,
	}
	for _, dir := range []string{uiStagePayload, version} {
		allowed[dir] = true
		allowed[path.Join(dir, uiBundleDir)] = true
		for _, name := range []string{manifestFileName, uiChecksumsFile, ownerFile, path.Join(uiBundleDir, marker.Bundle)} {
			allowed[path.Join(dir, name)] = false
		}
	}
	var files []string
	err := fs.WalkDir(stage.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		dir, ok := allowed[name]
		if !ok || (dir && !entry.IsDir()) || (!dir && !entry.Type().IsRegular()) {
			return errUIConflict
		}
		if name != uiStageMarker {
			files = append(files, name)
		}
		return nil
	})
	if slices.Contains(files, uiStagePayload) && slices.Contains(files, version) {
		return nil, errUIConflict
	}
	return files, err
}
