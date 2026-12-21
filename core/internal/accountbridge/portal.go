package accountbridge

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	DefaultSessionTimeout = 15 * time.Minute
	importTimeout         = 2 * time.Minute
	transferTimeout       = importTimeout + time.Minute
)

type TransferResult struct {
	Email   string
	Added   int
	Updated int
}

type ImportError struct {
	Code    string
	Message string
}

func (e *ImportError) Error() string { return e.Message }

type Importer func(context.Context, []byte) (TransferResult, error)

type PortalOptions struct {
	PublicIP string
	Port     int
	Timeout  time.Duration
	Import   Importer
	Output   io.Writer
}

type challengeBody struct {
	SessionID string `json:"session_id"`
	Challenge string `json:"challenge"`
}

type responseBody struct {
	SessionID string `json:"session_id"`
	Challenge string `json:"challenge"`
	Status    string `json:"status"`
	Code      string `json:"code,omitempty"`
	Email     string `json:"email,omitempty"`
	Added     int    `json:"added,omitempty"`
	Updated   int    `json:"updated,omitempty"`
	Message   string `json:"message,omitempty"`
	Proof     string `json:"proof"`
}

type portalOutcome struct {
	result TransferResult
	err    error
}

type portalSession struct {
	mu        sync.Mutex
	active    sync.WaitGroup
	closing   bool
	ctx       context.Context
	id        string
	secret    []byte
	challenge []byte
	expiresAt time.Time
	state     string
	importer  Importer
	done      chan portalOutcome
	finished  bool
}

func RunPortal(ctx context.Context, opts PortalOptions) (TransferResult, error) {
	return runPortal(ctx, opts, net.Listen)
}

