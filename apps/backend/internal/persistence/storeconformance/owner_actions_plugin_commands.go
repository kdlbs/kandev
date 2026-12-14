package storeconformance

import (
	"errors"
	"fmt"
	"time"

	pluginstate "github.com/kdlbs/kandev/apps/backend/internal/plugins/state"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	testconformance "github.com/kdlbs/kandev/apps/backend/internal/testutil/storeconformance"
)

const (
	conformanceInstallation = "conformance-installation"
	conformanceProvider     = "conformance-provider"
)

func pluginCommandStoreFactory(s testconformance.ScenarioContext) (*pluginstate.CommandStore, error) {
	return pluginstate.NewCommandStore(ownerPool(s))
}

// pluginIdentityLinkAction drives the command store's identity-link API. A
// subject identifies the record: linking the same subject again replaces the
// row, which is how the owning API updates a link.
func pluginIdentityLinkAction() apiAction {
	link := func(id, displayName string) pluginstate.IdentityLink {
		return pluginstate.IdentityLink{
			InstallationID: conformanceInstallation, Provider: conformanceProvider,
			Subject: id, UserID: "user-" + id, DisplayName: displayName,
		}
	}
	action := apiAction{name: "plugin_identity_links"}
	action.create = func(s testconformance.ScenarioContext, id string) (any, error) {
		store, err := pluginCommandStoreFactory(s)
		if err != nil {
			return nil, err
		}
		created, err := store.LinkIdentity(s.Context, link(id, "created"))
		if err != nil {
			return nil, err
		}
		return &created, nil
	}
	action.read = func(s testconformance.ScenarioContext, id string) (any, error) {
		store, err := pluginCommandStoreFactory(s)
		if err != nil {
			return nil, err
		}
		found, err := store.FindIdentityLink(s.Context, conformanceInstallation, conformanceProvider, id)
		if err != nil {
			return nil, err
		}
		return &found, nil
	}
	action.update = func(s testconformance.ScenarioContext, id string, _ any) error {
		store, err := pluginCommandStoreFactory(s)
		if err != nil {
			return err
		}
		_, err = store.LinkIdentity(s.Context, link(id, "updated"))
		return err
	}
	action.assertUpdated = func(_, after any, id string) error {
		if got, ok := after.(*pluginstate.IdentityLink); !ok || got.DisplayName != "updated" {
			return fmt.Errorf("plugin identity link %q was not updated: %+v", id, after)
		}
		return nil
	}
	action.delete = func(s testconformance.ScenarioContext, id string) error {
		store, err := pluginCommandStoreFactory(s)
		if err != nil {
			return err
		}
		found, err := store.FindIdentityLink(s.Context, conformanceInstallation, conformanceProvider, id)
		if err != nil {
			return err
		}
		return store.DeleteIdentityLink(s.Context, conformanceInstallation, found.ID)
	}
	action.assertDeleted = func(s testconformance.ScenarioContext, id string, _ any) error {
		store, err := pluginCommandStoreFactory(s)
		if err != nil {
			return err
		}
		if _, err := store.FindIdentityLink(s.Context, conformanceInstallation, conformanceProvider, id); !errors.Is(err, pluginstate.ErrIdentityLinkNotFound) {
			return fmt.Errorf("plugin identity link %q after delete: %v", id, err)
		}
		return nil
	}
	return action
}

// pluginSourceIssueLinkAction drives the command store's immutable
// task/source association. Repeating the identical link is the supported
// update path; a different association is a conflict.
func pluginSourceIssueLinkAction() apiAction {
	return apiAction{
		name:          "plugin_task_source_issue_links",
		create:        pluginSourceIssueLinkCreate,
		read:          pluginSourceIssueLinkRead,
		update:        pluginSourceIssueLinkUpdate,
		assertUpdated: pluginSourceIssueLinkAssertUpdated,
		delete:        pluginSourceIssueLinkDelete,
		assertDeleted: pluginSourceIssueLinkAssertDeleted,
		conflict:      pluginSourceIssueLinkConflict,
		transaction:   pluginSourceIssueLinkTransaction,
	}
}

func pluginSourceIssueLinkCreate(s testconformance.ScenarioContext, id string) (any, error) {
	taskID, _, err := ensureConformanceTaskAndSession(s, id)
	if err != nil {
		return nil, err
	}
	store, workspaceID, err := conformanceSourceIssueLinkStore(s)
	if err != nil {
		return nil, err
	}
	version, err := conformanceTaskVersion(s, taskID)
	if err != nil {
		return nil, err
	}
	created, _, err := store.LinkTaskSourceIssue(s.Context, conformanceSourceIssueLink(workspaceID, taskID, id), version)
	if err != nil {
		return nil, err
	}
	return &created, nil
}

func pluginSourceIssueLinkRead(s testconformance.ScenarioContext, id string) (any, error) {
	store, workspaceID, err := conformanceSourceIssueLinkStore(s)
	if err != nil {
		return nil, err
	}
	found, err := store.GetTaskSourceIssueLink(s.Context, workspaceID, id+"-task")
	if err != nil {
		return nil, err
	}
	return &found, nil
}

