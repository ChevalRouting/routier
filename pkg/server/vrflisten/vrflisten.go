package vrflisten

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/rs/zerolog/log"
)

const watchInterval = 5 * time.Second

const shutdownTimeout = 5 * time.Second

type ControlFunc func(network, address string, conn syscall.RawConn) error

type ListenFunc func(ctx context.Context, listener config.WebVRFListener) (net.Listener, error)

type Manager struct {
	handler   http.Handler
	tlsConfig *tls.Config
	listen    ListenFunc
	mu        sync.Mutex
	desired   map[string]config.WebVRFListener
	running   map[string]*endpoint
	failures  map[string]string
}

type endpoint struct {
	server *http.Server
	allow  *allowList
}

type allowList struct {
	mu       sync.RWMutex
	prefixes []netip.Prefix
}

type filteredListener struct {
	net.Listener
	allow *allowList
	key   string
}

type watchState struct {
	path     string
	modified time.Time
}

func DeviceControl(device string) ControlFunc {
	return func(_, _ string, conn syscall.RawConn) error { return bindToDevice(device, conn) }
}

type sourceControl struct {
	device  string
	sources []netip.Addr
}

func SourceControl(device string, sources []netip.Addr) ControlFunc {
	return sourceControl{device: device, sources: sources}.control
}

func (s sourceControl) control(network, _ string, conn syscall.RawConn) error {
	if err := bindToDevice(s.device, conn); err != nil {
		return err
	}

	source, ok := Source(network, s.sources)
	if !ok {
		return nil
	}

	return bindAddress(source, conn)
}

func Source(network string, sources []netip.Addr) (netip.Addr, bool) {
	for _, source := range sources {
		if (network == "tcp4" && source.Is4()) || (network == "tcp6" && source.Is6() && !source.Is4In6()) {
			return source, true
		}
	}

	return netip.Addr{}, false
}

func Listen(ctx context.Context, listener config.WebVRFListener) (net.Listener, error) {
	lc := net.ListenConfig{Control: DeviceControl(listener.VRF)}
	return lc.Listen(ctx, "tcp", Address(listener))
}

func Address(listener config.WebVRFListener) string {
	return net.JoinHostPort(listener.Address, strconv.Itoa(listener.Port))
}

func Key(listener config.WebVRFListener) string {
	return listener.VRF + "|" + Address(listener)
}

func NewManager(handler http.Handler, tlsConfig *tls.Config, listen ListenFunc) *Manager {
	if listen == nil {
		listen = Listen
	}

	return &Manager{
		handler:   handler,
		tlsConfig: tlsConfig,
		listen:    listen,
		desired:   map[string]config.WebVRFListener{},
		running:   map[string]*endpoint{},
		failures:  map[string]string{},
	}
}

