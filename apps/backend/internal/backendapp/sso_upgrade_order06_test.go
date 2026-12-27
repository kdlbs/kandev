package backendapp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/plugins/pkgtar"
	"github.com/stretchr/testify/require"
)

const ssoOrder06PluginRecordPath = "plugins/kandev-plugin-oidc.yml"

func ssoOrder06TableDigests(snapshot *ssoSnapshot) map[string]string {
	canonical := &ssoSnapshot{Tables: make(map[string]ssoTableData, len(snapshot.Tables))}
	for name, table := range snapshot.Tables {
		columnOrder := make([]int, len(table.Columns))
		for index := range columnOrder {
			columnOrder[index] = index
		}
		sort.Slice(columnOrder, func(i, j int) bool {
			return table.Columns[columnOrder[i]] < table.Columns[columnOrder[j]]
		})
		canonicalTable := table
		canonicalTable.Columns = make([]string, len(columnOrder))
		for index, sourceIndex := range columnOrder {
			canonicalTable.Columns[index] = table.Columns[sourceIndex]
		}
		canonicalTable.Rows = make([][]ssoCellValue, len(table.Rows))
		for rowIndex, row := range table.Rows {
			canonicalRow := make([]ssoCellValue, len(columnOrder))
			for columnIndex, sourceIndex := range columnOrder {
				canonicalRow[columnIndex] = row[sourceIndex]
			}
			canonicalTable.Rows[rowIndex] = canonicalRow
		}
		canonical.Tables[name] = canonicalTable
	}
	return ssoTableDigests(canonical)
}

func ssoOrder06PriorReferenceDetails(snapshot *ssoSnapshot, startupCount int) map[string]string {
	tableDigests := ssoOrder06TableDigests(snapshot)
	return map[string]string{
		"comparison":                   "strict prior snapshot after the same startup count",
		"matched_startups":             fmt.Sprint(startupCount),
		"prior_reference_table_count":  fmt.Sprint(len(tableDigests)),
		"prior_reference_table_digest": ssoOverallDigest(tableDigests),
		"prior_reference_file_digest":  ssoOverallDigest(snapshot.Files),
	}
}

type ssoOrder06Evidence struct {
	PriorRevision       string
	ControlRevision     string
	CandidateRevision   string
	PriorSourceDigest   string
	OverlayDigest       string
	ArchivePath         string
	ArchiveLength       int64
	ArchiveDigest       string
	InstallRoot         string
	ApprovalLedgerPath  string
	PluginRecordPresent bool
	PluginID            string
	PluginVersion       string
	Historical          *ssoSnapshot
	Control             *ssoSnapshot
	CandidateControl    *ssoSnapshot
	Candidate           *ssoSnapshot
	CellName            string
	Engine              string
	BaselineProbes      *ssoCellProbes
	ObservedProbes      *ssoCellProbes
	Checkpoints         map[string]*ssoUpgradeCheck
	RetryEffects        map[string]int
}

type ssoOrder06Expected struct {
	PriorRevision     string
	ControlRevision   string
	CandidateRevision string
	PriorSourceDigest string
	OverlayDigest     string
	ArchiveLength     int64
	ArchiveDigest     string
	InstallDigest     string
	PluginID          string
	PluginVersion     string
	CellName          string
	Engine            string
}

func compareSSOOrder06Snapshots(
	expected, current *ssoSnapshot,
	expectedRevision, currentRevision string,
	installFiles map[string]string,
) error {
	return compareSSOOrder06ProfileSnapshots(expected, current, expectedRevision, currentRevision, 3, 2, installFiles)
}

func compareSSOOrder06ProfileSnapshots(
	expected, current *ssoSnapshot,
	expectedRevision, currentRevision string,
	authVersion, grantVersion int,
	installFiles map[string]string,
) error {
	if expected.Engine != current.Engine {
		return fmt.Errorf("engine changed from %s to %s", expected.Engine, current.Engine)
	}
	if err := compareSSOVersionMarker(expected, expectedRevision); err != nil {
		return fmt.Errorf("expected marker: %w", err)
	}
	if err := compareSSOVersionMarker(current, currentRevision); err != nil {
		return fmt.Errorf("current marker: %w", err)
	}
	if err := validateSSOOrder04Marker(expected, "auth_sso_schema_version", authVersion); err != nil {
		return fmt.Errorf("expected %w", err)
	}
	if err := validateSSOOrder04Marker(current, "auth_sso_schema_version", authVersion); err != nil {
		return err
	}
	for _, snapshot := range []*ssoSnapshot{expected, current} {
		if err := validateSSOOrder04Marker(snapshot, "sso_unit_grant_schema_version", grantVersion); err != nil {
			return err
		}
	}
	if err := compareSSOTableSet(expected.Tables, current.Tables, nil); err != nil {
		return fmt.Errorf("table set: %w", err)
	}
	for name, expectedTable := range expected.Tables {
		actual := current.Tables[name]
		if err := compareSSOComparisonTable(name, expectedTable, actual, nil); err != nil {
			return err
		}
		if err := compareSSOIndexSet(name, expectedTable.Indexes, actual.Indexes, nil); err != nil {
			return err
		}
		if err := compareSSOForeignKeySet(name, expectedTable.ForeignKeys, actual.ForeignKeys, nil); err != nil {
			return err
		}
	}
	for name, digest := range expected.Files {
		if current.Files[name] != digest {
			return fmt.Errorf("home file %s changed or was removed", name)
		}
	}
	if len(installFiles) > 0 && current.Files[ssoOrder06PluginRecordPath] == "" {
		return fmt.Errorf("OIDC plugin record is missing")
	}
	for name, digest := range installFiles {
		if current.Files[name] != digest {
			return fmt.Errorf("installed package file %s changed or is missing", name)
		}
	}
	for name := range current.Files {
		if _, ok := expected.Files[name]; ok {
			continue
		}
		if name == ssoOrder06PluginRecordPath && len(installFiles) > 0 {
			continue
		}
		if name == "plugins/approvals.json" && len(installFiles) > 0 {
			continue
		}
		if _, ok := installFiles[name]; !ok {
			return fmt.Errorf("unexpected home file %s", name)
		}
	}
	return nil
}

