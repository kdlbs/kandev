package profile

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuiltinDescriptorsOwnNamesDefaultsAndActions(t *testing.T) {
	catalog := BuiltinPackageCatalog()
	require.Len(t, catalog, 6)
	wantNames := map[PackageID]string{PackageCore: "kandev", PackageConfiguration: "kandev-configuration", PackageRichOutput: "kandev-rich-output", PackageWalkthroughs: "kandev-walkthroughs", PackageDiagnostics: "kandev-diagnostics", PackageSubscriptions: "kandev-subscriptions"}
	seen := make(map[string]bool)
	for _, descriptor := range catalog {
		require.Equal(t, wantNames[descriptor.ID], descriptor.RuntimeName)
		require.NotEmpty(t, descriptor.LabelKey)
		require.NotEmpty(t, descriptor.DescriptionKey)
		require.NotEmpty(t, descriptor.Surfaces)
		require.NotEmpty(t, descriptor.Tools)
		for _, tool := range descriptor.Tools {
			require.False(t, seen[tool.Name], tool.Name)
			seen[tool.Name] = true
			require.Equal(t, descriptor.ID, BuiltinToolPackage(tool.Name))
			require.NotEmpty(t, tool.Actions, tool.Name)
		}
		switch descriptor.ID {
		case PackageCore:
			require.Equal(t, "required", descriptor.DefaultPolicy)
			require.ElementsMatch(t, descriptor.Surfaces, descriptor.RequiredSurfaces)
		case PackageConfiguration:
			require.Equal(t, "available", descriptor.DefaultPolicy)
			require.Equal(t, []Surface{SurfaceConfiguration}, descriptor.RequiredSurfaces)
		default:
			require.Equal(t, "default", descriptor.DefaultPolicy)
			require.Empty(t, descriptor.RequiredSurfaces)
		}
	}
	require.Len(t, seen, len(builtinToolPackages))
	catalog[0].Tools[0].Actions[0] = "corrupt"
	require.NotEqual(t, catalog[0].Tools, BuiltinPackageCatalog()[0].Tools)
}

func TestSubscriptionsPackageEligibilityAndDescriptor(t *testing.T) {
	const subscriptions PackageID = "subscriptions"
	require.True(t, PackageEligible(subscriptions, SurfaceKanbanTask))
	require.True(t, PackageEligible(subscriptions, SurfaceAutomation))
	require.False(t, PackageEligible(subscriptions, SurfaceOfficeTask))
	require.False(t, PackageEligible(subscriptions, SurfaceConfiguration))

	var descriptor *BuiltinPackageDescriptor
	for _, candidate := range BuiltinPackageCatalog() {
		if candidate.ID == subscriptions {
			descriptor = &candidate
			break
		}
	}
	require.NotNil(t, descriptor)
	require.Equal(t, "kandev-subscriptions", descriptor.RuntimeName)
	require.Equal(t, "default", descriptor.DefaultPolicy)
	require.ElementsMatch(t, []string{
		"subscribe_kandev", "unsubscribe_kandev", "list_subscriptions_kandev",
	}, descriptorToolNames(*descriptor))
}

func TestHomeCardRefreshToolBelongsToCorePackage(t *testing.T) {
	require.Equal(t, PackageCore, BuiltinToolPackage("set_home_card_refresh_kandev"))
}

func TestBuiltinPackageCatalogForFeaturesFiltersHomeCardTools(t *testing.T) {
	off := BuiltinPackageCatalogForFeatures(false)
	on := BuiltinPackageCatalogForFeatures(true)
	var offCore, onCore BuiltinPackageDescriptor
	for _, descriptor := range off {
		if descriptor.ID == PackageCore {
			offCore = descriptor
		}
	}
	for _, descriptor := range on {
		if descriptor.ID == PackageCore {
			onCore = descriptor
		}
	}
	require.Equal(t, len(onCore.Tools)-len(homeCardTools), len(offCore.Tools))
	for _, tool := range offCore.Tools {
		require.False(t, IsHomeCardTool(tool.Name), tool.Name)
	}
}

func TestEnvironmentSetupToolsBelongToCorePackage(t *testing.T) {
	require.Equal(t, PackageCore, BuiltinToolPackage("get_environment_setup_kandev"))
	require.Equal(t, PackageCore, BuiltinToolPackage("propose_environment_setup_kandev"))
}

func descriptorToolNames(descriptor BuiltinPackageDescriptor) []string {
	names := make([]string, 0, len(descriptor.Tools))
	for _, tool := range descriptor.Tools {
		names = append(names, tool.Name)
	}
	return names
}
