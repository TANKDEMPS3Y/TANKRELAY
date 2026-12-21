package service

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"github.com/armanlife/arman-vpn-client/core/internal/securefile"
)

// RunRelayLogin hosts only the existing browser sign-in and account transfer
// APIs. It never runs the VPN engine, routing, network watcher, WARP, updater,
// TUN, or desktop system-proxy integration. The caller owns a fresh data dir.
func (d *Daemon) RunRelayLogin() error {
	defer close(d.finished)
	d.RequireLocalToken()
	d.Off()
	token, err := newLocalToken()
	if err != nil {
		return err
	}
	d.localToken = token
	d.dashboard = newDashboardServer(d)
	d.dashboard.loginOnly = true
	if err := d.dashboard.start("127.0.0.1:0"); err != nil {
		return err
	}
	defer func() {
		// Refuse new handlers before Close cancels existing request contexts.
		// Close alone does not wait for handlers to stop using the account ZIP.
		d.dashboard.mu.Lock()
		d.dashboard.loginClosing = true
		d.dashboard.mu.Unlock()
		d.dashboard.close()
		d.dashboard.loginRequests.Wait()
		d.signins.close()
		d.signInProxy.close()
	}()
	if err := securefile.WritePrivate(d.paths.LocalToken, []byte(token)); err != nil {
		return fmt.Errorf("writing login API token: %w", err)
	}
	addressFile := filepath.Join(d.paths.Dir, "login-api.address")
	if err := securefile.WritePrivate(addressFile, []byte(d.dashboard.listener.Addr().String())); err != nil {
		return fmt.Errorf("publishing login API address: %w", err)
	}
	defer os.Remove(addressFile)
	<-d.stop
	return nil
}

// ShutdownRelayLogin stops only the restricted login server and drains its
// handlers/workers. Unlike ordinary Shutdown it never touches the VPN/WARP
// lifecycle. The process owner waits before deleting its private data store.
func (d *Daemon) ShutdownRelayLogin() {
	d.stopOnce.Do(func() { close(d.stop) })
	<-d.finished
}

func (s *dashboardServer) loginHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", s.handleStatus)
	mux.HandleFunc("GET /api/accounts", s.handleAccounts)
	mux.HandleFunc("DELETE /api/accounts/{id}", s.handleAccountRemove)
	mux.HandleFunc("POST /api/signin/browser", s.handleSignInBrowser)
	mux.HandleFunc("POST /api/signin/browser/proxy", s.handleSignInProxyOpen)
	mux.HandleFunc("DELETE /api/signin/browser/proxy", s.handleSignInProxyClose)
	mux.HandleFunc("GET /api/signin/{id}", s.handleSignInGet)
	mux.HandleFunc("DELETE /api/signin/{id}", s.handleSignInCancel)
	mux.HandleFunc("POST /api/account-bridge/transfer", s.handleAccountBridge)
	mux.HandleFunc("POST /api/app/exit", s.handleAppExit)
	guarded := s.guard(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		if s.loginClosing {
			s.mu.Unlock()
			http.Error(w, "login server is stopping", http.StatusServiceUnavailable)
			return
		}
		s.loginRequests.Add(1)
		s.mu.Unlock()
		defer s.loginRequests.Done()
		guarded.ServeHTTP(w, r)
	})
}