func (m *Manager) Watch(ctx context.Context, applied, fallback string) {
	ticker := time.NewTicker(watchInterval)
	defer ticker.Stop()
	defer m.Close()
	state := watchState{}
	for {
		state = m.poll(ctx, state, applied, fallback)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (m *Manager) poll(ctx context.Context, state watchState, applied, fallback string) watchState {
	path := applied
	info, err := os.Stat(path)
	if err != nil {
		path = fallback
		info, err = os.Stat(path)
	}

	if err == nil && (path != state.path || !info.ModTime().Equal(state.modified)) {
		state = watchState{path: path, modified: info.ModTime()}
		listeners, lerr := LoadListeners(path)
		if lerr != nil {
			log.Warn().Err(lerr).Str("config", path).Msg("read web vrf listeners; keeping the current ones")
			return state
		}

		m.Apply(ctx, listeners)
		return state
	}

	m.Reconcile(ctx)
	return state
}

func LoadListeners(path string) ([]config.WebVRFListener, error) {
	cfg, err := config.Load(path)
	if err != nil {
		return nil, err
	}

	if cfg.Web == nil {
		return nil, nil
	}

	return cfg.Web.VRFListeners, nil
}

func (m *Manager) Apply(ctx context.Context, listeners []config.WebVRFListener) {
	desired := map[string]config.WebVRFListener{}
	for _, listener := range listeners {
		desired[Key(listener)] = listener
	}

	m.mu.Lock()
	m.desired = desired
	m.mu.Unlock()
	m.Reconcile(ctx)
}

func (m *Manager) Reconcile(ctx context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, running := range m.running {
		if _, ok := m.desired[key]; !ok {
			log.Info().Str("listener", key).Msg("close web vrf listener")
			delete(m.running, key)
			go shutdown(running.server)
		}
	}

	for key := range m.failures {
		if _, ok := m.desired[key]; !ok {
			delete(m.failures, key)
		}
	}

	for key, listener := range m.desired {
		if running, ok := m.running[key]; ok {
			running.allow.set(listener.Allow)
			continue
		}

		m.open(ctx, key, listener)
	}
}

func (m *Manager) open(ctx context.Context, key string, listener config.WebVRFListener) {
	ln, err := m.listen(ctx, listener)
	if err != nil {
		message := err.Error()
		if m.failures[key] != message {
			log.Error().Err(err).Str("vrf", listener.VRF).Str("addr", Address(listener)).Msg("web vrf listener cannot bind; retrying, the main listener is unaffected")
		}

		m.failures[key] = message
		return
	}

	delete(m.failures, key)
	allow := &allowList{}
	allow.set(listener.Allow)
	server := &http.Server{Handler: m.handler, TLSConfig: m.tlsConfig, ReadHeaderTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute}
	m.running[key] = &endpoint{server: server, allow: allow}
	log.Info().Str("vrf", listener.VRF).Str("addr", Address(listener)).Bool("tls", m.tlsConfig != nil).Msg("starting web vrf listener")
	go m.serve(key, server, filteredListener{Listener: ln, allow: allow, key: key})
}

func (m *Manager) serve(key string, server *http.Server, ln net.Listener) {
	var err error
	if server.TLSConfig != nil {
		err = server.ServeTLS(ln, "", "")
	} else {
		err = server.Serve(ln)
	}

	if errors.Is(err, http.ErrServerClosed) {
		return
	}

	log.Error().Err(err).Str("listener", key).Msg("web vrf listener stopped; reopening")
	m.mu.Lock()
	defer m.mu.Unlock()
	if running, ok := m.running[key]; ok && running.server == server {
		delete(m.running, key)
		m.failures[key] = err.Error()
	}
}

func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, running := range m.running {
		delete(m.running, key)
		_ = running.server.Close()
	}
}

func (m *Manager) Running() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	keys := make([]string, 0, len(m.running))
	for key := range m.running {
		keys = append(keys, key)
	}

	return keys
}

func shutdown(server *http.Server) {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		_ = server.Close()
	}
}

func (a *allowList) set(sources []string) {
	prefixes := make([]netip.Prefix, 0, len(sources))
	for _, source := range sources {
		if prefix, err := netip.ParsePrefix(source); err == nil {
			prefixes = append(prefixes, prefix.Masked())
		}
	}

	a.mu.Lock()
	a.prefixes = prefixes
	a.mu.Unlock()
}

func (a *allowList) permits(remote net.Addr) bool {
	tcp, ok := remote.(*net.TCPAddr)
	if !ok {
		return false
	}

	address := tcp.AddrPort().Addr().Unmap()
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, prefix := range a.prefixes {
		if prefix.Contains(address) {
			return true
		}
	}

	return false
}

func (l filteredListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}

		if l.allow.permits(conn.RemoteAddr()) {
			return conn, nil
		}

		log.Debug().Str("listener", l.key).Str("remote", conn.RemoteAddr().String()).Msg("refused web vrf connection from an unlisted source")
		_ = conn.Close()
	}
}