func runPortal(ctx context.Context, opts PortalOptions, listen func(string, string) (net.Listener, error)) (TransferResult, error) {
	if err := ctx.Err(); err != nil {
		return TransferResult{}, err
	}
	if strings.TrimSpace(opts.PublicIP) == "" || opts.Import == nil {
		return TransferResult{}, errors.New("public IP and account importer are required")
	}
	if opts.Port == 0 {
		opts.Port = 8080
	}
	if opts.Timeout <= 0 || opts.Timeout > DefaultSessionTimeout {
		opts.Timeout = DefaultSessionTimeout
	}
	if opts.Output == nil {
		opts.Output = io.Discard
	}
	id, err := newSessionID()
	if err != nil {
		return TransferResult{}, err
	}
	secret, err := newSessionSecret()
	if err != nil {
		return TransferResult{}, err
	}
	challenge, err := randomBytes(32)
	if err != nil {
		clearBytes(secret)
		return TransferResult{}, err
	}
	defer clearBytes(secret)
	defer clearBytes(challenge)

	listener, err := listen("tcp", net.JoinHostPort("", fmt.Sprint(opts.Port)))
	if err != nil {
		return TransferResult{}, fmt.Errorf("starting the temporary upload listener on TCP %d: %w", opts.Port, err)
	}
	defer listener.Close()

	sessionCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	session := &portalSession{
		ctx:       sessionCtx,
		id:        id,
		secret:    secret,
		challenge: challenge,
		expiresAt: time.Now().Add(opts.Timeout),
		state:     "waiting",
		importer:  opts.Import,
		done:      make(chan portalOutcome, 1),
	}
	server := &http.Server{
		Handler:           session,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       45 * time.Second,
		WriteTimeout:      transferTimeout,
		IdleTimeout:       10 * time.Second,
		MaxHeaderBytes:    8 << 10,
		BaseContext:       func(net.Listener) context.Context { return sessionCtx },
	}
	serveDone := make(chan error, 1)
	var shutdownOnce sync.Once
	closePortal := func() {
		shutdownOnce.Do(func() {
			session.stopAccepting()
			cancel()
			shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = server.Shutdown(shutdownCtx)
			shutdownCancel()
			_ = server.Close()
			<-serveDone
			// Close interrupts slow bodies; context cancellation interrupts the
			// importer. Never erase the session keys while a handler uses them.
			session.active.Wait()
		})
	}
	defer closePortal()
	go func() {
		serveDone <- server.Serve(listener)
		close(serveDone)
	}()

	uploadURL := fmt.Sprintf("http://%s/upload/%s", net.JoinHostPort(opts.PublicIP, fmt.Sprint(opts.Port)), id)
	fmt.Fprintln(opts.Output, "========================================")
	fmt.Fprintln(opts.Output, "              TANK RELAY")
	fmt.Fprintln(opts.Output, "========================================")
	fmt.Fprintln(opts.Output)
	fmt.Fprintln(opts.Output, "ADD FIREFOX ACCOUNT")
	fmt.Fprintln(opts.Output)
	fmt.Fprintln(opts.Output, "Temporary encrypted upload portal started.")
	fmt.Fprintln(opts.Output)
	fmt.Fprintln(opts.Output, "Server Address:")
	fmt.Fprintln(opts.Output, uploadURL)
	fmt.Fprintln(opts.Output)
	fmt.Fprintln(opts.Output, "Session Password:")
	fmt.Fprintln(opts.Output, formatSessionPassword(secret))
	fmt.Fprintln(opts.Output)
	fmt.Fprintln(opts.Output, "Status: WAITING FOR WINDOWS CLIENT")
	fmt.Fprintln(opts.Output, "Keep this terminal open. Inbound TCP/8080 must reach this VPS; configure the provider firewall or NAT forwarding if needed. No firewall rules are changed by TANK Relay.")
	fmt.Fprintln(opts.Output)
	fmt.Fprintln(opts.Output, "Waiting for account transfer...")

	var outcome portalOutcome
	select {
	case outcome = <-session.done:
	case err := <-serveDone:
		if !errors.Is(err, http.ErrServerClosed) {
			return TransferResult{}, fmt.Errorf("temporary upload portal stopped: %w", err)
		}
		return TransferResult{}, errors.New("temporary upload portal closed before an account was imported")
	case <-sessionCtx.Done():
		session.mu.Lock()
		session.closing = true
		importing := session.state == "importing" || session.state == "complete"
		session.mu.Unlock()
		if importing {
			// Stop listening at the session deadline even if an importer needs
			// extra time to unwind. Drain handlers before erasing session data.
			closePortal()
			outcome = <-session.done
		} else if errors.Is(sessionCtx.Err(), context.DeadlineExceeded) {
			return TransferResult{}, errors.New("account transfer session expired")
		} else {
			return TransferResult{}, sessionCtx.Err()
		}
	}

	closePortal()
	if outcome.err != nil {
		fmt.Fprintln(opts.Output)
		fmt.Fprintln(opts.Output, "ACCOUNT TRANSFER FAILED")
		fmt.Fprintln(opts.Output, outcome.err)
		return TransferResult{}, outcome.err
	}
	fmt.Fprintln(opts.Output)
	fmt.Fprintln(opts.Output, "========================================")
	fmt.Fprintln(opts.Output, "              TANK RELAY")
	fmt.Fprintln(opts.Output, "========================================")
	fmt.Fprintln(opts.Output)
	fmt.Fprintln(opts.Output, "ACCOUNT SUCCESSFULLY ADDED")
	fmt.Fprintln(opts.Output)
	fmt.Fprintf(opts.Output, "Account: %s\n", outcome.result.Email)
	fmt.Fprintln(opts.Output, "Authentication: SUCCESS (verified by Firefox token refresh and Guardian)")
	fmt.Fprintln(opts.Output, "Transfer: SUCCESS (application-encrypted HTTP transfer)")
	fmt.Fprintln(opts.Output, "Core Import: SUCCESS (native Arman account store)")
	fmt.Fprintln(opts.Output, "Encrypted Storage: SUCCESS (server secret.key preserved)")
	fmt.Fprintln(opts.Output, "HTTP Upload Portal: CLOSED")
	fmt.Fprintf(opts.Output, "Listening Port: %d CLOSED\n", opts.Port)
	fmt.Fprintln(opts.Output, "Existing SOCKS5 Proxies: UNCHANGED")
	fmt.Fprintln(opts.Output)
	fmt.Fprintln(opts.Output, "Account registration completed.")
	fmt.Fprintln(opts.Output, "Ready.")
	return outcome.result, nil
}

func (s *portalSession) stopAccepting() {
	s.mu.Lock()
	s.closing = true
	s.mu.Unlock()
}

