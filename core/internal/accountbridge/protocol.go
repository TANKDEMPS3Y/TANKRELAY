package accountbridge

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"

	"golang.org/x/crypto/hkdf"
)

const (
	protocolVersion = "tank-relay-account-transfer-v1"
	maxArchiveSize  = 16 << 20
	envelopeMagic   = "TRX1"
)

var transferBase32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func randomBytes(size int) ([]byte, error) {
	value := make([]byte, size)
	if _, err := io.ReadFull(rand.Reader, value); err != nil {
		return nil, err
	}
	return value, nil
}

func newSessionID() (string, error) {
	value, err := randomBytes(16)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

func newSessionSecret() ([]byte, error) { return randomBytes(32) }

func formatSessionPassword(secret []byte) string {
	encoded := transferBase32.EncodeToString(secret)
	parts := make([]string, 0, (len(encoded)+3)/4)
	for len(encoded) > 4 {
		parts = append(parts, encoded[:4])
		encoded = encoded[4:]
	}
	if encoded != "" {
		parts = append(parts, encoded)
	}
	return strings.Join(parts, "-")
}

func parseSessionPassword(value string) ([]byte, error) {
	value = strings.ToUpper(strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, value))
	secret, err := transferBase32.DecodeString(value)
	if err != nil || len(secret) != 32 {
		return nil, errors.New("invalid session password")
	}
	return secret, nil
}

func deriveKey(secret []byte, sessionID, purpose string) ([]byte, error) {
	info := protocolVersion + "/" + purpose + "/" + sessionID
	key := make([]byte, 32)
	if _, err := io.ReadFull(hkdf.New(sha256.New, secret, []byte(sessionID), []byte(info)), key); err != nil {
		return nil, err
	}
	return key, nil
}

func associatedData(sessionID string) []byte {
	return []byte(protocolVersion + "/payload/" + sessionID)
}

func encryptArchive(secret []byte, sessionID string, archive []byte) ([]byte, error) {
	if len(archive) == 0 || len(archive) > maxArchiveSize {
		return nil, fmt.Errorf("account backup must be between 1 byte and %d bytes", maxArchiveSize)
	}
	key, err := deriveKey(secret, sessionID, "aes-256-gcm")
	if err != nil {
		return nil, err
	}
	defer clearBytes(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce, err := randomBytes(gcm.NonceSize())
	if err != nil {
		return nil, err
	}
	ciphertext := gcm.Seal(nil, nonce, archive, associatedData(sessionID))
	envelope := make([]byte, 0, len(envelopeMagic)+len(nonce)+len(ciphertext))
	envelope = append(envelope, envelopeMagic...)
	envelope = append(envelope, nonce...)
	envelope = append(envelope, ciphertext...)
	clearBytes(nonce)
	clearBytes(ciphertext)
	return envelope, nil
}

func decryptArchive(secret []byte, sessionID string, envelope []byte) ([]byte, error) {
	if len(envelope) < len(envelopeMagic)+12+16 || len(envelope) > maxArchiveSize+len(envelopeMagic)+12+16 {
		return nil, errors.New("invalid encrypted account transfer size")
	}
	if string(envelope[:len(envelopeMagic)]) != envelopeMagic {
		return nil, errors.New("unsupported account transfer format")
	}
	key, err := deriveKey(secret, sessionID, "aes-256-gcm")
	if err != nil {
		return nil, err
	}
	defer clearBytes(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	start := len(envelopeMagic)
	end := start + gcm.NonceSize()
	if len(envelope) < end+gcm.Overhead() {
		return nil, errors.New("truncated encrypted account transfer")
	}
	archive, err := gcm.Open(nil, envelope[start:end], envelope[end:], associatedData(sessionID))
	if err != nil {
		return nil, errors.New("encrypted account transfer authentication failed")
	}
	if len(archive) == 0 || len(archive) > maxArchiveSize {
		clearBytes(archive)
		return nil, errors.New("account backup exceeds the supported size")
	}
	return archive, nil
}

func uploadProof(secret []byte, sessionID, challenge string, envelope []byte) ([]byte, error) {
	key, err := deriveKey(secret, sessionID, "upload-authentication")
	if err != nil {
		return nil, err
	}
	defer clearBytes(key)
	digest := sha256.Sum256(envelope)
	message := protocolVersion + "/upload-proof\n" + sessionID + "\n" + challenge + "\n" + hex.EncodeToString(digest[:])
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(message))
	return mac.Sum(nil), nil
}

func ackProof(secret []byte, sessionID, challenge string, ack responseBody) ([]byte, error) {
	key, err := deriveKey(secret, sessionID, "upload-authentication")
	if err != nil {
		return nil, err
	}
	defer clearBytes(key)
	message := strings.Join([]string{
		protocolVersion + "/server-ack",
		sessionID,
		challenge,
		ack.Status,
		ack.Code,
		ack.Email,
		fmt.Sprint(ack.Added),
		fmt.Sprint(ack.Updated),
		ack.Message,
	}, "\n")
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(message))
	return mac.Sum(nil), nil
}

func challengeString(value []byte) string { return base64.RawURLEncoding.EncodeToString(value) }

func verifyProof(secret []byte, sessionID, challenge string, envelope []byte, supplied string) bool {
	actual, err := uploadProof(secret, sessionID, challenge, envelope)
	if err != nil {
		return false
	}
	want, err := base64.RawURLEncoding.DecodeString(supplied)
	return err == nil && hmac.Equal(actual, want)
}

func clearBytes(value []byte) {
	for i := range value {
		value[i] = 0
	}
}
