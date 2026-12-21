package accountbridge

import (
	"bytes"
	"context"
	"crypto/hmac"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var sessionIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

type ClientOptions struct {
	URL      string
	Password string
	Archive  []byte
	Client   *http.Client
}

type TransferError struct {
	Code    string
	Message string
}

func (e *TransferError) Error() string { return e.Message }

func Transfer(ctx context.Context, opts ClientOptions) (TransferResult, error) {
	uploadURL, sessionID, err := parseUploadURL(opts.URL)
	if err != nil {
		return TransferResult{}, err
	}
	secret, err := parseSessionPassword(opts.Password)
	if err != nil {
		return TransferResult{}, &TransferError{Code: "invalid_session_password", Message: "Invalid session password."}
	}
	defer clearBytes(secret)
	if len(opts.Archive) == 0 || len(opts.Archive) > maxArchiveSize {
		return TransferResult{}, &TransferError{Code: "backup_failed", Message: "The Arman account backup is empty or too large."}
	}
	client := opts.Client
	if client == nil {
		client = &http.Client{
			Timeout: transferTimeout,
			Transport: &http.Transport{
				Proxy:                 nil,
				DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
				ForceAttemptHTTP2:     false,
				MaxIdleConns:          2,
				IdleConnTimeout:       10 * time.Second,
				TLSHandshakeTimeout:   5 * time.Second,
				ResponseHeaderTimeout: importTimeout + 45*time.Second,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
		defer client.CloseIdleConnections()
	}
	challengeURL := *uploadURL
	challengeURL.Path += "/challenge"
	challengeCtx, cancelChallenge := context.WithTimeout(ctx, 15*time.Second)
	defer cancelChallenge()
	get, err := http.NewRequestWithContext(challengeCtx, http.MethodGet, challengeURL.String(), nil)
	if err != nil {
		return TransferResult{}, &TransferError{Code: "server_unavailable", Message: "Could not create a request to the upload portal."}
	}
	response, err := client.Do(get)
	if err != nil {
		return TransferResult{}, &TransferError{Code: "server_unavailable", Message: fmt.Sprintf("The upload portal is unavailable: %v", err)}
	}
	challengeData, readErr := io.ReadAll(io.LimitReader(response.Body, 4097))
	_ = response.Body.Close()
	cancelChallenge()
	if readErr != nil || len(challengeData) > 4096 {
		return TransferResult{}, &TransferError{Code: "server_unavailable", Message: "Could not read the upload portal challenge."}
	}
	if response.StatusCode != http.StatusOK {
		return TransferResult{}, statusTransferError(response.StatusCode)
	}
	var challenge challengeBody
	if err := json.Unmarshal(challengeData, &challenge); err != nil || challenge.SessionID != sessionID || len(challenge.Challenge) < 32 {
		return TransferResult{}, &TransferError{Code: "invalid_session", Message: "The upload address returned an invalid session challenge."}
	}

	envelope, err := encryptArchive(secret, sessionID, opts.Archive)
	if err != nil {
		return TransferResult{}, &TransferError{Code: "backup_failed", Message: err.Error()}
	}
	defer clearBytes(envelope)
	proof, err := uploadProof(secret, sessionID, challenge.Challenge, envelope)
	if err != nil {
		return TransferResult{}, &TransferError{Code: "upload_failed", Message: "Could not authenticate the encrypted upload."}
	}
	upload, err := http.NewRequestWithContext(ctx, http.MethodPost, uploadURL.String(), bytes.NewReader(envelope))
	if err != nil {
		return TransferResult{}, &TransferError{Code: "upload_failed", Message: "Could not prepare the encrypted upload."}
	}
	upload.Header.Set("Content-Type", "application/octet-stream")
	upload.Header.Set("X-TankRelay-Challenge", challenge.Challenge)
	upload.Header.Set("X-TankRelay-Proof", base64.RawURLEncoding.EncodeToString(proof))
	clearBytes(proof)
	response, err = client.Do(upload)
	if err != nil {
		return TransferResult{}, &TransferError{Code: "upload_failed", Message: fmt.Sprintf("Encrypted account upload failed: %v", err)}
	}
	responseData, readErr := io.ReadAll(io.LimitReader(response.Body, 8193))
	_ = response.Body.Close()
	if readErr != nil || len(responseData) > 8192 {
		return TransferResult{}, &TransferError{Code: "upload_failed", Message: "Could not read the server import result."}
	}
	if response.StatusCode != http.StatusOK {
		return TransferResult{}, statusTransferError(response.StatusCode)
	}
	var ack responseBody
	if err := json.Unmarshal(responseData, &ack); err != nil || ack.SessionID != sessionID || ack.Challenge != challenge.Challenge {
		return TransferResult{}, &TransferError{Code: "upload_failed", Message: "The server returned an invalid import acknowledgement."}
	}
	mac, err := ackProof(secret, sessionID, challenge.Challenge, ack)
	if err != nil {
		return TransferResult{}, err
	}
	supplied, decodeErr := base64.RawURLEncoding.DecodeString(ack.Proof)
	valid := decodeErr == nil && hmac.Equal(mac, supplied)
	clearBytes(mac)
	clearBytes(supplied)
	if !valid {
		return TransferResult{}, &TransferError{Code: "upload_failed", Message: "The server import acknowledgement could not be authenticated."}
	}
	if ack.Status != "success" {
		code := ack.Code
		if code == "" {
			code = "import_failed"
		}
		message := ack.Message
		if message == "" {
			message = "The server rejected the account import."
		}
		return TransferResult{}, &TransferError{Code: code, Message: message}
	}
	return TransferResult{Email: ack.Email, Added: ack.Added, Updated: ack.Updated}, nil
}

func parseUploadURL(value string) (*url.URL, string, error) {
	u, err := url.Parse(strings.TrimSpace(value))
	if err != nil || u == nil || u.Scheme != "http" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, "", &TransferError{Code: "invalid_server_address", Message: "Enter the complete HTTP upload address shown by tankrelay accounts add."}
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 || parts[0] != "upload" || !sessionIDPattern.MatchString(parts[1]) || u.Path != "/upload/"+parts[1] {
		return nil, "", &TransferError{Code: "invalid_server_address", Message: "The upload address must end in /upload/ followed by the session ID."}
	}
	if u.Port() != "" {
		if _, err := net.LookupPort("tcp", u.Port()); err != nil {
			return nil, "", &TransferError{Code: "invalid_server_address", Message: "The upload address has an invalid TCP port."}
		}
	}
	return u, parts[1], nil
}

func statusTransferError(status int) error {
	switch status {
	case http.StatusUnauthorized:
		return &TransferError{Code: "invalid_session_password", Message: "Invalid session password."}
	case http.StatusGone:
		return &TransferError{Code: "expired_session", Message: "The upload session expired. Run tankrelay accounts add again."}
	case http.StatusConflict:
		return &TransferError{Code: "duplicate_upload", Message: "This upload session has already received an account transfer."}
	case http.StatusRequestEntityTooLarge:
		return &TransferError{Code: "backup_too_large", Message: "The encrypted account backup is too large."}
	default:
		return &TransferError{Code: "upload_failed", Message: fmt.Sprintf("The upload portal returned HTTP %d.", status)}
	}
}
