package backendapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/kdlbs/kandev/apps/backend/internal/auth"
	authhttpmw "github.com/kdlbs/kandev/apps/backend/internal/auth/httpmw"
	authstore "github.com/kdlbs/kandev/apps/backend/internal/auth/store"
	"github.com/kdlbs/kandev/apps/backend/internal/common/config"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/persistence/requiredstores"
	"github.com/kdlbs/kandev/apps/backend/internal/startup"
	"github.com/kdlbs/kandev/apps/backend/internal/system/maintenance"
	userstore "github.com/kdlbs/kandev/apps/backend/internal/user/store"
)

func TestPersistenceMiddlewareRemainsAvailableDuringManagedMaintenance(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gin.SetMode(gin.TestMode)
		conn, err := sqlx.Open("sqlite3", ":memory:")
		if err != nil {
			t.Fatalf("open sqlite: %v", err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		conn.SetMaxOpenConns(1)
		if _, err := conn.Exec("CREATE TABLE tasks (id TEXT PRIMARY KEY)"); err != nil {
			t.Fatalf("create tasks table: %v", err)
		}
		pool := db.NewPool(conn, conn)
		tracker, err := requiredstores.NewTracker([]requiredstores.Descriptor{{
			ID: "task", OwnerPackage: "internal/task", RequiredTables: []string{"tasks"},
			Sweep: startup.StepStoresRepositories,
		}})
		if err != nil {
			t.Fatalf("NewTracker: %v", err)
		}
		if err := tracker.RecordSuccess("task"); err != nil {
			t.Fatalf("RecordSuccess: %v", err)
		}
		core, logs := observer.New(zap.DebugLevel)
		log, err := logger.NewFromZap(zap.New(core))
		if err != nil {
			t.Fatalf("NewFromZap: %v", err)
		}
		health := requiredstores.NewHealth(tracker, pool, log)
		if err := health.Check(context.Background()); err != nil {
			t.Fatalf("initial Check: %v", err)
		}

		release, ok := maintenance.ForPool(pool).TryAcquire()
		if !ok {
			t.Fatal("maintenance lease unavailable")
		}
		t.Cleanup(release)
		tx, err := conn.Beginx()
		if err != nil {
			t.Fatalf("begin writer transaction: %v", err)
		}
		t.Cleanup(func() { _ = tx.Rollback() })

		health.SetInterval(time.Millisecond)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		stop := health.Start(ctx)
		t.Cleanup(func() { _ = stop() })
		time.Sleep(time.Millisecond)
		synctest.Wait()

		if !health.Healthy() {
			t.Fatal("required persistence became unhealthy during managed maintenance")
		}
		if count := logs.FilterMessage("required persistence probe deferred during database maintenance").Len(); count == 0 {
			t.Fatal("periodic health probe did not report maintenance deferral")
		}

		router := gin.New()
		router.Use(requiredPersistenceMiddleware(health))
		router.GET("/api/v1/tasks", func(c *gin.Context) { c.Status(http.StatusOK) })
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/tasks", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("stateful request status = %d, want %d", rec.Code, http.StatusOK)
		}
	})
}

func TestRequiredPersistenceMiddlewareBlocksStatefulTrafficButAllowsDiagnostics(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tracker, err := requiredstores.NewTracker([]requiredstores.Descriptor{{
		ID: "task", OwnerPackage: "internal/task", RequiredTables: []string{"tasks"},
		Sweep: startup.StepStoresRepositories,
	}})
	if err != nil {
		t.Fatalf("NewTracker: %v", err)
	}
	if err := tracker.RecordSuccess("task"); err != nil {
		t.Fatalf("RecordSuccess: %v", err)
	}
	if err := tracker.RecordProbe("task", errTestPersistence); err != nil {
		t.Fatalf("RecordProbe: %v", err)
	}

	router := gin.New()
	router.Use(requiredPersistenceMiddleware(requiredstores.NewHealth(tracker, nil, nil)))
	router.GET("/api/v1/tasks", func(c *gin.Context) { c.Status(http.StatusOK) })
	router.GET("/api/v1/system/diagnostics/persistence", func(c *gin.Context) { c.Status(http.StatusOK) })
	router.GET("/health", func(c *gin.Context) { c.Status(http.StatusOK) })
	router.GET("/ready", func(c *gin.Context) { c.Status(http.StatusOK) })
	router.GET("/ws", func(c *gin.Context) { c.Status(http.StatusOK) })
	router.GET("/mcp", func(c *gin.Context) { c.Status(http.StatusOK) })

	blocked := httptest.NewRecorder()
	router.ServeHTTP(blocked, httptest.NewRequest(http.MethodPost, "/api/v1/tasks", nil))
	if blocked.Code != http.StatusServiceUnavailable {
		t.Fatalf("blocked status = %d, want %d", blocked.Code, http.StatusServiceUnavailable)
	}
	if blocked.Header().Get("Content-Type") == "" {
		t.Fatal("blocked response has no content type")
	}

	for _, path := range []string{"/ws", "/mcp"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("%s status = %d, want %d", path, rec.Code, http.StatusServiceUnavailable)
		}
	}

	for _, path := range []string{
		"/api/v1/system/diagnostics/persistence", "/health", "/ready",
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want %d", path, rec.Code, http.StatusOK)
		}
	}
}

