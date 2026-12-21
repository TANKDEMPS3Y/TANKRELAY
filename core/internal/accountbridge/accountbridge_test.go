package accountbridge

import (
	"bytes"
	"context"
	"crypto/hmac"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testSessionID = "00112233445566778899aabbccddeeff"

func testPortalSession(t *testing.T, importer Importer) (*portalSession, []byte) {
	t.Helper()
	secret, err := newSessionSecret()
	if err != nil {
		t.Fatal(err)
	}
	challenge, err := randomBytes(32)
	if err != nil {
		t.Fatal(err)
	}
	session := &portalSession{
		ctx:       context.Background(),
		id:        testSessionID,
		secret:    secret,
		challenge: challenge,
		expiresAt: time.Now().Add(time.Minute),
		state:     "waiting",
		importer:  importer,
		done:      make(chan portalOutcome, 1),
	}
	t.Cleanup(func() {
		clearBytes(secret)
		clearBytes(challenge)
	})
	return session, secret
}

func TestSessionPasswordAndHKDFKeySeparation(t *testing.T) {
	secret, err := newSessionSecret()
	if err != nil {
		t.Fatal(err)
	}
	password := formatSessionPassword(secret)
	parsed, err := parseSessionPassword(strings.ToLower(strings.ReplaceAll(password, "-", " ")))
	if err != nil || !bytes.Equal(parsed, secret) {
		t.Fatalf("parsed session password mismatch: err=%v", err)
	}
	clearBytes(parsed)
	clearBytes(secret)
	if _, err := parseSessionPassword("not-a-session-password"); err == nil {
		t.Fatal("malformed session password was accepted")
	}

	aesKey, err := deriveKey([]byte("same session secret"), testSessionID, "aes-256-gcm")
	if err != nil {
		t.Fatal(err)
	}
	authKey, err := deriveKey([]byte("same session secret"), testSessionID, "upload-authentication")
	if err != nil {
		t.Fatal(err)
	}
	defer clearBytes(aesKey)
	defer clearBytes(authKey)
	if len(aesKey) != 32 || len(authKey) != 32 || bytes.Equal(aesKey, authKey) {
		t.Fatal("HKDF did not produce separate 256-bit encryption and authentication keys")
	}
}

func TestEncryptArchiveAuthenticatesSessionAndPayload(t *testing.T) {
	secret, err := newSessionSecret()
	if err != nil {
		t.Fatal(err)
	}
	defer clearBytes(secret)
	archive := []byte("synthetic native Arman account ZIP")
	envelope, err := encryptArchive(secret, testSessionID, archive)
	if err != nil {
		t.Fatal(err)
	}
	defer clearBytes(envelope)
	opened, err := decryptArchive(secret, testSessionID, envelope)
	if err != nil || !bytes.Equal(opened, archive) {
		t.Fatalf("decrypt = %q, %v", opened, err)
	}
	clearBytes(opened)

	tampered := append([]byte(nil), envelope...)
	tampered[len(tampered)-1] ^= 0x80
	if _, err := decryptArchive(secret, testSessionID, tampered); err == nil {
		t.Fatal("modified ciphertext passed AES-GCM authentication")
	}
	if _, err := decryptArchive(secret, "ffeeddccbbaa99887766554433221100", envelope); err == nil {
		t.Fatal("ciphertext authenticated under a different session ID")
	}
	if len(envelope) > 0 {
		if _, err := decryptArchive(secret, testSessionID, envelope[:len(envelope)-1]); err == nil {
			t.Fatal("truncated ciphertext was accepted")
		}
	}
}

func TestTransferRoundTripAndRejectsReplay(t *testing.T) {
	archive := []byte("synthetic native Arman account ZIP")
	var importCount atomic.Int32
	session, secret := testPortalSession(t, func(_ context.Context, got []byte) (TransferResult, error) {
		importCount.Add(1)
		if !bytes.Equal(got, archive) {
			return TransferResult{}, errors.New("wrong archive")
		}
		return TransferResult{Email: "test@example.com", Added: 1}, nil
	})
	server := httptest.NewServer(session)
	defer server.Close()
	password := formatSessionPassword(secret)
	result, err := Transfer(context.Background(), ClientOptions{
		URL:      server.URL + "/upload/" + testSessionID,
		Password: password,
		Archive:  archive,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Email != "test@example.com" || result.Added != 1 || importCount.Load() != 1 {
		t.Fatalf("transfer result = %+v, importer calls = %d", result, importCount.Load())
	}
	if _, err := Transfer(context.Background(), ClientOptions{
		URL:      server.URL + "/upload/" + testSessionID,
		Password: password,
		Archive:  archive,
	}); err == nil {
		t.Fatal("a completed transfer session was replayed")
	} else {
		var transferErr *TransferError
		if !errors.As(err, &transferErr) || transferErr.Code != "duplicate_upload" {
			t.Fatalf("replay error = %v", err)
		}
	}
	if importCount.Load() != 1 {
		t.Fatalf("replay invoked importer %d times", importCount.Load())
	}
}

func TestTransferRejectsWrongPasswordWithoutConsumingSession(t *testing.T) {
	var imports atomic.Int32
	session, secret := testPortalSession(t, func(context.Context, []byte) (TransferResult, error) {
		imports.Add(1)
		return TransferResult{Email: "fixture@example.invalid", Added: 1}, nil
	})
	server := httptest.NewServer(session)
	defer server.Close()
	options := ClientOptions{
		URL: server.URL + "/upload/" + testSessionID, Archive: []byte("synthetic ZIP"),
		Password: formatSessionPassword(bytes.Repeat([]byte{0x42}, 32)),
	}
	_, err := Transfer(t.Context(), options)
	var typed *TransferError
	if !errors.As(err, &typed) || typed.Code != "invalid_session_password" || imports.Load() != 0 {
		t.Fatalf("wrong-password transfer = %v, importer calls = %d", err, imports.Load())
	}
	options.Password = formatSessionPassword(secret)
	if _, err := Transfer(t.Context(), options); err != nil || imports.Load() != 1 {
		t.Fatalf("valid transfer after rejection = %v, importer calls = %d", err, imports.Load())
	}
}

func TestTransferWaitsForImportAndRejectsConcurrentDuplicate(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var imports atomic.Int32
	session, secret := testPortalSession(t, func(context.Context, []byte) (TransferResult, error) {
		imports.Add(1)
		close(started)
		<-release
		return TransferResult{Email: "fixture@example.invalid", Added: 1}, nil
	})
	server := httptest.NewServer(session)
	defer server.Close()
	// Release the importer before closing the test server, even on a failed assertion.
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	options := ClientOptions{
		URL: server.URL + "/upload/" + testSessionID, Archive: []byte("synthetic ZIP"),
		Password: formatSessionPassword(secret),
	}
	done := make(chan error, 1)
	go func() {
		_, err := Transfer(t.Context(), options)
		done <- err
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("synthetic importer did not start")
	}
	select {
	case err := <-done:
		t.Fatalf("transfer returned before server import completed: %v", err)
	default:
	}
	_, err := Transfer(t.Context(), options)
	var typed *TransferError
	if !errors.As(err, &typed) || typed.Code != "duplicate_upload" || imports.Load() != 1 {
		t.Fatalf("concurrent duplicate = %v, importer calls = %d", err, imports.Load())
	}
	close(release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("original transfer after completed import = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("original transfer did not receive its acknowledgement")
	}
}

func TestTransferRejectsUnauthenticatedAcknowledgement(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			_ = json.NewEncoder(w).Encode(challengeBody{SessionID: testSessionID, Challenge: strings.Repeat("a", 43)})
			return
		}
		_ = json.NewEncoder(w).Encode(responseBody{
			SessionID: testSessionID, Challenge: strings.Repeat("a", 43), Status: "success",
			Email: "untrusted@example.invalid", Added: 1, Proof: base64.RawURLEncoding.EncodeToString(make([]byte, 32)),
		})
	}))
	defer server.Close()
	_, err := Transfer(t.Context(), ClientOptions{
		URL: server.URL + "/upload/" + testSessionID, Archive: []byte("synthetic ZIP"),
		Password: formatSessionPassword(bytes.Repeat([]byte{0x42}, 32)),
	})
	var typed *TransferError
	if !errors.As(err, &typed) || typed.Code != "upload_failed" || !strings.Contains(typed.Message, "authenticated") {
		t.Fatalf("unauthenticated acknowledgement = %v", err)
	}
}