func compareSSOOrder06UnsupportedOptIn(
	control, baseline, preBoot, candidate *ssoSnapshot,
	priorRevision, controlRevision, candidateRevision string,
	declaredFiles map[string]bool,
) error {
	if control == nil || baseline == nil || preBoot == nil || candidate == nil {
		return fmt.Errorf("control, baseline, pre-boot and candidate snapshots are required")
	}
	expectedPreBoot := cloneSSOSnapshot(baseline)
	expectedCandidate := cloneSSOSnapshot(control)
	seen := make(map[string]bool, len(declaredFiles))
	for path, digest := range preBoot.Files {
		if _, present := expectedPreBoot.Files[path]; present {
			continue
		}
		if !declaredFiles[path] {
			return fmt.Errorf("unexpected home file %s", path)
		}
		if digest == "" {
			return fmt.Errorf("declared file %s has no digest", path)
		}
		expectedPreBoot.Files[path] = digest
		expectedCandidate.Files[path] = digest
		seen[path] = true
	}
	for path, allowed := range declaredFiles {
		if !allowed || !seen[path] {
			return fmt.Errorf("declared file %s is missing from the pre-boot snapshot", path)
		}
	}
	if err := compareSSOOrder06Snapshots(expectedPreBoot, preBoot, priorRevision, priorRevision, nil); err != nil {
		return fmt.Errorf("declared v2 state before boot: %w", err)
	}
	return compareSSOOrder06Snapshots(expectedCandidate, candidate, controlRevision, candidateRevision, nil)
}

func compareSSOOrder06InstalledCheckpoint(
	approvalLedgerPath string, control, candidate *ssoSnapshot,
	controlRevision, candidateRevision string, installFiles map[string]string,
) error {
	if err := validateSSOOrder06EmptyApprovalLedger(approvalLedgerPath); err != nil {
		return fmt.Errorf("installed checkpoint approval ledger: %w", err)
	}
	return compareSSOOrder06Snapshots(control, candidate, controlRevision, candidateRevision, installFiles)
}

func validateSSOOrder06Evidence(evidence ssoOrder06Evidence, expected ssoOrder06Expected) error {
	if evidence.PriorRevision != expected.PriorRevision {
		return fmt.Errorf("wrong prior revision %q", evidence.PriorRevision)
	}
	if evidence.ControlRevision != expected.ControlRevision {
		return fmt.Errorf("wrong control revision %q", evidence.ControlRevision)
	}
	if evidence.CandidateRevision != expected.CandidateRevision {
		return fmt.Errorf("wrong candidate revision %q", evidence.CandidateRevision)
	}
	if evidence.PriorSourceDigest != expected.PriorSourceDigest {
		return fmt.Errorf("wrong prior source digest %q", evidence.PriorSourceDigest)
	}
	if evidence.OverlayDigest != expected.OverlayDigest {
		return fmt.Errorf("wrong editor overlay digest %q", evidence.OverlayDigest)
	}
	archive, err := os.ReadFile(evidence.ArchivePath)
	if err != nil {
		return fmt.Errorf("read pinned OIDC archive: %w", err)
	}
	archiveDigest := sha256.Sum256(archive)
	if int64(len(archive)) != expected.ArchiveLength ||
		hex.EncodeToString(archiveDigest[:]) != expected.ArchiveDigest {
		return fmt.Errorf("OIDC archive does not match the reviewed length and digest")
	}
	if evidence.ArchiveLength != expected.ArchiveLength || evidence.ArchiveDigest != expected.ArchiveDigest {
		return fmt.Errorf("archive evidence does not match the reviewed length and digest")
	}
	if !evidence.PluginRecordPresent || evidence.PluginID != expected.PluginID || evidence.PluginVersion != expected.PluginVersion {
		return fmt.Errorf("installed OIDC plugin record is missing or has the wrong identity")
	}
	if evidence.InstallRoot == "" {
		return fmt.Errorf("installed OIDC package path is missing")
	}
	if err := validateSSOOrder06EmptyApprovalLedger(evidence.ApprovalLedgerPath); err != nil {
		return fmt.Errorf("installation changed host approval state: %w", err)
	}
	installDigest, err := pkgtar.DigestTree(evidence.InstallRoot)
	if err != nil {
		return fmt.Errorf("digest installed OIDC package: %w", err)
	}
	if installDigest != expected.InstallDigest {
		return fmt.Errorf("installed OIDC package digest = %q, want %q", installDigest, expected.InstallDigest)
	}
	if evidence.CellName != expected.CellName || evidence.Engine != expected.Engine {
		return fmt.Errorf("upgrade cell %q engine %q does not match the selected cell", evidence.CellName, evidence.Engine)
	}
	if evidence.Historical == nil || evidence.Control == nil || evidence.CandidateControl == nil || evidence.Candidate == nil {
		return fmt.Errorf("historical, control, paired candidate control and candidate snapshots are required")
	}
	if err := compareSSOOrder06Snapshots(
		evidence.Historical, evidence.Control, expected.PriorRevision, expected.ControlRevision, nil,
	); err != nil {
		return fmt.Errorf("historical/control comparison: %w", err)
	}
	installFiles, err := ssoCaptureFiles(evidence.InstallRoot)
	if err != nil {
		return fmt.Errorf("capture installed package: %w", err)
	}
	relativeInstallFiles := make(map[string]string, len(installFiles))
	for relative, digest := range installFiles {
		name := "plugins/" + expected.PluginID + "/" + expected.PluginVersion + "/" + relative
		relativeInstallFiles[name] = digest
	}
	if err := compareSSOOrder06Snapshots(
		evidence.CandidateControl, evidence.Candidate, expected.ControlRevision, expected.CandidateRevision, relativeInstallFiles,
	); err != nil {
		return fmt.Errorf("control/candidate comparison: %w", err)
	}
	if evidence.BaselineProbes == nil || !reflect.DeepEqual(evidence.BaselineProbes, evidence.ObservedProbes) {
		return fmt.Errorf("candidate probes changed from the populated baseline")
	}
	withoutPackage := evidence.Checkpoints["upgrade"]
	withPackage := evidence.Checkpoints["upgrade-installed"]
	if withoutPackage == nil || withPackage == nil {
		return fmt.Errorf("candidate upgrade checkpoints with and without the OIDC package are required")
	}
	for name, checkpoint := range map[string]*ssoUpgradeCheck{
		"without package": withoutPackage,
		"with package":    withPackage,
	} {
		if checkpoint.Revision != expected.CandidateRevision ||
			checkpoint.SchemaVersion != expected.CandidateRevision || !checkpoint.MatchBaseline ||
			checkpoint.ProbeDigest != ssoProbeDigest(evidence.ObservedProbes) {
			return fmt.Errorf("candidate upgrade checkpoint %s does not match the candidate baseline", name)
		}
	}
	if withoutPackage.TableCount != withPackage.TableCount || withoutPackage.TableDigest != withPackage.TableDigest ||
		withoutPackage.ProbeDigest != withPackage.ProbeDigest || withoutPackage.FileDigest == withPackage.FileDigest {
		differentTables := make(map[string]bool)
		for table, digest := range withoutPackage.tableDigests {
			if withPackage.tableDigests[table] != digest {
				differentTables[table] = true
			}
		}
		for table := range withPackage.tableDigests {
			if _, present := withoutPackage.tableDigests[table]; !present {
				differentTables[table] = true
			}
		}
		details := make([]string, 0, len(differentTables))
		for _, table := range sortedSSOKeys(differentTables) {
			details = append(details, fmt.Sprintf("%s rows=%d/%d", table,
				withoutPackage.tableRowCounts[table], withPackage.tableRowCounts[table]))
		}
		return fmt.Errorf("installed and absent OIDC package checkpoints do not isolate package files: %v, digests %s and %s",
			details, withoutPackage.TableDigest, withPackage.TableDigest)
	}
	if withoutPackage.Details["oidc_plugin_installed"] != "false" ||
		withPackage.Details["oidc_plugin_installed"] != "true" ||
		withPackage.Details["oidc_approval_ledger_empty"] != "true" ||
		withPackage.Details["oidc_archive_sha256"] != expected.ArchiveDigest ||
		withPackage.Details["oidc_package_tree"] != expected.InstallDigest {
		return fmt.Errorf("installed and absent OIDC package checkpoint details are incomplete")
	}
	expectedRetryEffects := map[string]int{
		"auth-interrupt-before-commit":                   0,
		"auth-interrupt-retry-1":                         1,
		"auth-interrupt-retry-2":                         1,
		"auth-interrupt-after-commit-before-version-ack": 1,
		"auth-post-commit-retry-1":                       1,
		"auth-post-commit-retry-2":                       1,
	}
	if !reflect.DeepEqual(evidence.RetryEffects, expectedRetryEffects) {
		return fmt.Errorf("measured auth migration retry effects = %#v, want %#v", evidence.RetryEffects, expectedRetryEffects)
	}
	return nil
}

