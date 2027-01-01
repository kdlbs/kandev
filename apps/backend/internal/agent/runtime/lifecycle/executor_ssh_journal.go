package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/kandev/kandev/internal/agentctl/journal"
)

const sshRetainedJournal = "retained"

var errSSHJournalUnavailable = errors.New("ssh retained journal storage is unavailable")

func sshJournalPath(taskDir, owner string, platform SSHRemotePlatform) (string, error) {
	taskDir = strings.TrimSpace(taskDir)
	if taskDir == "" {
		return "", fmt.Errorf("%w: remote task directory is unavailable", errSSHJournalUnavailable)
	}
	if !journal.ValidOwnerID(owner) {
		return "", fmt.Errorf("%w: journal owner id is invalid", errSSHJournalUnavailable)
	}
	return joinRemotePath(taskDir, ".kandev", "agentctl-journals", owner, "delivery.bbolt"), nil
}

func sshJournalDirPath(taskDir, owner string, platform SSHRemotePlatform) (string, error) {
	journalPath, err := sshJournalPath(taskDir, owner, platform)
	if err != nil {
		return "", err
	}
	if isWindowsRemotePath(journalPath) {
		index := strings.LastIndexAny(journalPath, `\/`)
		if index > 0 {
			return journalPath[:index], nil
		}
		return journalPath, nil
	}
	index := strings.LastIndex(journalPath, "/")
	if index <= 0 {
		return journalPath, nil
	}
	return journalPath[:index], nil
}

func prepareSSHJournalStorage(
	ctx context.Context,
	client *ssh.Client,
	taskDir string,
	req *ExecutorCreateRequest,
	platform SSHRemotePlatform,
) error {
	if req == nil {
		return nil
	}
	owner := strings.TrimSpace(req.DurableJournalOwnerID)
	recorded := strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyDurableJournalPath))
	retention := strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyDeliveryRetention))
	if owner == "" {
		if recorded != "" || strings.EqualFold(retention, DeliveryRetentionJournaled) {
			return fmt.Errorf("%w: recorded journal binding is incomplete", errSSHJournalUnavailable)
		}
		if req.Metadata != nil && retention == "" {
			req.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionLimited
		}
		return nil
	}
	expected, err := sshJournalPath(taskDir, owner, platform)
	if err != nil {
		return err
	}
	if recorded != "" {
		return reconcileSSHJournalReconnect(ctx, client, taskDir, req, platform, owner, recorded, expected)
	}
	if strings.EqualFold(retention, DeliveryRetentionJournaled) {
		return fmt.Errorf("%w: journaled execution has no recorded journal path", errSSHJournalUnavailable)
	}
	if req.PreviousExecutionID != "" {
		if owner == req.SessionID && getMetadataString(req.Metadata, MetadataKeyDeliveryStreamID) != "" &&
			getMetadataString(req.Metadata, MetadataKeyDeliveryRetention) == "" {
			return reconcileSSHJournalReconnect(ctx, client, taskDir, req, platform, owner, expected, expected)
		}
		if req.Metadata != nil {
			req.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionLimited
		}
		return nil
	}
	return prepareSSHJournalFresh(ctx, client, taskDir, req, platform, owner, expected)
}

func reconcileSSHJournalReconnect(
	ctx context.Context,
	client *ssh.Client,
	taskDir string,
	req *ExecutorCreateRequest,
	platform SSHRemotePlatform,
	owner, recorded, expected string,
) error {
	recordedOwner := strings.TrimSpace(getMetadataString(req.Metadata, MetadataKeyDurableJournalOwnerID))
	if recordedOwner != "" && recordedOwner != owner {
		return fmt.Errorf("%w: recorded journal owner changed", errSSHJournalUnavailable)
	}
	if !remotePathsEqual(recorded, expected, platform) {
		return fmt.Errorf("%w: recorded journal path changed", errSSHJournalUnavailable)
	}
	if isWindowsRemotePlatform(platform) {
		setSSHJournalMetadata(req, recorded, owner)
		req.DurableJournalInitialize = boolPtr(false)
		return nil
	}
	// The authenticated helper verifies pre-marker databases against the
	// session's retained journal records before writing an owner marker.
	script, err := sshJournalReconnectScript(taskDir, owner, false)
	if err != nil {
		return err
	}
	if _, stderr, err := runSSHCommand(ctx, client, script); err != nil {
		return fmt.Errorf("%w: %s", errSSHJournalUnavailable, strings.TrimSpace(stderr))
	}
	setSSHJournalMetadata(req, recorded, owner)
	req.DurableJournalInitialize = boolPtr(false)
	return nil
}