func TestTransferRejectsInvalidAddressPasswordAndArchiveSize(t *testing.T) {
	for _, tc := range []struct {
		name    string
		options ClientOptions
	}{
		{name: "https not accepted", options: ClientOptions{URL: "https://127.0.0.1/upload/" + testSessionID}},
		{name: "missing session ID", options: ClientOptions{URL: "http://127.0.0.1/upload/not-a-session"}},
		{name: "bad password", options: ClientOptions{URL: "http://127.0.0.1/upload/" + testSessionID, Password: "bad", Archive: []byte("zip")}},
		{name: "oversized archive", options: ClientOptions{URL: "http://127.0.0.1/upload/" + testSessionID, Password: formatSessionPassword(bytes.Repeat([]byte{1}, 32)), Archive: make([]byte, maxArchiveSize+1)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Transfer(context.Background(), tc.options); err == nil {
				t.Fatal("invalid transfer input was accepted")
			}
		})
	}
}

func TestPortalRejectsInvalidProofExpiredAndOversizedRequest(t *testing.T) {
	session, _ := testPortalSession(t, func(context.Context, []byte) (TransferResult, error) {
		t.Fatal("unauthenticated upload reached importer")
		return TransferResult{}, nil
	})
	challenge := challengeString(session.challenge)

	malformed := httptest.NewRecorder()
	badRequest := httptest.NewRequest(http.MethodPost, "/upload/"+testSessionID, strings.NewReader("not an envelope"))
	badRequest.Header.Set("X-TankRelay-Challenge", challenge)
	badRequest.Header.Set("X-TankRelay-Proof", base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x11}, 32)))
	session.ServeHTTP(malformed, badRequest)
	if malformed.Code != http.StatusUnauthorized {
		t.Fatalf("malformed proof status = %d, want %d", malformed.Code, http.StatusUnauthorized)
	}

	over := httptest.NewRecorder()
	overRequest := httptest.NewRequest(http.MethodPost, "/upload/"+testSessionID, nil)
	overRequest.ContentLength = maxArchiveSize + 65
	session.ServeHTTP(over, overRequest)
	if over.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized upload status = %d, want %d", over.Code, http.StatusRequestEntityTooLarge)
	}
	chunked := httptest.NewRecorder()
	chunkedRequest := httptest.NewRequest(http.MethodPost, "/upload/"+testSessionID, bytes.NewReader(make([]byte, maxArchiveSize+65)))
	chunkedRequest.ContentLength = -1
	session.ServeHTTP(chunked, chunkedRequest)
	if chunked.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized chunked upload status = %d", chunked.Code)
	}

	expired, _ := testPortalSession(t, func(context.Context, []byte) (TransferResult, error) {
		t.Fatal("expired session reached importer")
		return TransferResult{}, nil
	})
	expired.expiresAt = time.Now().Add(-time.Second)
	response := httptest.NewRecorder()
	expired.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/upload/"+testSessionID+"/challenge", nil))
	if response.Code != http.StatusGone {
		t.Fatalf("expired challenge status = %d, want %d", response.Code, http.StatusGone)
	}

}

