package ssh

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/sshconnections"
	"github.com/kandev/kandev/internal/sshtransport"
	"github.com/kandev/kandev/internal/task/models"
	cryptossh "golang.org/x/crypto/ssh"
)

type workspaceRouteBarrier struct {
	*sshconnections.Service
	entered, proceed chan struct{}
}

func (b *workspaceRouteBarrier) OpenExecutorForManagementAt(ctx context.Context, id, stamp string) (*cryptossh.Client, *sshtransport.SSHTarget, func(), error) {
	close(b.entered)
	<-b.proceed
	return b.Service.OpenExecutorForManagementAt(ctx, id, stamp)
}

// @covers AC-EXECUTORS-SSH-WORKSPACES-002.10
func TestSSHWorkspaceRouteRebindBetweenHandlerLoadAndOpen(t *testing.T) {
	for _, operation := range []string{"scan", "remove", "recover"} {
		t.Run(operation, func(t *testing.T) {
			service, bind, routes := workspaceRouteDatabase(t)
			bind(routes[0])
			barrier := &workspaceRouteBarrier{Service: service, entered: make(chan struct{}), proceed: make(chan struct{})}
			release := sync.OnceFunc(func() { close(barrier.proceed) })
			defer release()
			config := map[string]string{sshconnections.ConnectionConfigKey: routes[0].Destination.ID, "ssh_connection_stamp": routes[0].Stamp}
			fetcher := &fakeReachabilityExecutorFetcher{executors: map[string]*models.Executor{"executor": sshExecutor("executor", models.ExecutorStatusActive, config)}}
			h := NewHandler(nil, fetcher, nil, nil, testHandlerLogger(), nil, nil)
			h.managedConnections = barrier
			router := gin.New()
			router.Use(func(c *gin.Context) {
				authn.SetOnGin(c, authn.Identity{UserID: "admin", Role: authn.RoleAdmin})
				c.Next()
			})
			h.registerHTTP(router)
			method, suffix := http.MethodPost, "/remove"
			body := workspaceRemoveRequest{ExpectedStamp: routes[0].Stamp, Root: "/work", Name: "same"}
			switch operation {
			case "scan":
				method, suffix = http.MethodGet, ""
			case "recover":
				body.Root, body.Name, body.RemovalID = "", "", "recorded-removal"
			}
			data, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			response, done := httptest.NewRecorder(), make(chan struct{})
			go func() {
				defer close(done)
				router.ServeHTTP(response, httptest.NewRequest(method, "/api/v1/ssh/executors/executor/workspaces"+suffix, strings.NewReader(string(data))))
			}()
			defer func() { release(); <-done }()
			select {
			case <-barrier.entered:
			case <-done:
				t.Fatalf("did not reach the checked open: %s", response.Body.String())
			case <-time.After(10 * time.Second):
				t.Fatal("handler did not reach open barrier")
			}
			bind(routes[1])
			release()
			<-done
			if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), `"code":"connection_changed"`) {
				t.Fatalf("rebind after load: %d %s", response.Code, response.Body.String())
			}
		})
	}
}

func workspaceRouteDatabase(t *testing.T) (*sshconnections.Service, func(sshconnections.Route), []sshconnections.Route) {
	t.Helper()
	connection, err := db.OpenSQLite(filepath.Join(t.TempDir(), "routes.db"))
	if err != nil {
		t.Fatal(err)
	}
	database := sqlx.NewDb(connection, "sqlite3")
	t.Cleanup(func() { _ = database.Close() })
	store, err := sshconnections.NewStore(database)
	if err != nil {
		t.Fatal(err)
	}
	service := sshconnections.NewService(true, store, nil)
	ctx := authn.WithIdentity(t.Context(), authn.Identity{UserID: "admin", Role: authn.RoleAdmin})
	var routes []sshconnections.Route
	for _, host := range []string{"host-a.invalid", "host-b.invalid"} {
		route, err := service.SaveConnection(ctx, sshconnections.SaveConnectionRequest{RequestID: uuid.NewString(), Connection: sshconnections.Connection{Name: host, Host: host, Port: 22, User: "fixture"}})
		if err != nil {
			t.Fatal(err)
		}
		routes = append(routes, route)
	}
	if _, err := database.Exec(`CREATE TABLE executors(id TEXT PRIMARY KEY, type TEXT, config TEXT, deleted_at TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}
	bind := func(route sshconnections.Route) {
		t.Helper()
		config, err := json.Marshal(map[string]string{sshconnections.ConnectionConfigKey: route.Destination.ID, "ssh_connection_stamp": route.Stamp})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := database.Exec(`INSERT INTO executors(id,type,config) VALUES ('executor','ssh',?) ON CONFLICT(id) DO UPDATE SET config=excluded.config`, string(config)); err != nil {
			t.Fatal(err)
		}
	}
	return service, bind, routes
}