func validateSSOOrder06EmptyApprovalLedger(path string) error {
	if path == "" {
		return fmt.Errorf("approval ledger path is missing")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read approval ledger: %w", err)
	}
	var ledger struct {
		Approvals         map[string]json.RawMessage `json:"approvals"`
		Events            []json.RawMessage          `json:"events"`
		Tombstones        map[string]json.RawMessage `json:"tombstones"`
		Idempotency       map[string]json.RawMessage `json:"idempotency"`
		IdempotencyInputs map[string]json.RawMessage `json:"idempotency_inputs"`
	}
	if err := json.Unmarshal(data, &ledger); err != nil {
		return fmt.Errorf("decode approval ledger: %w", err)
	}
	if len(ledger.Approvals) != 0 || len(ledger.Events) != 0 || len(ledger.Tombstones) != 0 ||
		len(ledger.Idempotency) != 0 || len(ledger.IdempotencyInputs) != 0 {
		return fmt.Errorf("approval ledger contains authority or history")
	}
	return nil
}

func testSSOOrder06Comparator(t *testing.T) {
	zeroDeltaHistorical, zeroDeltaControl := ssoOrder05BaseSnapshot(ssoUpgradeOrder06PriorRevision),
		ssoOrder05BaseSnapshot(ssoUpgradeOrder06ControlRevision)
	zeroDeltaHistorical = ssoOrder05Candidate(zeroDeltaHistorical)
	zeroDeltaControl = ssoOrder05Candidate(zeroDeltaControl)
	zeroDeltaHistorical.Tables["kandev_meta"] = setSSOOrder06Version(
		zeroDeltaHistorical.Tables["kandev_meta"], ssoUpgradeOrder06PriorRevision)
	zeroDeltaControl.Tables["kandev_meta"] = setSSOOrder06Version(
		zeroDeltaControl.Tables["kandev_meta"], ssoUpgradeOrder06ControlRevision)
	require.NoError(t, compareSSOOrder06Snapshots(zeroDeltaHistorical, zeroDeltaControl,
		ssoUpgradeOrder06PriorRevision, ssoUpgradeOrder06ControlRevision, nil),
		"post-05 historical and control snapshots must have zero schema delta")

	cases := []struct {
		name   string
		mutate func(*ssoOrder06EvidenceFixture)
	}{
		{name: "valid", mutate: func(*ssoOrder06EvidenceFixture) {}},
		{name: "missing-archive", mutate: func(f *ssoOrder06EvidenceFixture) {
			f.evidence.ArchivePath = filepath.Join(t.TempDir(), "missing.tar.gz")
		}},
		{name: "altered-archive", mutate: func(f *ssoOrder06EvidenceFixture) {
			require.NoError(t, os.WriteFile(f.evidence.ArchivePath, []byte("altered"), 0o600))
		}},
		{name: "wrong-source", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.PriorSourceDigest = "wrong" }},
		{name: "missing-install", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.InstallRoot = filepath.Join(t.TempDir(), "missing") }},
		{name: "wrong-installed-binary", mutate: func(f *ssoOrder06EvidenceFixture) {
			require.NoError(t, os.WriteFile(filepath.Join(f.evidence.InstallRoot, "server", "plugin"), []byte("altered binary"), 0o755))
		}},
		{name: "missing-checkpoint", mutate: func(f *ssoOrder06EvidenceFixture) { delete(f.evidence.Checkpoints, "upgrade") }},
		{name: "missing-cell", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.CellName = "" }},
		{name: "wrong-engine", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.Engine = "postgres" }},
		{name: "wrong-prior", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.PriorRevision = "wrong" }},
		{name: "wrong-control", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.ControlRevision = "wrong" }},
		{name: "wrong-candidate", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.CandidateRevision = "wrong" }},
		{name: "wrong-overlay", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.OverlayDigest = "wrong" }},
		{name: "control-difference", mutate: func(f *ssoOrder06EvidenceFixture) {
			f.evidence.Control.Tables["auth_sso_bindings"] = mutateSSOOrder06Binding(f.evidence.Control.Tables["auth_sso_bindings"], "changed-control")
		}},
		{name: "candidate-control-difference", mutate: func(f *ssoOrder06EvidenceFixture) {
			f.evidence.CandidateControl.Tables["auth_sso_bindings"] = mutateSSOOrder06Binding(
				f.evidence.CandidateControl.Tables["auth_sso_bindings"], "wrong-restart-control",
			)
		}},
		{name: "auth-marker-value", mutate: func(f *ssoOrder06EvidenceFixture) {
			f.evidence.Candidate.Tables["auth_sso_schema_version"] = setSSOOrder06Marker(f.evidence.Candidate.Tables["auth_sso_schema_version"], 2)
		}},
		{name: "orgunit-marker-value", mutate: func(f *ssoOrder06EvidenceFixture) {
			f.evidence.Candidate.Tables["sso_unit_grant_schema_version"] = setSSOOrder06Marker(f.evidence.Candidate.Tables["sso_unit_grant_schema_version"], 3)
		}},
		{name: "mode-changed", mutate: func(f *ssoOrder06EvidenceFixture) {
			table := f.evidence.Candidate.Tables["auth_sso_mode"]
			table.Rows[0][1] = ssoCellValue{Kind: "string", Value: "active"}
			f.evidence.Candidate.Tables["auth_sso_mode"] = table
		}},
		{name: "existing-row-changed", mutate: func(f *ssoOrder06EvidenceFixture) {
			f.evidence.Candidate.Tables["auth_sso_bindings"] = mutateSSOOrder06Binding(f.evidence.Candidate.Tables["auth_sso_bindings"], "changed-candidate")
		}},
		{name: "extra-install-row", mutate: func(f *ssoOrder06EvidenceFixture) {
			table := f.evidence.Candidate.Tables["auth_sso_bindings"]
			table.Rows = append(table.Rows, []ssoCellValue{{Kind: "string", Value: "binding-extra"}, {Kind: "string", Value: "https://extra.example"}, {Kind: "bool", Value: "true"}})
			f.evidence.Candidate.Tables["auth_sso_bindings"] = table
		}},
		{name: "unexpected-table", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.Candidate.Tables["unexpected_table"] = ssoTableData{} }},
		{name: "file-change", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.Candidate.Files["data/kandev.db"] = "600:different" }},
		{name: "setup-changed", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.ObservedProbes.Readiness = false }},
		{name: "login-changed", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.ObservedProbes.Logins["local-member"] = "failed" }},
		{name: "cookie-changed", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.ObservedProbes.Credentials["session-valid"] = "revoked" }},
		{name: "pat-changed", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.ObservedProbes.Credentials["pat-valid"] = "revoked" }},
		{name: "link-changed", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.ObservedProbes.IdentityLinks["legacy"] = "missing" }},
		{name: "manual-grant-changed", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.ObservedProbes.ManualGrants = nil }},
		{name: "access-changed", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.ObservedProbes.WorkspaceAccess = nil }},
		{name: "restore-mismatch", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.Checkpoints["upgrade"].MatchBaseline = false }},
		{name: "duplicate-retry", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.RetryEffects["auth-interrupt-retry-2"] = 2 }},
		{name: "missing-retry-effect", mutate: func(f *ssoOrder06EvidenceFixture) { delete(f.evidence.RetryEffects, "auth-post-commit-retry-2") }},
		{name: "extra-retry-effect", mutate: func(f *ssoOrder06EvidenceFixture) { f.evidence.RetryEffects["unexpected"] = 1 }},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newSSOOrder06EvidenceFixture(t)
			testCase.mutate(&fixture)
			err := validateSSOOrder06Evidence(fixture.evidence, fixture.expected)
			if testCase.name == "valid" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
		})
	}
}

