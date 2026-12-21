package accountbridge

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type controlRequest struct {
	Action string `json:"action"`
}

type controlResponse struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

type ReloadControl struct {
	path     string
	listener net.Listener
	identity os.FileInfo
	stop     chan struct{}
	wg       sync.WaitGroup
	reload   func(context.Context) error
}

func ManagerControlPath(dataDir string) string {
	return filepath.Join(dataDir, "account-manager.sock")
}

func ListenReloadControl(path string, reload func(context.Context) error) (*ReloadControl, error) {
	if reload == nil {
		return nil, errors.New("account reload callback is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, fmt.Errorf("account manager control path is not a socket: %s", path)
		}
		conn, dialErr := net.DialTimeout("unix", path, 150*time.Millisecond)
		if dialErr == nil {
			_ = conn.Close()
			return nil, errors.New("account manager control socket is already active")
		}
		if err := os.Remove(path); err != nil {
			return nil, fmt.Errorf("removing stale account manager socket: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, fmt.Errorf("starting account manager control socket: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = listener.Close()
		_ = os.Remove(path)
		return nil, err
	}
	identity, err := os.Lstat(path)
	if err != nil {
		_ = listener.Close()
		_ = os.Remove(path)
		return nil, err
	}
	control := &ReloadControl{path: path, listener: listener, identity: identity, stop: make(chan struct{}), reload: reload}
	control.wg.Add(1)
	go control.serve()
	return control, nil
}

func (s *ReloadControl) serve() {
	defer s.wg.Done()
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			select {
			case <-s.stop:
				return
			default:
			}
			if temporary, ok := err.(interface{ Temporary() bool }); ok && temporary.Temporary() {
				continue
			}
			return
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.handle(conn)
		}()
	}
}

func (s *ReloadControl) handle(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	line, err := bufio.NewReader(io.LimitReader(conn, 4097)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return
	}
	var request controlRequest
	if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &request); err != nil {
		_ = json.NewEncoder(conn).Encode(controlResponse{Error: "invalid control request"})
		return
	}
	response := controlResponse{OK: true}
	switch request.Action {
	case "ping":
	case "reload-accounts":
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := s.reload(ctx); err != nil {
			response.OK, response.Error = false, err.Error()
		}
	default:
		response.OK, response.Error = false, "unknown control action"
	}
	_ = json.NewEncoder(conn).Encode(response)
}

func (s *ReloadControl) Close() error {
	close(s.stop)
	err := s.listener.Close()
	s.wg.Wait()
	if info, statErr := os.Lstat(s.path); statErr == nil && os.SameFile(info, s.identity) {
		_ = os.Remove(s.path)
	}
	return err
}

func managerControlRequest(ctx context.Context, path, action string) error {
	conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "unix", path)
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline := time.Now().Add(5 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetDeadline(deadline)
	if err := json.NewEncoder(conn).Encode(controlRequest{Action: action}); err != nil {
		return err
	}
	var response controlResponse
	if err := json.NewDecoder(io.LimitReader(conn, 4097)).Decode(&response); err != nil {
		return err
	}
	if !response.OK {
		if response.Error == "" {
			response.Error = "account manager rejected the control request"
		}
		return errors.New(response.Error)
	}
	return nil
}

func PingManager(ctx context.Context, path string) error {
	return managerControlRequest(ctx, path, "ping")
}

func ReloadManagerAccounts(ctx context.Context, path string) error {
	return managerControlRequest(ctx, path, "reload-accounts")
}
