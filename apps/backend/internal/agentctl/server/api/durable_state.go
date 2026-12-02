package api

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
)

// durableStateHashPattern matches the canonical per-session directory name
// hex(sha256(SessionID)[:16]).
var durableStateHashPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

type durableStateCandidatesResponse struct {
	Root       string   `json:"root"`
	Owner      string   `json:"owner"`
	Generation string   `json:"generation"`
	Candidates []string `json:"candidates"`
}

type durableStateReconcileRequest struct {
	Owner      string    `json:"owner"`
	Generation string    `json:"generation"`
	Candidates []string  `json:"candidates"`
	KeepHashes *[]string `json:"keep_hashes"`
}

type durableStateReconcileResponse struct {
	Root    string   `json:"root"`
	Kept    int      `json:"kept"`
	Removed []string `json:"removed"`
	Errors  []string `json:"errors,omitempty"`
}

func (m *ControlServer) durableStateScope() (root, owner string, err error) {
	if m.credentials.Latest() == "" {
		return "", "", errors.New("durable state reconcile requires the current control credential")
	}
	root, err = validatedDurableStateRoot(m.cfg.DurableStateRoot)
	if err != nil {
		return "", "", err
	}
	owner = strings.TrimSpace(m.cfg.DurableStateOwner)
	if owner == "" {
		return "", "", errors.New("durable state owner is not provisioned for this control server")
	}
	return root, owner, nil
}

// handleDurableStateCandidates returns the exact child inventory the backend
// must fence its keep-set read against. The generation changes whenever the
// directory contents change, so a delayed reconcile cannot remove a sibling
// created after the read.
func (m *ControlServer) handleDurableStateCandidates(c *gin.Context) {
	root, owner, err := m.durableStateScope()
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		return
	}
	candidates, generation, err := durableStateCandidates(root)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, durableStateCandidatesResponse{
		Root: root, Owner: owner, Generation: generation, Candidates: candidates,
	})
}

func (m *ControlServer) handleDurableStateReconcile(c *gin.Context) {
	var body durableStateReconcileRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid reconcile request"})
		return
	}
	root, owner, err := m.durableStateScope()
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(body.Owner) != owner {
		c.JSON(http.StatusConflict, gin.H{"error": "durable state owner does not match this compute"})
		return
	}
	keep, requested, err := validateReconcileSets(&body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	current, generation, err := durableStateCandidates(root)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
	if err := verifyReconcileInventory(body.Generation, requested, current, generation); err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
	response := removeDurableStateCandidates(root, current, keep)
	c.JSON(http.StatusOK, response)
}

func validateReconcileSets(body *durableStateReconcileRequest) (map[string]struct{}, map[string]struct{}, error) {
	if body == nil || body.KeepHashes == nil {
		return nil, nil, errors.New("keep_hashes is required")
	}
	keep := make(map[string]struct{}, len(*body.KeepHashes))
	for _, hash := range *body.KeepHashes {
		hash = strings.TrimSpace(hash)
		if !durableStateHashPattern.MatchString(hash) {
			return nil, nil, errors.New("invalid session hash")
		}
		keep[hash] = struct{}{}
	}
	requested := make(map[string]struct{}, len(body.Candidates))
	for _, hash := range body.Candidates {
		hash = strings.TrimSpace(hash)
		if !durableStateHashPattern.MatchString(hash) {
			return nil, nil, errors.New("invalid candidate hash")
		}
		if _, duplicate := requested[hash]; duplicate {
			return nil, nil, errors.New("duplicate candidate hash")
		}
		requested[hash] = struct{}{}
	}
	return keep, requested, nil
}

func verifyReconcileInventory(
	generation string,
	requested map[string]struct{},
	current []string,
	currentGeneration string,
) error {
	if strings.TrimSpace(generation) == "" || strings.TrimSpace(generation) != currentGeneration ||
		len(current) != len(requested) {
		return errors.New("durable state inventory changed; retry the reconcile")
	}
	for _, hash := range current {
		if _, ok := requested[hash]; !ok {
			return errors.New("durable state inventory changed; retry the reconcile")
		}
	}
	return nil
}