func TestSSOOrder06TableDigestsIgnoreColumnOrder(t *testing.T) {
	first := &ssoSnapshot{Tables: map[string]ssoTableData{
		"auth_sessions": {
			Columns: []string{"id", "user_id", "credential_provenance"},
			Rows: [][]ssoCellValue{{
				{Kind: "string", Value: "session-1"},
				{Kind: "string", Value: "user-1"},
				{Kind: "string", Value: "legacy"},
			}},
		},
	}, Files: map[string]string{"home/config.yml": "config-digest"}}
	reordered := &ssoSnapshot{Tables: map[string]ssoTableData{
		"auth_sessions": {
			Columns: []string{"credential_provenance", "id", "user_id"},
			Rows: [][]ssoCellValue{{
				{Kind: "string", Value: "legacy"},
				{Kind: "string", Value: "session-1"},
				{Kind: "string", Value: "user-1"},
			}},
		},
	}, Files: map[string]string{"home/config.yml": "config-digest"}}
	require.Equal(t, ssoOrder06TableDigests(first), ssoOrder06TableDigests(reordered))
	require.Equal(t, ssoOrder06PriorReferenceDetails(first, 2), ssoOrder06PriorReferenceDetails(reordered, 2),
		"reported matched-prior references must use the canonical table projection")

	changedSessionOwner := cloneSSOSnapshot(first)
	ownerTable := changedSessionOwner.Tables["auth_sessions"]
	ownerTable.Rows[0][1] = ssoCellValue{Kind: "string", Value: "user-2"}
	changedSessionOwner.Tables["auth_sessions"] = ownerTable
	require.NotEqual(t, ssoOrder06TableDigests(first), ssoOrder06TableDigests(changedSessionOwner),
		"canonical column order must retain auth_sessions.user_id in the digest")

	changedSessionValue := cloneSSOSnapshot(first)
	changedTable := changedSessionValue.Tables["auth_sessions"]
	changedTable.Rows[0][2] = ssoCellValue{Kind: "string", Value: "oidc"}
	changedSessionValue.Tables["auth_sessions"] = changedTable
	require.NotEqual(t, ssoOrder06TableDigests(first), ssoOrder06TableDigests(changedSessionValue),
		"canonical column order must retain named session values in the digest")
	require.NotEqual(t, ssoOrder06PriorReferenceDetails(first, 2)["prior_reference_table_digest"],
		ssoOrder06PriorReferenceDetails(changedSessionValue, 2)["prior_reference_table_digest"],
		"reported prior reference must bind the named session value")
}