func TestPortalAuthenticatesFailureAcknowledgementForBadCiphertext(t *testing.T) {
	var importCount atomic.Int32
	session, secret := testPortalSession(t, func(context.Context, []byte) (TransferResult, error) {
		importCount.Add(1)
		return TransferResult{Email: "unexpected@example.com"}, nil
	})
	envelope, err := encryptArchive(secret, testSessionID, []byte("synthetic ZIP"))
	if err != nil {
		t.Fatal(err)
	}
	envelope[len(envelope)-1] ^= 0x01
	challenge := challengeString(session.challenge)
	proof, err := uploadProof(secret, testSessionID, challenge, envelope)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/upload/"+testSessionID, bytes.NewReader(envelope))
	request.Header.Set("X-TankRelay-Challenge", challenge)
	request.Header.Set("X-TankRelay-Proof", base64.RawURLEncoding.EncodeToString(proof))
	response := httptest.NewRecorder()
	session.ServeHTTP(response, request)
	clearBytes(envelope)
	clearBytes(proof)
	if response.Code != http.StatusOK {
		t.Fatalf("failure acknowledgement status = %d", response.Code)
	}
	var ack responseBody
	if err := json.Unmarshal(response.Body.Bytes(), &ack); err != nil {
		t.Fatal(err)
	}
	if ack.Status != "failed" || ack.Code != "import_failed" || importCount.Load() != 0 {
		t.Fatalf("bad ciphertext acknowledgement = %+v, importer calls = %d", ack, importCount.Load())
	}
	supplied, err := base64.RawURLEncoding.DecodeString(ack.Proof)
	if err != nil {
		t.Fatal(err)
	}
	want, err := ackProof(secret, testSessionID, challenge, ack)
	if err != nil || !hmac.Equal(want, supplied) {
		t.Fatalf("failure acknowledgement proof invalid: %v", err)
	}
}

func TestReloadControlSocket(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the manager control socket uses Unix domain sockets")
	}
	path := t.TempDir() + "/account-manager.sock"
	var reloads atomic.Int32
	control, err := ListenReloadControl(path, func(context.Context) error {
		reloads.Add(1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := PingManager(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	if err := ReloadManagerAccounts(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	if reloads.Load() != 1 {
		t.Fatalf("reload callback calls = %d, want 1", reloads.Load())
	}
	if err := control.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("control socket remains after close: %v", err)
	}
}
