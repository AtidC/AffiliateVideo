package server

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultFirebaseCertsURL = "https://www.googleapis.com/robot/v1/metadata/x509/securetoken@system.gserviceaccount.com"
	firebaseClockSkewSec    = int64(30)
	firebaseMinRefreshGap   = time.Minute
	firebaseDefaultCertTTL  = time.Hour
)

// AuthClaims holds the verified identity extracted from an ID token.
type AuthClaims struct {
	UID   string
	Email string
}

// TokenVerifier validates client bearer tokens and extracts identity claims.
type TokenVerifier interface {
	Verify(ctx context.Context, idToken string) (AuthClaims, error)
}

// FirebaseVerifier verifies Firebase Auth RS256 ID tokens using Google's
// public x509 certificates with zero third-party dependencies.
type FirebaseVerifier struct {
	projectID string
	certsURL  string
	client    *http.Client
	now       func() time.Time

	mu        sync.RWMutex
	certs     map[string]*rsa.PublicKey
	fetchedAt time.Time
	expiresAt time.Time
}

func NewFirebaseVerifier(projectID string) *FirebaseVerifier {
	return newFirebaseVerifierWithSource(
		projectID,
		defaultFirebaseCertsURL,
		&http.Client{Timeout: 10 * time.Second},
		time.Now,
	)
}

func newFirebaseVerifierWithSource(
	projectID, certsURL string,
	client *http.Client,
	now func() time.Time,
) *FirebaseVerifier {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	if now == nil {
		now = time.Now
	}
	return &FirebaseVerifier{
		projectID: strings.TrimSpace(projectID),
		certsURL:  certsURL,
		client:    client,
		now:       now,
		certs:     map[string]*rsa.PublicKey{},
	}
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

type firebasePayload struct {
	Iss   string `json:"iss"`
	Aud   string `json:"aud"`
	Sub   string `json:"sub"`
	Exp   int64  `json:"exp"`
	Iat   int64  `json:"iat"`
	Email string `json:"email"`
}

func (v *FirebaseVerifier) Verify(ctx context.Context, idToken string) (AuthClaims, error) {
	if v.projectID == "" {
		return AuthClaims{}, errors.New("firebase project id not configured")
	}
	parts := strings.Split(strings.TrimSpace(idToken), ".")
	if len(parts) != 3 {
		return AuthClaims{}, errors.New("malformed jwt")
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return AuthClaims{}, errors.New("invalid jwt header encoding")
	}
	var hdr jwtHeader
	if err := json.Unmarshal(headerBytes, &hdr); err != nil {
		return AuthClaims{}, errors.New("invalid jwt header json")
	}
	if hdr.Alg != "RS256" || hdr.Kid == "" {
		return AuthClaims{}, errors.New("unsupported jwt alg or missing kid")
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return AuthClaims{}, errors.New("invalid jwt payload encoding")
	}
	var payload firebasePayload
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return AuthClaims{}, errors.New("invalid jwt payload json")
	}

	expectedIss := "https://securetoken.google.com/" + v.projectID
	if payload.Aud != v.projectID {
		return AuthClaims{}, errors.New("invalid jwt audience")
	}
	if payload.Iss != expectedIss {
		return AuthClaims{}, errors.New("invalid jwt issuer")
	}
	sub := strings.TrimSpace(payload.Sub)
	if sub == "" || len(sub) > 128 {
		return AuthClaims{}, errors.New("invalid jwt subject")
	}
	nowUnix := v.now().Unix()
	if payload.Exp <= nowUnix-firebaseClockSkewSec {
		return AuthClaims{}, errors.New("jwt expired")
	}
	if payload.Iat > nowUnix+firebaseClockSkewSec {
		return AuthClaims{}, errors.New("jwt issued in the future")
	}

	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return AuthClaims{}, errors.New("invalid jwt signature encoding")
	}

	pubKey, err := v.publicKey(ctx, hdr.Kid)
	if err != nil {
		return AuthClaims{}, err
	}

	signed := parts[0] + "." + parts[1]
	sum := sha256.Sum256([]byte(signed))
	if err := rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, sum[:], sig); err != nil {
		return AuthClaims{}, errors.New("invalid jwt signature")
	}
	return AuthClaims{UID: sub, Email: payload.Email}, nil
}