func TestSSOOrder06MainlineControlRequiresStrictZeroDelta(t *testing.T) {
	historical := ssoOrder05Candidate(ssoOrder05BaseSnapshot(ssoUpgradeOrder06PriorRevision))
	historical.Tables["kandev_meta"] = setSSOOrder06Version(historical.Tables["kandev_meta"], ssoUpgradeOrder06PriorRevision)
	control := ssoOrder05Candidate(ssoOrder05BaseSnapshot(ssoUpgradeOrder06ControlRevision))
	control.Tables["kandev_meta"] = setSSOOrder06Version(control.Tables["kandev_meta"], ssoUpgradeOrder06ControlRevision)
	err := compareSSOOrder06Snapshots(historical, control,
		ssoUpgradeOrder06PriorRevision, ssoUpgradeOrder06ControlRevision, nil)
	require.NoError(t, err, "post-05 prior and control must have zero schema delta")

	mutated := cloneSSOSnapshot(control)
	mutated.Tables["unexpected-table"] = ssoTableData{}
	err = compareSSOOrder06Snapshots(historical, mutated,
		ssoUpgradeOrder06PriorRevision, ssoUpgradeOrder06ControlRevision, nil)
	require.ErrorContains(t, err, "table set")
}

func TestSSOOrder06ProfileComparatorRequiresExactLegacyPair(t *testing.T) {
	for _, profile := range []struct {
		name         string
		authVersion  int
		grantVersion int
	}{
		{name: "ordinary-1-1", authVersion: 1, grantVersion: 1},
		{name: "legacy-2-2", authVersion: 2, grantVersion: 2},
		{name: "prepared-3-2", authVersion: 3, grantVersion: 2},
	} {
		t.Run(profile.name, func(t *testing.T) {
			expected := ssoOrder05Candidate(ssoOrder05BaseSnapshot(ssoUpgradeOrder06ControlRevision))
			expected.Tables["kandev_meta"] = setSSOOrder06Version(expected.Tables["kandev_meta"], ssoUpgradeOrder06ControlRevision)
			expected.Tables["auth_sso_schema_version"] = ssoSchemaMarkerSnapshot(profile.authVersion)
			expected.Tables["sso_unit_grant_schema_version"] = ssoSchemaMarkerSnapshot(profile.grantVersion)
			current := cloneSSOSnapshot(expected)
			current.Tables["kandev_meta"] = setSSOOrder06Version(
				current.Tables["kandev_meta"], strings.Repeat("a", 40),
			)
			require.NoError(t, compareSSOOrder06ProfileSnapshots(
				expected, current, ssoUpgradeOrder06ControlRevision, strings.Repeat("a", 40),
				profile.authVersion, profile.grantVersion, nil,
			))

			wrongPair := cloneSSOSnapshot(current)
			wrongPair.Tables["auth_sso_schema_version"] = ssoSchemaMarkerSnapshot(profile.authVersion + 1)
			require.ErrorContains(t, compareSSOOrder06ProfileSnapshots(
				expected, wrongPair, ssoUpgradeOrder06ControlRevision, strings.Repeat("a", 40),
				profile.authVersion, profile.grantVersion, nil,
			), "auth_sso_schema_version")
		})
	}
}

