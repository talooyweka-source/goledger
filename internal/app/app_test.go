package app

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/talooyweka-source/goledger/internal/models"
	"github.com/talooyweka-source/goledger/pkg/database"
)

// setTestEnv points run at an isolated database and the given port. Tests call
// run directly, so the developer's .env file is never loaded.
func setTestEnv(t *testing.T, port string) {
	t.Helper()

	t.Setenv("JWT_SECRET", "test-secret")
	t.Setenv("SERVER_PORT", port)
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "goledger.db"))
	t.Setenv("GIN_MODE", "release")
}

func TestRunRequiresJWTSecret(t *testing.T) {
	setTestEnv(t, "0")
	t.Setenv("JWT_SECRET", "")

	err := run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "JWT_SECRET") {
		t.Fatalf("expected a JWT_SECRET error, got %v", err)
	}
}

// TestRunReturnsBindError pins the failure mode where a busy port used to be
// logged and then ignored, leaving a process alive with no listener.
func TestRunReturnsBindError(t *testing.T) {
	occupied, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("occupy a port: %v", err)
	}
	defer occupied.Close()

	port := occupied.Addr().(*net.TCPAddr).Port
	setTestEnv(t, strconv.Itoa(port))

	err = run(context.Background())
	if err == nil {
		t.Fatal("expected startup to fail while the port is in use")
	}
	if !strings.Contains(err.Error(), "listen on") {
		t.Fatalf("expected a listen error, got %v", err)
	}

	// Startup aborted after connecting, so the connection must be released.
	if database.DB != nil {
		t.Fatal("expected the database connection to be released after a failed startup")
	}
}

// TestRunServesHealthAndShutsDownCleanly boots the real app, calls /health over
// TCP, then cancels the context the way SIGTERM does.
func TestRunServesHealthAndShutsDownCleanly(t *testing.T) {
	// Reserve a port and release it so run can bind it.
	probe, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("reserve a port: %v", err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	if err := probe.Close(); err != nil {
		t.Fatalf("release the reserved port: %v", err)
	}

	setTestEnv(t, strconv.Itoa(port))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- run(ctx)
	}()

	client := &http.Client{Timeout: 500 * time.Millisecond}
	url := fmt.Sprintf("http://127.0.0.1:%d/health", port)
	deadline := time.Now().Add(10 * time.Second)

	for {
		resp, reqErr := client.Get(url)
		if reqErr == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				break
			}
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatalf("server did not become healthy on %s: %v", url, reqErr)
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Verify that application startup created every required model table.
	expectedTables := []interface{}{
		&models.User{},
		&models.Business{},
		&models.BusinessMembership{},
		&models.Account{},
		&models.Transaction{},
		&models.Entry{},
	}

	for _, model := range expectedTables {
		if !database.DB.Migrator().HasTable(model) {
			t.Errorf("expected migration to create table for %T", model)
		}
	}

	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("expected a clean shutdown, got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("run did not return after cancellation")
	}

	if database.DB != nil {
		t.Fatal("expected the database connection to be closed on shutdown")
	}
}
func TestTrustedProxiesFromEnv(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    []string
		wantErr bool
	}{
		{
			name:  "empty configuration",
			value: "",
			want:  nil,
		},
		{
			name:  "whitespace configuration",
			value: "   ",
			want:  nil,
		},
		{
			name:  "single proxy IP",
			value: "127.0.0.1",
			want:  []string{"127.0.0.1"},
		},
		{
			name:  "multiple proxies with whitespace",
			value: "127.0.0.1, 10.0.0.0/8",
			want:  []string{"127.0.0.1", "10.0.0.0/8"},
		},
		{
			name:    "trailing comma",
			value:   "127.0.0.1,",
			wantErr: true,
		},
		{
			name:    "empty middle entry",
			value:   "127.0.0.1,,10.0.0.1",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("TRUSTED_PROXIES", tt.value)

			got, err := trustedProxiesFromEnv()

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(got) != len(tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, got)
			}

			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Fatalf("expected %v, got %v", tt.want, got)
				}
			}
		})
	}
}