func prepareSSHJournalFresh(
	ctx context.Context,
	client *ssh.Client,
	taskDir string,
	req *ExecutorCreateRequest,
	platform SSHRemotePlatform,
	owner, expected string,
) error {
	if isWindowsRemotePlatform(platform) {
		setSSHJournalMetadata(req, expected, owner)
		req.DurableJournalInitialize = boolPtr(true)
		return nil
	}
	script, err := sshJournalPrepareScript(taskDir, owner)
	if err != nil {
		return err
	}
	stdout, stderr, err := runSSHCommand(ctx, client, script)
	if err != nil {
		return fmt.Errorf("%w: %s", errSSHJournalUnavailable, strings.TrimSpace(stderr))
	}
	if strings.TrimSpace(stdout) == sshRetainedJournal {
		return reconcileSSHJournalReconnect(ctx, client, taskDir, req, platform, owner, expected, expected)
	}
	setSSHJournalMetadata(req, expected, owner)
	req.DurableJournalInitialize = boolPtr(true)
	return nil
}

func verifySSHJournalBinding(
	ctx context.Context,
	client *ssh.Client,
	metadata map[string]interface{},
	taskDir string,
	platform SSHRemotePlatform,
) error {
	recorded := strings.TrimSpace(getMetadataString(metadata, MetadataKeyDurableJournalPath))
	if recorded == "" {
		if strings.EqualFold(getMetadataString(metadata, MetadataKeyDeliveryRetention), DeliveryRetentionJournaled) {
			return fmt.Errorf("%w: journaled execution has no recorded journal path", errSSHJournalUnavailable)
		}
		return nil
	}
	owner := strings.TrimSpace(getMetadataString(metadata, MetadataKeyDurableJournalOwnerID))
	expected, err := sshJournalPath(taskDir, owner, platform)
	if err != nil {
		return err
	}
	if !remotePathsEqual(recorded, expected, platform) {
		return fmt.Errorf("%w: recorded journal path does not match the retained task directory", errSSHJournalUnavailable)
	}
	if isWindowsRemotePlatform(platform) {
		return nil
	}
	script, err := sshJournalReconnectScript(taskDir, owner, true)
	if err != nil {
		return err
	}
	if _, stderr, err := runSSHCommand(ctx, client, script); err != nil {
		return fmt.Errorf("%w: %s", errSSHJournalUnavailable, strings.TrimSpace(stderr))
	}
	return nil
}

func setSSHJournalMetadata(req *ExecutorCreateRequest, journalPath, owner string) {
	if req.Metadata == nil {
		req.Metadata = make(map[string]interface{})
	}
	req.Metadata[MetadataKeyDurableJournalPath] = journalPath
	req.Metadata[MetadataKeyDurableJournalOwnerID] = owner
	req.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionJournaled
}

func copySSHJournalMetadata(dst, src map[string]interface{}) {
	if dst == nil {
		return
	}
	for _, key := range []string{
		MetadataKeyDurableJournalPath, MetadataKeyDurableJournalOwnerID, MetadataKeyDeliveryRetention,
	} {
		if value, ok := src[key]; ok {
			dst[key] = value
		}
	}
}