func TestSSOOrder06UnsupportedOptInUsesPost05ComparatorAndExactFileAllowlist(t *testing.T) {
	controlRevision := ssoUpgradeOrder06ControlRevision
	priorRevision := ssoUpgradeOrder06PriorRevision
	candidateRevision := strings.Repeat("a", 40)
	control := ssoOrder05Candidate(ssoOrder05BaseSnapshot(controlRevision))
	control.Tables["kandev_meta"] = setSSOOrder06Version(control.Tables["kandev_meta"], controlRevision)
	baseline := cloneSSOSnapshot(control)
	baseline.Tables["kandev_meta"] = setSSOOrder06Version(baseline.Tables["kandev_meta"], priorRevision)
	preBoot := cloneSSOSnapshot(baseline)
	preBoot.Files["plugins/declared-v2-plugin.yml"] = "600:record"
	preBoot.Files["plugins/declared-v2-plugin/1.0.0/server/plugin"] = "755:binary"
	candidate := cloneSSOSnapshot(preBoot)
	candidate.Tables["kandev_meta"] = setSSOOrder06Version(candidate.Tables["kandev_meta"], candidateRevision)
	declared := map[string]bool{
		"plugins/declared-v2-plugin.yml":                 true,
		"plugins/declared-v2-plugin/1.0.0/server/plugin": true,
	}

	require.NoError(t, compareSSOOrder06UnsupportedOptIn(
		control, baseline, preBoot, candidate, priorRevision, controlRevision, candidateRevision, declared,
	))

	undeclared := cloneSSOSnapshot(preBoot)
	undeclared.Files["plugins/unrelated.yml"] = "600:unrelated"
	require.ErrorContains(t, compareSSOOrder06UnsupportedOptIn(
		control, baseline, undeclared, candidate, priorRevision, controlRevision, candidateRevision, declared,
	), "unexpected home file")
}

func TestSSOOrder06PostCommitRetryComparisonAcceptsV3Control(t *testing.T) {
	cell := ssoUpgradeCell{Name: "sqlite/auth-off/no-tenancy", Engine: "sqlite", Mode: ssoUpgradeMode{UsageHistory: true}}
	setSSOUpgradeFeatureEnvironment(t, cell.Mode)
	candidateRevision := strings.Repeat("a", 40)
	harness := &ssoUpgradeHarness{
		order: "06", control: ssoUpgradeBuild{Revision: ssoUpgradeOrder06ControlRevision},
		candidate: ssoUpgradeBuild{Revision: candidateRevision},
	}
	target := harness.newSSOOrder06ProfileTarget(t, cell, 3, 2)
	runtime, err := harness.boot(t.Context(), harness.candidate, target, cell)
	require.NoError(t, err)
	defer func() { require.NoError(t, runtime.close()) }()
	probes := runtime.probes(t, cell)
	control := cloneSSOSnapshot(target.snapshot(t))
	control.Tables["kandev_meta"] = setSSOOrder06Version(
		control.Tables["kandev_meta"], harness.control.Revision,
	)

	harness.assertOrdinarySSOProfile(t, target, 3, 2)
	require.NoError(t, compareSSOOrder06Snapshots(
		control, target.snapshot(t), harness.control.Revision, harness.candidate.Revision, nil,
	))
	require.Equal(t, "auth-disabled", probes.Logins["admin-old"])
	require.Equal(t, "auth-disabled", probes.Logins["member-new"])
}

func TestSSOOrder06PreExpansionFaultRetriesMeasureOneAuthV3Effect(t *testing.T) {
	cell := ssoUpgradeCell{Name: "sqlite/local/tenancy-off", Engine: "sqlite", Mode: ssoUpgradeMode{Auth: true, UsageHistory: true}}
	setSSOUpgradeFeatureEnvironment(t, cell.Mode)
	harness := &ssoUpgradeHarness{candidate: ssoUpgradeBuild{Name: "candidate", Revision: strings.Repeat("a", 40)}}
	target := harness.newSSOOrder06ProfileTarget(t, cell, 2, 2)
	before := target.snapshot(t)
	err := prepareSSOOrder06Pair(t, target, 3, 2, "auth")
	require.ErrorContains(t, err, "injected offline preparation failure after auth")
	afterFailure := target.snapshot(t)
	require.Equal(t, ssoOrder06TableDigests(before), ssoOrder06TableDigests(afterFailure))
	require.Equal(t, before.Files, afterFailure.Files)
	var markerRows int
	require.NoError(t, target.rawDB(t).Get(&markerRows, `SELECT COUNT(*) FROM auth_sso_schema_version WHERE version = 3`))
	require.Zero(t, markerRows)

	for attempt := 1; attempt <= 2; attempt++ {
		require.NoError(t, prepareSSOOrder06Pair(t, target, 3, 2, ""))
		target.assertSchemaVersion(t, harness.candidate.Revision)
		harness.assertOrdinarySSOProfile(t, target, 3, 2)
		require.NoError(t, target.rawDB(t).Get(&markerRows, `SELECT COUNT(*) FROM auth_sso_schema_version WHERE version = 3`))
		require.Equal(t, 1, markerRows, "retry %d must leave one v3 marker", attempt)
	}
}

func TestSSOOrder06RestartParityPreservesPersistedLocalSessionAndIsolatesProbeWrites(t *testing.T) {
	cell := ssoUpgradeCell{Name: "sqlite/local/tenancy-off", Engine: "sqlite", Mode: ssoUpgradeMode{Auth: true, UsageHistory: true}}
	setSSOUpgradeFeatureEnvironment(t, cell.Mode)
	candidateRevision := strings.Repeat("a", 40)
	harness := &ssoUpgradeHarness{candidate: ssoUpgradeBuild{Name: "candidate", Revision: candidateRevision}}
	target := harness.newSSOOrder06ProfileTarget(t, cell, 3, 2)
	runtime, err := harness.boot(t.Context(), harness.candidate, target, cell)
	require.NoError(t, err)
	user, token, err := runtime.authSvc.Login(t.Context(), "admin@example.test", ssoUpgradeSeedPassword,
		"order06-restart-regression", "127.0.0.1")
	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, ssoSeedAdminUserID, user.ID)
	require.NoError(t, runtime.close())

	runtime, err = harness.boot(t.Context(), harness.candidate, target, cell)
	require.NoError(t, err)
	identity, valid, err := runtime.authSvc.ResolveSessionToken(t.Context(), token, "127.0.0.1")
	require.NoError(t, err)
	require.True(t, valid, "local session must remain valid across the candidate restart")
	require.Equal(t, ssoSeedAdminUserID, identity.UserID)
	require.NoError(t, runtime.close())

	parityTarget := harness.newSSOOrder06ProfileTarget(t, cell, 3, 2)
	runtime, err = harness.boot(t.Context(), harness.candidate, parityTarget, cell)
	require.NoError(t, err)
	require.NoError(t, runtime.close())
	runtime, err = harness.boot(t.Context(), harness.candidate, parityTarget, cell)
	require.NoError(t, err)
	afterRestart := parityTarget.snapshot(t)
	control := cloneSSOSnapshot(afterRestart)
	control.Tables["kandev_meta"] = setSSOOrder06Version(
		control.Tables["kandev_meta"], ssoUpgradeOrder06ControlRevision,
	)
	require.NoError(t, compareSSOOrder06Snapshots(
		control, afterRestart, ssoUpgradeOrder06ControlRevision, candidateRevision, nil,
	), "read-only restart parity must use a copy without local-login writes")
	require.NoError(t, runtime.close())
}

