package core

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	kit "github.com/dwi-mahardika05/go-paw-kit/plugin"
	"github.com/dwi-mahardika05/go-pawcore/constants"
	model "github.com/dwi-mahardika05/go-pawcore/model/plugin"
)

// RuntimeConfig tells the runtime where plugins live and what they may know.
type RuntimeConfig struct {
	PluginDir    string        // <dir>/<name>/<version>/ holds an unpacked plugin; <dir>/_data/<name> is its private data folder
	RunDir       string        // unix sockets. Keep the path short: the OS limits a socket path to about 100 bytes
	DatabaseURL  string        // handed to plugins as DATABASE_URL (see the note in the docs about per-plugin DB users)
	StartTimeout time.Duration // how long a plugin gets to answer /healthz after it starts
}

// Identity is who is calling, as the plugin gets to know it. The plugin never sees the JWT:
// core has already verified it and the plugin trusts these headers because only core can reach
// its socket (and it checks the internal token on top).
type Identity struct {
	UserID, Email, ClientIP, RequestID string
	Roles, Permissions                 []string
}

// Runtime starts every enabled plugin as a child process, keeps it alive and forwards requests
// to it over a unix socket.
type Runtime struct {
	cfg   RuntimeConfig
	mu    sync.RWMutex
	procs map[string]*proc
}

func NewRuntime(cfg RuntimeConfig) *Runtime {
	if cfg.StartTimeout <= 0 {
		cfg.StartTimeout = 15 * time.Second
	}
	// Absolute paths, always: the plugin runs with its own data folder as working directory, so a
	// relative PLUGIN_DIR (the default is ./data/plugins) would make its binary "not found".
	if abs, err := filepath.Abs(cfg.PluginDir); err == nil {
		cfg.PluginDir = abs
	}
	if abs, err := filepath.Abs(cfg.RunDir); err == nil {
		cfg.RunDir = abs
	}
	return &Runtime{cfg: cfg, procs: map[string]*proc{}}
}

type proc struct {
	manifest model.Manifest
	sock     string
	token    string
	proxy    *httputil.ReverseProxy
	client   *http.Client
	cancel   context.CancelFunc
	done     chan struct{}
	ready    atomic.Bool
	exited   atomic.Bool // the process ended at least once (checked while starting)

	dmu     sync.Mutex
	tail    []string // the last lines the plugin printed
	lastErr error    // how the process last ended
}

// note remembers a line of the plugin's output, for the error shown when it fails to start.
func (p *proc) note(line string) {
	p.dmu.Lock()
	defer p.dmu.Unlock()
	if p.tail = append(p.tail, line); len(p.tail) > 8 {
		p.tail = p.tail[1:]
	}
}

// why describes what went wrong, in words an administrator can act on.
func (p *proc) why() string {
	p.dmu.Lock()
	defer p.dmu.Unlock()
	var parts []string
	if p.lastErr != nil {
		parts = append(parts, "exit: "+p.lastErr.Error())
	}
	if len(p.tail) > 0 {
		parts = append(parts, "output: "+strings.Join(p.tail, " | "))
	}
	return strings.Join(parts, "; ")
}

type fwdKey struct{}

type fwd struct {
	rest string
	id   Identity
}

// Start launches the plugin (replacing a running copy) and returns once it answers /healthz.
// When it does not become healthy in time it is stopped again and the error says so.
func (rt *Runtime) Start(m model.Manifest) error {
	rt.Stop(context.Background(), m.Name)

	versionDir := filepath.Join(rt.cfg.PluginDir, m.Name, m.Version)
	bin := binaryPath(versionDir)
	if _, err := os.Stat(bin); err != nil {
		return fmt.Errorf("binary not found for this platform: %w", err)
	}
	dataDir := filepath.Join(rt.cfg.PluginDir, "_data", m.Name)
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(rt.cfg.RunDir, 0o700); err != nil {
		return err
	}

	token, err := randomHex(32)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &proc{
		manifest: m,
		sock:     filepath.Join(rt.cfg.RunDir, m.Name+".sock"),
		token:    token,
		cancel:   cancel,
		done:     make(chan struct{}),
	}
	p.proxy, p.client = newProxy(p)

	rt.mu.Lock()
	rt.procs[m.Name] = p
	rt.mu.Unlock()

	go p.supervise(ctx, bin, dataDir, rt.cfg.DatabaseURL)

	deadline := time.After(rt.cfg.StartTimeout)
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for !p.ready.Load() {
		select {
		case <-deadline:
			why := p.why()
			rt.Stop(context.Background(), m.Name)
			return fmt.Errorf("plugin did not answer GET /healthz within %s (%s)", rt.cfg.StartTimeout, orNothing(why))
		case <-tick.C:
			if p.exited.Load() { // no point waiting: it already died
				why := p.why()
				rt.Stop(context.Background(), m.Name)
				return fmt.Errorf("plugin stopped right after starting (%s)", orNothing(why))
			}
		}
	}
	slog.Info("plugin started", "plugin", m.Name, "version", m.Version)
	return nil
}