func (s *portalSession) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	s.mu.Lock()
	if s.closing || s.ctx.Err() != nil {
		s.mu.Unlock()
		http.Error(w, "transfer session closed", http.StatusGone)
		return
	}
	s.active.Add(1)
	s.mu.Unlock()
	defer s.active.Done()
	challengePath := "/upload/" + s.id + "/challenge"
	uploadPath := "/upload/" + s.id
	switch {
	case r.Method == http.MethodGet && r.URL.Path == challengePath:
		s.handleChallenge(w)
	case r.Method == http.MethodPost && r.URL.Path == uploadPath:
		s.handleUpload(w, r)
	default:
		http.Error(w, "not found", http.StatusNotFound)
	}
}

func (s *portalSession) handleChallenge(w http.ResponseWriter) {
	s.mu.Lock()
	state, challenge, expires := s.state, challengeString(s.challenge), s.expiresAt
	s.mu.Unlock()
	if time.Now().After(expires) {
		http.Error(w, "transfer session expired", http.StatusGone)
		return
	}
	if state != "waiting" {
		http.Error(w, "transfer session is no longer waiting", http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(challengeBody{SessionID: s.id, Challenge: challenge})
}

func (s *portalSession) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.ContentLength > maxArchiveSize+64 {
		http.Error(w, "encrypted account backup is too large", http.StatusRequestEntityTooLarge)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxArchiveSize+64)
	envelope, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, "encrypted account backup is too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "could not read encrypted account backup", http.StatusBadRequest)
		}
		return
	}
	defer clearBytes(envelope)
	challenge := r.Header.Get("X-TankRelay-Challenge")
	proof := r.Header.Get("X-TankRelay-Proof")
	expectedChallenge := challengeString(s.challenge)
	if len(challenge) != len(expectedChallenge) || subtle.ConstantTimeCompare([]byte(challenge), []byte(expectedChallenge)) != 1 || !verifyProof(s.secret, s.id, expectedChallenge, envelope, proof) {
		http.Error(w, "invalid transfer session password or upload proof", http.StatusUnauthorized)
		return
	}
	s.mu.Lock()
	if s.closing || s.ctx.Err() != nil || !time.Now().Before(s.expiresAt) {
		s.mu.Unlock()
		http.Error(w, "transfer session expired", http.StatusGone)
		return
	}
	if s.state != "waiting" {
		s.mu.Unlock()
		http.Error(w, "this transfer session already received an upload", http.StatusConflict)
		return
	}
	s.state = "importing"
	s.mu.Unlock()

	archive, decryptErr := decryptArchive(s.secret, s.id, envelope)
	var result TransferResult
	var importErr error
	if decryptErr != nil {
		importErr = decryptErr
	} else {
		defer clearBytes(archive)
		importCtx, cancel := context.WithTimeout(s.ctx, importTimeout)
		stopCancel := context.AfterFunc(r.Context(), cancel)
		result, importErr = s.importer(importCtx, archive)
		stopCancel()
		cancel()
	}
	ack := responseBody{SessionID: s.id, Challenge: expectedChallenge, Status: "success", Email: result.Email, Added: result.Added, Updated: result.Updated}
	if importErr != nil {
		ack.Status = "failed"
		ack.Code = "import_failed"
		ack.Message = importErr.Error()
		var typed *ImportError
		if errors.As(importErr, &typed) {
			if typed.Code != "" {
				ack.Code = typed.Code
			}
			if typed.Message != "" {
				ack.Message = typed.Message
			}
		}
	} else if strings.TrimSpace(result.Email) == "" {
		importErr = errors.New("Core import returned no account email")
		ack.Status, ack.Code, ack.Message = "failed", "import_failed", importErr.Error()
	}
	mac, err := ackProof(s.secret, s.id, expectedChallenge, ack)
	if err != nil {
		importErr = err
		ack.Status, ack.Code, ack.Message, ack.Proof = "failed", "import_failed", err.Error(), ""
	} else {
		ack.Proof = base64.RawURLEncoding.EncodeToString(mac)
		clearBytes(mac)
	}

	s.mu.Lock()
	s.state = "complete"
	if !s.finished {
		s.finished = true
		s.done <- portalOutcome{result: result, err: importErr}
	}
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(ack)
}