func pluginSourceIssueLinkUpdate(s testconformance.ScenarioContext, id string, _ any) error {
	store, workspaceID, err := conformanceSourceIssueLinkStore(s)
	if err != nil {
		return err
	}
	version, err := conformanceTaskVersion(s, id+"-task")
	if err != nil {
		return err
	}
	_, _, err = store.LinkTaskSourceIssue(s.Context, conformanceSourceIssueLink(workspaceID, id+"-task", id), version)
	return err
}

func pluginSourceIssueLinkAssertUpdated(_, after any, _ string) error {
	if got, ok := after.(*pluginstate.SourceIssueLink); !ok || got.Provider != conformanceProvider {
		return fmt.Errorf("plugin source issue link was not retained: %+v", after)
	}
	return nil
}

func pluginSourceIssueLinkDelete(s testconformance.ScenarioContext, id string) error {
	store, workspaceID, err := conformanceSourceIssueLinkStore(s)
	if err != nil {
		return err
	}
	return store.DeleteTaskSourceIssueLink(s.Context, workspaceID, id+"-task")
}

func pluginSourceIssueLinkAssertDeleted(s testconformance.ScenarioContext, id string, _ any) error {
	store, workspaceID, err := conformanceSourceIssueLinkStore(s)
	if err != nil {
		return err
	}
	if _, err := store.GetTaskSourceIssueLink(s.Context, workspaceID, id+"-task"); !errors.Is(err, pluginstate.ErrSourceIssueLinkNotFound) {
		return fmt.Errorf("plugin source issue link %q after delete: %v", id, err)
	}
	return nil
}

func pluginSourceIssueLinkConflict(s testconformance.ScenarioContext, id string, _ any) error {
	store, workspaceID, err := conformanceSourceIssueLinkStore(s)
	if err != nil {
		return err
	}
	version, err := conformanceTaskVersion(s, id+"-task")
	if err != nil {
		return err
	}
	_, _, err = store.LinkTaskSourceIssue(s.Context,
		conformanceSourceIssueLink(workspaceID, id+"-task", id+"-other"), version)
	if !errors.Is(err, pluginstate.ErrSourceIssueLinkConflict) {
		return fmt.Errorf("plugin source issue link conflict = %v", err)
	}
	return nil
}

func pluginSourceIssueLinkTransaction(s testconformance.ScenarioContext, id string) error {
	store, workspaceID, err := conformanceSourceIssueLinkStore(s)
	if err != nil {
		return err
	}
	before, err := store.GetTaskSourceIssueLink(s.Context, workspaceID, id+"-task")
	if err != nil {
		return err
	}
	version, err := conformanceTaskVersion(s, id+"-task")
	if err != nil {
		return err
	}
	if _, _, err := store.LinkTaskSourceIssue(s.Context,
		conformanceSourceIssueLink(workspaceID, id+"-task", id+"-other"), version); !errors.Is(err, pluginstate.ErrSourceIssueLinkConflict) {
		return fmt.Errorf("plugin source issue link transaction conflict = %v", err)
	}
	after, err := store.GetTaskSourceIssueLink(s.Context, workspaceID, id+"-task")
	if err != nil {
		return err
	}
	if after.Provider != before.Provider || after.SourceID != before.SourceID ||
		after.CreatedAt != before.CreatedAt || after.UpdatedAt != before.UpdatedAt {
		return fmt.Errorf("plugin source issue link transaction changed the stored association")
	}
	return nil
}

func conformanceSourceIssueLinkStore(s testconformance.ScenarioContext) (*pluginstate.CommandStore, string, error) {
	workspaceID, err := conformanceWorkspaceID(s)
	if err != nil {
		return nil, "", err
	}
	store, err := pluginCommandStoreFactory(s)
	if err != nil {
		return nil, "", err
	}
	return store, workspaceID, nil
}

func conformanceTaskVersion(s testconformance.ScenarioContext, taskID string) (string, error) {
	repo, err := taskFactory(s)
	if err != nil {
		return "", err
	}
	value, err := invokeRecord(repo, "GetTask", s.Context, taskID)
	if err != nil {
		return "", err
	}
	task, ok := value.(*taskmodels.Task)
	if !ok || task == nil {
		return "", fmt.Errorf("GetTask returned %T", value)
	}
	return task.UpdatedAt.UTC().Format(time.RFC3339Nano), nil
}

func conformanceSourceIssueLink(workspaceID, taskID, sourceID string) pluginstate.SourceIssueLink {
	return pluginstate.SourceIssueLink{
		WorkspaceID: workspaceID, TaskID: taskID, Provider: conformanceProvider,
		InstallationID: conformanceInstallation, SourceID: sourceID,
		SourceURL: "https://tracker.example/issues/" + sourceID,
	}
}