func TestSSOOrder06InstalledRestartParityRejectsUnrelatedRowsWithoutRewriting(t *testing.T) {
	candidateRevision := strings.Repeat("a", 40)
	cell := ssoUpgradeCell{Name: "sqlite/auth-off/no-tenancy", Engine: "sqlite", Mode: ssoUpgradeMode{UsageHistory: true}}
	setSSOUpgradeFeatureEnvironment(t, cell.Mode)
	for _, testCase := range []struct {
		name         string
		restartCount int
	}{
		{name: "restart-1-installed", restartCount: 1},
		{name: "restart-2-installed", restartCount: 2},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			harness := &ssoUpgradeHarness{candidate: ssoUpgradeBuild{Name: "candidate", Revision: candidateRevision}}
			target := harness.newSSOOrder06ProfileTarget(t, cell, 3, 2)
			runtime, err := harness.boot(t.Context(), harness.candidate, target, cell)
			require.NoError(t, err)
			ledgerPath := filepath.Join(target.home, "plugins", "approvals.json")
			require.NoError(t, os.MkdirAll(filepath.Dir(ledgerPath), 0o700))
			require.NoError(t, os.WriteFile(ledgerPath,
				[]byte(`{"approvals":{},"events":[],"tombstones":{},"idempotency":{},"idempotency_inputs":{}}`), 0o600))
			require.NoError(t, runtime.close())
			for boot := 0; boot < testCase.restartCount; boot++ {
				runtime, err = harness.boot(t.Context(), harness.candidate, target, cell)
				require.NoError(t, err)
				if boot+1 < testCase.restartCount {
					require.NoError(t, runtime.close())
				}
			}
			control := cloneSSOSnapshot(target.snapshot(t))
			control.Tables["kandev_meta"] = setSSOOrder06Version(
				control.Tables["kandev_meta"], ssoUpgradeOrder06ControlRevision,
			)
			_, err = target.rawDB(t).Exec(`UPDATE settings SET value = 'light' WHERE key = 'seed.setting.theme'`)
			require.NoError(t, err)
			before := target.snapshot(t)
			comparisonErr := compareSSOOrder06InstalledCheckpoint(
				ledgerPath, control, before, ssoUpgradeOrder06ControlRevision, candidateRevision, nil,
			)
			require.ErrorContains(t, comparisonErr, "settings")
			after := target.snapshot(t)
			require.Equal(t, before, after, "parity checking must not rewrite candidate rows")
			var theme string
			require.NoError(t, target.rawDB(t).Get(&theme, `SELECT value FROM settings WHERE key = 'seed.setting.theme'`))
			require.Equal(t, "light", theme, "the unrelated candidate row must remain changed after rejection")
			require.NoError(t, runtime.close())
		})
	}
}

type ssoOrder06EvidenceFixture struct {
	evidence ssoOrder06Evidence
	expected ssoOrder06Expected
}