func removeDurableStateCandidates(
	root string,
	candidates []string,
	keep map[string]struct{},
) durableStateReconcileResponse {
	response := durableStateReconcileResponse{Root: root, Removed: []string{}}
	rootFS, err := os.OpenRoot(root)
	if err != nil {
		response.Errors = append(response.Errors, fmt.Sprintf("open durable state root: %v", err))
		return response
	}
	defer func() { _ = rootFS.Close() }()

	for _, hash := range candidates {
		if _, ok := keep[hash]; ok {
			response.Kept++
			continue
		}
		if err := removeDurableStateCandidate(root, rootFS, hash); err != nil {
			response.Errors = append(response.Errors, fmt.Sprintf("%s: %v", hash, err))
			continue
		}
		response.Removed = append(response.Removed, hash)
	}
	sort.Strings(response.Removed)
	return response
}

func removeDurableStateCandidate(root string, rootFS *os.Root, hash string) error {
	info, err := rootFS.Lstat(hash)
	if err != nil {
		return fmt.Errorf("inspect session state: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return errors.New("session state is not a directory")
	}
	same, err := durableStateSameFilesystem(root, filepath.Join(root, hash))
	if err != nil {
		return fmt.Errorf("inspect session state filesystem: %w", err)
	}
	if !same {
		return errors.New("session state crosses a mount boundary")
	}
	nested, err := durableStateHasNestedMount(root, filepath.Join(root, hash))
	if err != nil {
		return fmt.Errorf("inspect nested mounts: %w", err)
	}
	if nested {
		return errors.New("session state contains a nested mount")
	}
	if err := rootFS.RemoveAll(hash); err != nil {
		return fmt.Errorf("remove orphaned session state: %w", err)
	}
	return nil
}

func durableStateCandidates(root string) ([]string, string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, "", fmt.Errorf("read durable state root: %w", err)
	}
	candidates := make([]string, 0, len(entries))
	generationParts := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !durableStateHashPattern.MatchString(entry.Name()) {
			continue
		}
		candidates = append(candidates, entry.Name())
		info, err := entry.Info()
		if err != nil {
			return nil, "", fmt.Errorf("inspect durable state candidate: %w", err)
		}
		generationParts = append(generationParts, fmt.Sprintf("%s:%d:%d",
			entry.Name(), info.ModTime().UnixNano(), info.Size()))
	}
	sort.Strings(candidates)
	sort.Strings(generationParts)
	sum := sha256.Sum256([]byte(strings.Join(generationParts, "\n")))
	return candidates, hex.EncodeToString(sum[:]), nil
}

func durablePathHasComponent(pathValue, component string) bool {
	for _, part := range strings.Split(filepath.Clean(pathValue), string(filepath.Separator)) {
		if part == component {
			return true
		}
	}
	return false
}

func validatedDurableStateRoot(root string) (string, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return "", errors.New("durable state root is not provisioned for this control server")
	}
	if !filepath.IsAbs(root) {
		return "", errors.New("durable state root must be absolute")
	}
	clean := filepath.Clean(root)
	if clean == string(filepath.Separator) || clean == "." {
		return "", errors.New("durable state root is too broad")
	}
	if clean == "/workspace" || strings.HasPrefix(clean, "/workspace/") {
		return "", errors.New("durable state root must stay outside the workspace")
	}
	if durablePathHasComponent(clean, "agentctl-journals") || durablePathHasComponent(clean, "logs") {
		return "", errors.New("durable state root overlaps runtime storage")
	}
	resolved, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return "", fmt.Errorf("durable state root is unavailable: %w", err)
	}
	if resolved != clean {
		return "", errors.New("durable state root must not contain symlinked ancestors")
	}
	info, err := os.Lstat(clean)
	if err != nil {
		return "", fmt.Errorf("durable state root is unavailable: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return "", errors.New("durable state root is not a real directory")
	}
	return clean, nil
}