func sshJournalPrepareScript(taskDir, owner string) (string, error) {
	dir, err := sshJournalDirPath(taskDir, owner, SSHRemotePlatform{})
	if err != nil {
		return "", err
	}
	return "set -eu\numask 077\n" +
		"dir=" + shellQuote(dir) + "\nowner=" + shellQuote(owner) + "\n" +
		"init=" + shellQuote(journal.InitializeMarkerName) + "\n" +
		`if [ -L "$dir" ] || [ -L "$dir/.owner" ] || [ -L "$dir/.lost" ] || [ -L "$dir/delivery.bbolt" ] || [ -L "$dir/$init" ]; then exit 41; fi` + "\n" +
		`if [ -e "$dir" ] && [ ! -d "$dir" ]; then exit 42; fi` + "\n" +
		`if [ -d "$dir" ]; then` + "\n" +
		`  if [ -e "$dir/.owner" ] && [ "$(cat "$dir/.owner")" != "$owner" ]; then exit 43; fi` + "\n" +
		`  if [ -e "$dir/.lost" ]; then exit 44; fi` + "\n" +
		`  if [ -e "$dir/delivery.bbolt" ]; then echo ` + sshRetainedJournal + `; exit 0; fi` + "\n" +
		"else\n" +
		`  mkdir -p "$dir" || exit 45` + "\n" +
		"fi\n" +
		`chmod 700 "$dir" || exit 46` + "\n" +
		`if [ ! -e "$dir/.owner" ]; then printf '%s\n' "$owner" > "$dir/.owner" || exit 47; fi` + "\n" +
		`[ "$(cat "$dir/.owner")" = "$owner" ] || exit 48` + "\n" +
		`if ! ( : > "$dir/.write-probe" ) 2>/dev/null; then exit 49; fi` + "\n" +
		`rm -f "$dir/.write-probe" || exit 50` + "\n" +
		`printf '%s\n' "$owner" > "$dir/$init" || exit 51` + "\n", nil
}

func sshJournalReconnectScript(taskDir, owner string, strictMarker bool) (string, error) {
	dir, err := sshJournalDirPath(taskDir, owner, SSHRemotePlatform{})
	if err != nil {
		return "", err
	}
	markerCheck := `[ -f "$dir/.owner" ] || exit 44` + "\n" +
		`[ "$(cat "$dir/.owner")" = "$owner" ] || exit 45` + "\n"
	if !strictMarker {
		markerCheck = `if [ -e "$dir/.owner" ]; then [ "$(cat "$dir/.owner")" = "$owner" ] || exit 45; fi` + "\n"
	}
	return "set -eu\numask 077\n" +
		"dir=" + shellQuote(dir) + "\nowner=" + shellQuote(owner) + "\n" +
		`if [ -L "$dir" ] || [ -L "$dir/.owner" ] || [ -L "$dir/.lost" ] || [ -L "$dir/delivery.bbolt" ]; then exit 41; fi` + "\n" +
		`if [ -e "$dir/.lost" ]; then exit 42; fi` + "\n" +
		`[ -d "$dir" ] || exit 43` + "\n" +
		markerCheck +
		`[ -f "$dir/delivery.bbolt" ] || exit 46` + "\n" +
		`[ -r "$dir/delivery.bbolt" ] && [ -w "$dir/delivery.bbolt" ] || exit 47` + "\n" +
		`[ -s "$dir/delivery.bbolt" ] || exit 50` + "\n" +
		`magic=$(od -An -tx1 -N4 -j16 "$dir/delivery.bbolt" 2>/dev/null | tr -d ' \n') || exit 51` + "\n" +
		`[ "$magic" = "edda0ced" ] || exit 51` + "\n" +
		`if ! ( : > "$dir/.write-probe" ) 2>/dev/null; then exit 48; fi` + "\n" +
		`rm -f "$dir/.write-probe" || exit 49` + "\n", nil
}

func remotePathsEqual(left, right string, platform SSHRemotePlatform) bool {
	if isWindowsRemotePlatform(platform) {
		return sshRemotePathsEqual(left, right, platform)
	}
	return strings.TrimSpace(left) == strings.TrimSpace(right)
}