func newSSOOrder06EvidenceFixture(t *testing.T) ssoOrder06EvidenceFixture {
	t.Helper()
	root := t.TempDir()
	archivePath := filepath.Join(root, "oidc-validation.tar.gz")
	archive := []byte("synthetic reviewed archive")
	require.NoError(t, os.WriteFile(archivePath, archive, 0o600))
	archiveDigest := sha256.Sum256(archive)
	installRoot := filepath.Join(root, "home", "plugins", "kandev-plugin-oidc", "0.1.0")
	require.NoError(t, os.MkdirAll(filepath.Join(installRoot, "server"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(installRoot, "manifest.yaml"), []byte("id: kandev-plugin-oidc\nversion: 0.1.0\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(installRoot, "server", "plugin"), []byte("synthetic binary"), 0o755))
	installDigest, err := pkgtar.DigestTree(installRoot)
	require.NoError(t, err)
	installFiles, err := ssoCaptureFiles(installRoot)
	require.NoError(t, err)
	historical := ssoOrder05Candidate(ssoOrder05BaseSnapshot(ssoUpgradeOrder06PriorRevision))
	historical.Tables["kandev_meta"] = setSSOOrder06Version(historical.Tables["kandev_meta"], ssoUpgradeOrder06PriorRevision)
	control := cloneSSOSnapshot(historical)
	control.Tables["kandev_meta"] = setSSOOrder06Version(control.Tables["kandev_meta"], ssoUpgradeOrder06ControlRevision)
	candidate := cloneSSOSnapshot(control)
	candidate.Tables["kandev_meta"] = setSSOOrder06Version(candidate.Tables["kandev_meta"], strings.Repeat("a", 40))
	candidate.Files[ssoOrder06PluginRecordPath] = "600:synthetic-record"
	approvalLedgerPath := filepath.Join(root, "home", "plugins", "approvals.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(approvalLedgerPath), 0o700))
	require.NoError(t, os.WriteFile(approvalLedgerPath,
		[]byte("{\"approvals\":{},\"events\":[],\"tombstones\":{},\"idempotency\":{},\"idempotency_inputs\":{}}\n"), 0o600))
	candidate.Files["plugins/approvals.json"] = "600:empty-approval-ledger"
	for relative, digest := range installFiles {
		candidate.Files["plugins/kandev-plugin-oidc/0.1.0/"+relative] = digest
	}
	probes := &ssoCellProbes{
		Readiness: true, EngineVersion: "sqlite:3.51.1", AuthMode: "legacy", StateMode: "enabled",
		AdminCount: "1", Settings: map[string]string{"seed.setting.theme": "dark"},
		Logins:        map[string]string{"local-member": "accepted"},
		Credentials:   map[string]string{"session-valid": "accepted", "pat-valid": "accepted"},
		IdentityLinks: map[string]string{"legacy": "retained"}, Roles: []string{"admin", "member"},
		ManualGrants: []string{"workspace-manual:viewer"}, WorkspaceAccess: []string{"seed-workspace:read"},
		SSOProviders: []string{"local"},
	}
	candidateRevision := strings.Repeat("a", 40)
	overlayDigest := sha256.Sum256([]byte("synthetic reviewed overlay"))
	checkpoint := &ssoUpgradeCheck{
		Revision: candidateRevision, SchemaVersion: candidateRevision,
		TableDigest: "table-digest", FileDigest: "file-digest",
		ProbeDigest: ssoProbeDigest(probes), MatchBaseline: true,
		Details: map[string]string{
			"oidc_plugin_installed": "true", "oidc_approval_ledger_empty": "true",
			"oidc_archive_sha256": hex.EncodeToString(archiveDigest[:]), "oidc_package_tree": installDigest,
		},
	}
	withoutPackage := &ssoUpgradeCheck{
		Revision: candidateRevision, SchemaVersion: candidateRevision,
		TableCount: checkpoint.TableCount, TableDigest: checkpoint.TableDigest, FileDigest: "without-package-files",
		ProbeDigest: checkpoint.ProbeDigest, MatchBaseline: true,
		Details: map[string]string{"oidc_plugin_installed": "false"},
	}
	sourceDigest := ssoOverallDigest(ssoUpgradeOrder06PriorSourceDigests)
	return ssoOrder06EvidenceFixture{
		evidence: ssoOrder06Evidence{
			PriorRevision: ssoUpgradeOrder06PriorRevision, ControlRevision: ssoUpgradeOrder06ControlRevision,
			CandidateRevision: candidateRevision, PriorSourceDigest: sourceDigest,
			OverlayDigest: hex.EncodeToString(overlayDigest[:]), ArchivePath: archivePath,
			ArchiveLength: int64(len(archive)), ArchiveDigest: hex.EncodeToString(archiveDigest[:]),
			InstallRoot: installRoot, ApprovalLedgerPath: approvalLedgerPath,
			PluginRecordPresent: true, PluginID: "kandev-plugin-oidc", PluginVersion: "0.1.0",
			Historical: historical, Control: control, CandidateControl: cloneSSOSnapshot(control),
			Candidate: candidate, CellName: "sqlite", Engine: "sqlite",
			BaselineProbes: probes, ObservedProbes: cloneSSOProbes(probes),
			Checkpoints: map[string]*ssoUpgradeCheck{
				"upgrade": withoutPackage, "upgrade-installed": checkpoint,
			},
			RetryEffects: map[string]int{
				"auth-interrupt-before-commit":                   0,
				"auth-interrupt-retry-1":                         1,
				"auth-interrupt-retry-2":                         1,
				"auth-interrupt-after-commit-before-version-ack": 1,
				"auth-post-commit-retry-1":                       1,
				"auth-post-commit-retry-2":                       1,
			},
		},
		expected: ssoOrder06Expected{
			PriorRevision: ssoUpgradeOrder06PriorRevision, ControlRevision: ssoUpgradeOrder06ControlRevision,
			CandidateRevision: candidateRevision, PriorSourceDigest: sourceDigest,
			OverlayDigest: hex.EncodeToString(overlayDigest[:]), ArchiveLength: int64(len(archive)),
			ArchiveDigest: hex.EncodeToString(archiveDigest[:]), InstallDigest: installDigest,
			PluginID: "kandev-plugin-oidc", PluginVersion: "0.1.0", CellName: "sqlite", Engine: "sqlite",
		},
	}
}

func setSSOOrder06Version(table ssoTableData, version string) ssoTableData {
	for i := range table.Rows {
		if ssoIsSchemaVersionRow("kandev_meta", table.Columns, table.Rows[i]) {
			table.Rows[i][1] = ssoCellValue{Kind: "string", Value: version}
		}
	}
	return table
}

func setSSOOrder06Marker(table ssoTableData, version int) ssoTableData {
	for i := range table.Rows {
		table.Rows[i][1] = ssoCellValue{Kind: "int", Value: fmt.Sprint(version)}
	}
	return table
}

func mutateSSOOrder06Binding(table ssoTableData, issuer string) ssoTableData {
	for i := range table.Rows {
		table.Rows[i][1] = ssoCellValue{Kind: "string", Value: issuer}
	}
	return table
}

func cloneSSOProbes(probes *ssoCellProbes) *ssoCellProbes {
	clone := *probes
	clone.Settings = maps.Clone(probes.Settings)
	clone.Logins = maps.Clone(probes.Logins)
	clone.Credentials = maps.Clone(probes.Credentials)
	clone.IdentityLinks = maps.Clone(probes.IdentityLinks)
	clone.Roles = append([]string(nil), probes.Roles...)
	clone.ManualGrants = append([]string(nil), probes.ManualGrants...)
	clone.WorkspaceAccess = append([]string(nil), probes.WorkspaceAccess...)
	clone.SSOProviders = append([]string(nil), probes.SSOProviders...)
	return &clone
}
