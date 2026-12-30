package core

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	model "github.com/dwi-mahardika05/go-pawcore/model/plugin"
)

// echoPlugin is the smallest program that speaks the plugin protocol: listen on the unix socket
// from the environment, require the internal token, answer /healthz, echo what it received.
const echoPlugin = `package main

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
)

func main() {
	token := os.Getenv("PAWCORE_INTERNAL_TOKEN")
	ln, err := net.Listen("unix", os.Getenv("PAWCORE_PLUGIN_SOCKET"))
	if err != nil {
		panic(err)
	}
	println("echo plugin listening")
	http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Pawcore-Token") != token {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/healthz":
			w.Write([]byte("ok"))
		case "/crash":
			os.Exit(3)
		default:
			json.NewEncoder(w).Encode(map[string]string{
				"path": r.URL.Path, "query": r.URL.RawQuery,
				"user": r.Header.Get("X-Pawcore-User-Id"), "perms": r.Header.Get("X-Pawcore-Permissions"),
				"auth": r.Header.Get("Authorization"), "cookie": r.Header.Get("Cookie"),
				"env_jwt": os.Getenv("JWT_SECRET"),
			})
		}
	}))
}
`

// buildEcho compiles echoPlugin into <dir>/echo/1.0.0/bin/<os>-<arch>/plugin.
func buildEcho(t *testing.T, dir string) {
	t.Helper()
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not in PATH")
	}
	src := t.TempDir()
	must(t, os.WriteFile(filepath.Join(src, "main.go"), []byte(echoPlugin), 0o644))
	must(t, os.WriteFile(filepath.Join(src, "go.mod"), []byte("module echo\n\ngo 1.22\n"), 0o644))
	out := binaryPath(filepath.Join(dir, "echo", "1.0.0"))
	must(t, os.MkdirAll(filepath.Dir(out), 0o755))
	cmd := exec.Command(goBin, "build", "-o", out, ".")
	cmd.Dir = src
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+runtime.GOOS, "GOARCH="+runtime.GOARCH)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build echo plugin: %v\n%s", err, b)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeForwardsWithIdentityAndRestartsAfterCrash(t *testing.T) {
	dir := t.TempDir()
	buildEcho(t, dir)
	t.Setenv("JWT_SECRET", "must-not-leak-into-plugins")

	rt := NewRuntime(RuntimeConfig{PluginDir: dir, RunDir: shortTempDir(t), StartTimeout: 10 * time.Second})
	t.Cleanup(func() { rt.StopAll(context.Background()) })
	must(t, rt.Start(model.Manifest{Name: "echo", Version: "1.0.0"}))
	if !rt.Running("echo") {
		t.Fatal("plugin should be running after Start")
	}

	// A tiny gateway in front of Forward, like the real handler.
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := rt.Forward(w, r, "echo", r.URL.Path[len("/p/echo/"):], Identity{UserID: "u1", Permissions: []string{"echo:read", "echo:write"}})
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
		}
	}))
	defer gw.Close()

	get := func(path string, hdr map[string]string) (*http.Response, map[string]string) {
		req, _ := http.NewRequest("GET", gw.URL+path, nil)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		must(t, err)
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		m := map[string]string{}
		_ = json.Unmarshal(body, &m)
		return resp, m
	}

	// Identity comes from core, never from the browser; token, cookie and JWT must not reach the plugin.
	_, got := get("/p/echo/files/list?x=1", map[string]string{
		"X-Pawcore-User-Id": "attacker", "Authorization": "Bearer secret-jwt", "Cookie": "a=b",
	})
	switch {
	case got["path"] != "/files/list", got["query"] != "x=1":
		t.Errorf("path/query not forwarded: %v", got)
	case got["user"] != "u1" || got["perms"] != "echo:read,echo:write":
		t.Errorf("identity wrong (spoofed header must be replaced): %v", got)
	case got["auth"] != "" || got["cookie"] != "":
		t.Errorf("Authorization/Cookie must be stripped: %v", got)
	case got["env_jwt"] != "":
		t.Errorf("plugin inherited core's environment: %v", got)
	}

	// Crash: the supervisor restarts the plugin (first backoff is 1s).
	get("/p/echo/crash", nil)
	deadline := time.Now().Add(8 * time.Second)
	for rt.Running("echo") && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	for !rt.Running("echo") {
		if time.Now().After(deadline) {
			t.Fatal("plugin was not restarted after a crash")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if _, got = get("/p/echo/again", nil); got["path"] != "/again" {
		t.Errorf("restarted plugin does not answer: %v", got)
	}

	rt.Stop(context.Background(), "echo")
	if rt.Running("echo") {
		t.Error("plugin still running after Stop")
	}
	if err := rt.Forward(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil), "echo", "", Identity{}); err == nil {
		t.Error("Forward to a stopped plugin must fail")
	}
}

// shortTempDir: unix socket paths are limited to ~100 bytes and t.TempDir() can be longer.
func shortTempDir(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("", "pc")
	must(t, err)
	t.Cleanup(func() { os.RemoveAll(d) })
	return d
}

func TestLineWriterRelogsKitJSON(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(old)

	w := &lineWriter{plugin: "notes", level: slog.LevelWarn}
	_, _ = w.Write([]byte(`{"time":"2026-01-01T00:00:00Z","level":"ERROR","msg":"db down","service":"plugin:notes","request_id":"r1"}` + "\n"))
	_, _ = w.Write([]byte("panic: boom\n"))
	out := buf.String()
	for _, want := range []string{"level=ERROR", `msg="db down"`, "plugin=notes", "request_id=r1", "level=WARN", `msg="panic: boom"`} {
		if !strings.Contains(out, want) {
			t.Errorf("log output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "service=") {
		t.Errorf("the plugin's own service attribute should be dropped:\n%s", out)
	}
}

// The default PLUGIN_DIR is "./data/plugins" (relative). The plugin runs with its data folder as
// working directory, so a relative binary path would be resolved from there and not be found.
func TestRuntimeWithRelativePluginDir(t *testing.T) {
	base := t.TempDir()
	buildEcho(t, filepath.Join(base, "plugins"))
	t.Chdir(base)

	rt := NewRuntime(RuntimeConfig{PluginDir: "plugins", RunDir: shortTempDir(t), StartTimeout: 5 * time.Second})
	t.Cleanup(func() { rt.StopAll(context.Background()) })
	if err := rt.Start(model.Manifest{Name: "echo", Version: "1.0.0"}); err != nil {
		t.Fatalf("start with a relative plugin dir: %v", err)
	}
}

func TestStartErrorSaysWhyWhenTheBinaryCannotRun(t *testing.T) {
	dir := t.TempDir()
	bin := binaryPath(filepath.Join(dir, "broken", "1.0.0"))
	must(t, os.MkdirAll(filepath.Dir(bin), 0o755))
	must(t, os.WriteFile(bin, []byte("this is not an executable"), 0o755))

	rt := NewRuntime(RuntimeConfig{PluginDir: dir, RunDir: shortTempDir(t), StartTimeout: 10 * time.Second})
	began := time.Now()
	err := rt.Start(model.Manifest{Name: "broken", Version: "1.0.0"})
	if err == nil || !strings.Contains(err.Error(), "exit:") {
		t.Fatalf("want an error that says how the process ended, got %v", err)
	}
	if time.Since(began) > 3*time.Second {
		t.Errorf("a process that already died must fail fast, took %s", time.Since(began))
	}
	t.Log(err)
}