func (v *FirebaseVerifier) publicKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	now := v.now()
	v.mu.RLock()
	key := v.certs[kid]
	expired := v.expiresAt.IsZero() || !now.Before(v.expiresAt)
	canForceRefresh := v.fetchedAt.IsZero() || now.Sub(v.fetchedAt) >= firebaseMinRefreshGap
	v.mu.RUnlock()

	if key != nil && !expired {
		return key, nil
	}
	if !expired && !canForceRefresh {
		return nil, errors.New("unknown jwt kid")
	}
	if err := v.refreshCerts(ctx); err != nil {
		// Fall back to a still-present key only if refresh failed? Better to fail closed when expired.
		return nil, fmt.Errorf("fetch firebase certs: %w", err)
	}
	v.mu.RLock()
	key = v.certs[kid]
	v.mu.RUnlock()
	if key == nil {
		return nil, errors.New("unknown jwt kid")
	}
	return key, nil
}

func (v *FirebaseVerifier) refreshCerts(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.certsURL, nil)
	if err != nil {
		return err
	}
	resp, err := v.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("certs endpoint status %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	var pemMap map[string]string
	if err := json.Unmarshal(raw, &pemMap); err != nil {
		return err
	}
	parsed := make(map[string]*rsa.PublicKey, len(pemMap))
	for kid, pemStr := range pemMap {
		block, _ := pem.Decode([]byte(pemStr))
		if block == nil {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			continue
		}
		if pub, ok := cert.PublicKey.(*rsa.PublicKey); ok {
			parsed[kid] = pub
		}
	}
	if len(parsed) == 0 {
		return errors.New("no valid public keys in firebase certs")
	}
	ttl := parseCacheMaxAge(resp.Header.Get("Cache-Control"))
	now := v.now()
	v.mu.Lock()
	v.certs = parsed
	v.fetchedAt = now
	v.expiresAt = now.Add(ttl)
	v.mu.Unlock()
	return nil
}

func parseCacheMaxAge(header string) time.Duration {
	if header == "" {
		return firebaseDefaultCertTTL
	}
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(strings.ToLower(part))
		if strings.HasPrefix(part, "max-age=") {
			val := strings.TrimPrefix(part, "max-age=")
			if secs, err := strconv.Atoi(val); err == nil && secs > 0 {
				return time.Duration(secs) * time.Second
			}
		}
	}
	return firebaseDefaultCertTTL
}

// authMiddleware enforces Firebase Bearer authentication when configured.
// When s.authVerifier is nil (local dev / unit tests), X-User-ID passes through.
func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.authVerifier == nil {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodOptions || r.URL.Path == "/healthz" || r.URL.Path == "/v1/webhooks/omise" {
			next.ServeHTTP(w, r)
			return
		}
		authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
		if len(authHeader) < 7 || !strings.EqualFold(authHeader[:7], "Bearer ") {
			writeError(w, http.StatusUnauthorized, "unauthorized", "กรุณาเข้าสู่ระบบใหม่อีกครั้ง")
			return
		}
		token := strings.TrimSpace(authHeader[7:])
		if token == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized", "กรุณาเข้าสู่ระบบใหม่อีกครั้ง")
			return
		}
		claims, err := s.authVerifier.Verify(r.Context(), token)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized", "กรุณาเข้าสู่ระบบใหม่อีกครั้ง")
			return
		}
		// Always overwrite X-User-ID so clients cannot spoof another user.
		r.Header.Set("X-User-ID", claims.UID)
		next.ServeHTTP(w, r)
	})
}