// Stop asks the plugin to exit (SIGTERM, then SIGKILL after a grace period) and waits for it.
func (rt *Runtime) Stop(ctx context.Context, name string) {
	rt.mu.Lock()
	p := rt.procs[name]
	delete(rt.procs, name)
	rt.mu.Unlock()
	if p == nil {
		return
	}
	p.cancel()
	select {
	case <-p.done:
	case <-ctx.Done():
	}
	_ = os.Remove(p.sock)
	slog.Info("plugin stopped", "plugin", name)
}

// StopAll stops every plugin in parallel; used on shutdown.
func (rt *Runtime) StopAll(ctx context.Context) {
	rt.mu.RLock()
	names := make([]string, 0, len(rt.procs))
	for n := range rt.procs {
		names = append(names, n)
	}
	rt.mu.RUnlock()
	var wg sync.WaitGroup
	for _, n := range names {
		wg.Add(1)
		go func() { defer wg.Done(); rt.Stop(ctx, n) }()
	}
	wg.Wait()
}

func (rt *Runtime) get(name string) *proc {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	return rt.procs[name]
}

// Running reports whether the plugin is up and healthy.
func (rt *Runtime) Running(name string) bool {
	p := rt.get(name)
	return p != nil && p.ready.Load()
}

// Ready lists the manifests of every healthy plugin, sorted by name.
func (rt *Runtime) Ready() []model.Manifest {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	out := make([]model.Manifest, 0, len(rt.procs))
	for _, p := range rt.procs {
		if p.ready.Load() {
			out = append(out, p.manifest)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Forward sends the request to the plugin with rest as its path. It writes the response itself
// and returns nil; an error means nothing was written yet.
func (rt *Runtime) Forward(w http.ResponseWriter, r *http.Request, name, rest string, id Identity) error {
	p := rt.get(name)
	if p == nil {
		return constants.ErrNotFound
	}
	if !p.ready.Load() {
		return constants.ErrUnavailable
	}
	ctx := context.WithValue(r.Context(), fwdKey{}, fwd{rest: rest, id: id})
	p.proxy.ServeHTTP(w, r.WithContext(ctx))
	return nil
}

// supervise runs the plugin and restarts it with a growing pause (1s .. 30s) when it exits,
// until ctx is cancelled.
func (p *proc) supervise(ctx context.Context, bin, dataDir, dbURL string) {
	defer close(p.done)
	backoff := time.Second
	for {
		started := time.Now()
		err := p.runOnce(ctx, bin, dataDir, dbURL)
		p.ready.Store(false)
		p.dmu.Lock()
		p.lastErr = err
		p.dmu.Unlock()
		p.exited.Store(true)
		if ctx.Err() != nil {
			return
		}
		slog.Error("plugin exited, restarting", "plugin", p.manifest.Name, "err", err, "in", backoff)
		if time.Since(started) > time.Minute {
			backoff = time.Second // it was healthy for a while: this is a new failure, not a crash loop
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func (p *proc) runOnce(ctx context.Context, bin, dataDir, dbURL string) error {
	_ = os.Remove(p.sock)
	cmd := exec.CommandContext(ctx, bin)
	cmd.Dir = dataDir
	// A clean environment on purpose: the plugin must not inherit JWT_SECRET, OAuth secrets or
	// the Redis password of the core process.
	cmd.Env = []string{
		"PATH=/usr/local/bin:/usr/bin:/bin",
		kit.EnvName + "=" + p.manifest.Name,
		kit.EnvVersion + "=" + p.manifest.Version,
		kit.EnvSocket + "=" + p.sock,
		kit.EnvToken + "=" + p.token,
		kit.EnvData + "=" + dataDir,
		kit.EnvDatabaseURL + "=" + dbURL,
	}
	cmd.Stdout = &lineWriter{plugin: p.manifest.Name, level: slog.LevelInfo, sink: p.note}
	cmd.Stderr = &lineWriter{plugin: p.manifest.Name, level: slog.LevelWarn, sink: p.note}
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 8 * time.Second // then SIGKILL
	if err := cmd.Start(); err != nil {
		return err
	}
	rctx, stop := context.WithCancel(ctx)
	defer stop()
	go p.waitHealthy(rctx)
	return cmd.Wait()
}

// waitHealthy polls /healthz until it answers 200, then marks the plugin ready.
func (p *proc) waitHealthy(ctx context.Context) {
	for ctx.Err() == nil {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://plugin"+kit.HealthPath, nil)
		req.Header.Set(kit.HeaderToken, p.token)
		if resp, err := p.client.Do(req); err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				p.ready.Store(true)
				return
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func newProxy(p *proc) (*httputil.ReverseProxy, *http.Client) {
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", p.sock)
		},
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     90 * time.Second,
	}
	rp := &httputil.ReverseProxy{
		Transport: tr,
		Rewrite: func(pr *httputil.ProxyRequest) {
			f, _ := pr.In.Context().Value(fwdKey{}).(fwd)
			out := pr.Out
			out.URL.Scheme, out.URL.Host = "http", "plugin"
			out.URL.Path, out.URL.RawPath = "/"+strings.TrimPrefix(f.rest, "/"), ""
			out.Host = "plugin"

			h := out.Header
			for k := range h { // never trust identity headers that came from the browser
				if strings.HasPrefix(strings.ToLower(k), "x-pawcore-") {
					h.Del(k)
				}
			}
			h.Del("Authorization") // the plugin gets an identity, not the user's token
			h.Del("Cookie")
			h.Set(kit.HeaderToken, p.token)
			h.Set(kit.HeaderUserID, f.id.UserID)
			h.Set(kit.HeaderEmail, f.id.Email)
			h.Set(kit.HeaderRoles, strings.Join(f.id.Roles, ","))
			h.Set(kit.HeaderPermissions, strings.Join(f.id.Permissions, ","))
			h.Set(kit.HeaderClientIP, f.id.ClientIP)
			h.Set(kit.HeaderRequestID, f.id.RequestID)
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			slog.Error("plugin request failed", "plugin", p.manifest.Name, "path", r.URL.Path, "err", err)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadGateway)
			_ = json.NewEncoder(w).Encode(map[string]string{"code": "plugin_unreachable", "message": "plugin is not responding"})
		},
	}
	return rp, &http.Client{Transport: tr, Timeout: 2 * time.Second}
}

func orNothing(s string) string {
	if s == "" {
		return "it printed nothing"
	}
	return s
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// lineWriter turns what the plugin prints into one log line per line of output, tagged with the
// plugin's name, so `docker logs` of the core shows every plugin.
type lineWriter struct {
	plugin string
	level  slog.Level
	sink   func(line string) // gets every non-empty line as printed (optional)
	mu     sync.Mutex
	buf    []byte
}

func (w *lineWriter) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, b...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		w.emit(w.buf[:i])
		w.buf = w.buf[i+1:]
	}
	if len(w.buf) > 64<<10 { // a plugin that never prints a newline must not grow this forever
		w.emit(w.buf)
		w.buf = nil
	}
	return len(b), nil
}

// emit logs one line. A line from kit's logger is JSON ({"time","level","msg",...}): it is logged
// again with the same level, message and attributes, so a plugin's error shows up as an error in
// the core's log instead of a JSON string inside a message. Anything else (a panic trace, output
// of the standard log package) is logged as is at the writer's level.
func (w *lineWriter) emit(line []byte) {
	s := strings.TrimRight(string(line), "\r")
	if s == "" {
		return
	}
	if w.sink != nil {
		w.sink(s)
	}
	if strings.HasPrefix(s, "{") {
		var m map[string]any
		if json.Unmarshal([]byte(s), &m) == nil {
			if msg, ok := m[slog.MessageKey].(string); ok {
				lvl := slog.LevelInfo
				if l, ok := m[slog.LevelKey].(string); ok {
					_ = lvl.UnmarshalText([]byte(l))
				}
				args := []any{"plugin", w.plugin}
				for k, v := range m {
					if k != slog.MessageKey && k != slog.LevelKey && k != slog.TimeKey && k != "service" {
						args = append(args, k, v)
					}
				}
				slog.Log(context.Background(), lvl, msg, args...)
				return
			}
		}
	}
	slog.Log(context.Background(), w.level, s, "plugin", w.plugin)
}
