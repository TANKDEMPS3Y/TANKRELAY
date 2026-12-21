package service

import (
	"bytes"
	"errors"
	"net/http"
	"strings"

	"github.com/armanlife/arman-vpn-client/core/internal/accountbridge"
)

type accountBridgeRequest struct {
	AccountID     string `json:"account_id"`
	ServerAddress string `json:"server_address"`
	SessionSecret string `json:"session_password"`
}

func (s *dashboardServer) handleAccountBridge(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var in accountBridgeRequest
	if !readJSON(w, r, &in) {
		return
	}
	in.AccountID = strings.TrimSpace(in.AccountID)
	in.ServerAddress = strings.TrimSpace(in.ServerAddress)
	if in.AccountID == "" || in.ServerAddress == "" || strings.TrimSpace(in.SessionSecret) == "" {
		writeError(w, http.StatusBadRequest, "account ID, server address, and session password are required")
		return
	}
	var archive bytes.Buffer
	defer func() { clear(archive.Bytes()) }()
	if err := s.d.writeAccountBackup(&archive, in.AccountID); err != nil {
		writeError(w, http.StatusBadRequest, "making the account backup: "+err.Error())
		return
	}
	result, err := accountbridge.Transfer(r.Context(), accountbridge.ClientOptions{
		URL:      in.ServerAddress,
		Password: in.SessionSecret,
		Archive:  archive.Bytes(),
	})
	if err != nil {
		var transferErr *accountbridge.TransferError
		if errors.As(err, &transferErr) {
			writeJSON(w, http.StatusBadGateway, map[string]string{
				"error":      transferErr.Error(),
				"error_code": transferErr.Code,
			})
			return
		}
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"email":   result.Email,
		"added":   result.Added,
		"updated": result.Updated,
	})
}
