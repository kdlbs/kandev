package process

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestE2EDiskCapacityReaderIsProfileGatedAndDynamic(t *testing.T) {
	fixturePath := filepath.Join(t.TempDir(), "capacity.json")
	if err := os.WriteFile(fixturePath, []byte(`{"total_bytes":1000,"available_bytes":0}`), 0o600); err != nil {
		t.Fatal(err)
	}
	entries := []string{e2eDiskCapacityFileEnv + "=" + fixturePath}
	t.Setenv("KANDEV_E2E_MOCK", "")
	t.Setenv("KANDEV_DEBUG_DEV_MODE", "")
	if reader := e2eDiskCapacityReader(entries); reader != nil {
		t.Fatal("capacity override must be unavailable outside the e2e profile")
	}

	t.Setenv("KANDEV_E2E_MOCK", "true")
	reader := e2eDiskCapacityReader(entries)
	if reader == nil {
		t.Fatal("capacity override is unavailable in the e2e profile")
	}
	first, err := reader(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("read first e2e capacity: %v", err)
	}
	if first.TotalBytes != 1000 || first.AvailableBytes != 0 {
		t.Fatalf("first e2e capacity = %+v", first)
	}
	if err := os.WriteFile(fixturePath, []byte(`{"total_bytes":1000,"available_bytes":800}`), 0o600); err != nil {
		t.Fatal(err)
	}
	second, err := reader(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("read recovered e2e capacity: %v", err)
	}
	if second.AvailableBytes != 800 {
		t.Fatalf("recovered e2e capacity = %+v", second)
	}
}