func TestRequiredPersistenceMiddlewareAllowsUsageReaderCleanupWhileUnavailable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tracker, err := requiredstores.NewTracker([]requiredstores.Descriptor{{
		ID: "task", OwnerPackage: "internal/task", RequiredTables: []string{"tasks"},
		Sweep: startup.StepStoresRepositories,
	}})
	if err != nil {
		t.Fatalf("NewTracker: %v", err)
	}
	if err := tracker.RecordSuccess("task"); err != nil {
		t.Fatalf("RecordSuccess: %v", err)
	}
	if err := tracker.RecordProbe("task", errTestPersistence); err != nil {
		t.Fatalf("RecordProbe: %v", err)
	}

	router := gin.New()
	router.Use(requiredPersistenceMiddleware(requiredstores.NewHealth(tracker, nil, nil)))
	router.POST(e2eUsageHistoryControlPathPrefix+":workspaceID"+e2eUsageHistoryReleaseReaderPath, func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	router.POST(e2eUsageHistoryControlPathPrefix+":workspaceID/pause", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	router.POST(e2eUsageHistoryControlPathPrefix+":workspaceID"+e2eUsageHistoryResumePath, func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	for _, tc := range []struct {
		path string
		want int
	}{
		{e2eUsageHistoryControlPathPrefix + "workspace" + e2eUsageHistoryReleaseReaderPath, http.StatusOK},
		{e2eUsageHistoryControlPathPrefix + "workspace" + e2eUsageHistoryResumePath, http.StatusOK},
		{e2eUsageHistoryControlPathPrefix + "workspace/pause", http.StatusServiceUnavailable},
		{e2eUsageHistoryControlPathPrefix + "workspace/other" + e2eUsageHistoryReleaseReaderPath, http.StatusServiceUnavailable},
		{e2eUsageHistoryControlPathPrefix + "workspace/other" + e2eUsageHistoryResumePath, http.StatusServiceUnavailable},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, tc.path, nil))
		if rec.Code != tc.want {
			t.Errorf("POST %s status = %d, want %d", tc.path, rec.Code, tc.want)
		}
	}
}

func TestRequiredPersistenceMiddlewareRunsBeforeAuthentication(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tracker, err := requiredstores.NewTracker([]requiredstores.Descriptor{{
		ID: "task", OwnerPackage: "internal/task", RequiredTables: []string{"tasks"},
		Sweep: startup.StepStoresRepositories,
	}})
	if err != nil {
		t.Fatalf("NewTracker: %v", err)
	}
	if err := tracker.RecordSuccess("task"); err != nil {
		t.Fatalf("RecordSuccess: %v", err)
	}
	if err := tracker.RecordProbe("task", errTestPersistence); err != nil {
		t.Fatalf("RecordProbe: %v", err)
	}

	authResolved := false
	router := gin.New()
	// This middleware stands in for auth-enabled token resolution. If the
	// persistence gate is registered after it, a failed DB lookup becomes 401.
	router.Use(requiredPersistenceMiddleware(requiredstores.NewHealth(tracker, nil, nil)))
	router.Use(func(c *gin.Context) {
		authResolved = true
		c.AbortWithStatus(http.StatusUnauthorized)
	})
	router.GET("/api/v1/tasks", func(c *gin.Context) { c.Status(http.StatusOK) })

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/tasks", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	if authResolved {
		t.Fatal("authentication middleware ran before the persistence gate")
	}
}

func TestRequiredPersistenceMiddlewarePrecedesDatabaseBackedAuthentication(t *testing.T) {
	gin.SetMode(gin.TestMode)
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	users, cleanup, err := userstore.Provide(conn, conn)
	if err != nil {
		_ = conn.Close()
		t.Fatalf("user store: %v", err)
	}
	t.Cleanup(func() {
		_ = cleanup()
		_ = conn.Close()
	})
	store, err := authstore.New(conn, conn)
	if err != nil {
		t.Fatalf("auth store: %v", err)
	}
	cfg := &config.Config{}
	cfg.Features.Auth = true
	svc, err := auth.NewService(context.Background(), auth.Deps{Cfg: cfg, Store: store, Users: users})
	if err != nil {
		t.Fatalf("auth service: %v", err)
	}
	_, token, err := svc.Setup(context.Background(), "admin@example.test", "adminpass123", "Admin", "", "")
	if err != nil {
		t.Fatalf("setup auth session: %v", err)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}

	tracker, err := requiredstores.NewTracker([]requiredstores.Descriptor{{
		ID: "task", OwnerPackage: "internal/task", RequiredTables: []string{"tasks"},
		Sweep: startup.StepStoresRepositories,
	}})
	if err != nil {
		t.Fatalf("NewTracker: %v", err)
	}
	if err := tracker.RecordSuccess("task"); err != nil {
		t.Fatalf("RecordSuccess: %v", err)
	}
	if err := tracker.RecordProbe("task", errTestPersistence); err != nil {
		t.Fatalf("RecordProbe: %v", err)
	}

	router := gin.New()
	router.Use(requiredPersistenceMiddleware(requiredstores.NewHealth(tracker, nil, nil)))
	router.Use(authhttpmw.Middleware(svc))
	router.GET("/api/v1/tasks", func(c *gin.Context) { c.Status(http.StatusOK) })
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks", nil)
	req.AddCookie(&http.Cookie{Name: svc.CookieName(), Value: token})
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d (not authentication failure)", rec.Code, http.StatusServiceUnavailable)
	}
}
