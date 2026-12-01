package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
)

const (
	defaultPushTTLSeconds = 3600
	defaultRecordSize     = 4096
	maxPlaintextBytes     = 3900 // Fits safely inside RFC 8291 4096-byte single-record aes128gcm cap
	defaultQueueCapacity  = 128
	maxPushResponseRead   = 8 * 1024
)

var blockedSpecialPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("fec0::/10"),
}

// SubscriptionStore is the minimal persistence subset needed by the Web Push dispatcher.
type SubscriptionStore interface {
	ListPushSubscriptions(ctx context.Context) ([]domain.PushSubscription, error)
	DeletePushSubscription(ctx context.Context, userID uuid.UUID, endpoint string) error
}

// Config configures optional RFC 8291/8292 VAPID Web Push delivery.
type Config struct {
	PublicKey          string // Raw base64url 65-byte uncompressed P-256 public key
	PrivateKey         string // Raw base64url 32-byte P-256 private scalar
	Subject            string // mailto:... or https://...
	HTTPClient         *http.Client
	AllowTestEndpoints bool // Only for unit tests against httptest.Server
	Logger             *slog.Logger
}

// Payload is the JSON body delivered to the PWA Service Worker push listener.
type Payload struct {
	Title    string `json:"title"`
	Body     string `json:"body"`
	Category string `json:"category,omitempty"`
	Severity string `json:"severity,omitempty"`
	URL      string `json:"url,omitempty"`
}

// Dispatcher asynchronously encrypts and sends VAPID Web Push notifications.
type Dispatcher struct {
	publicKeyB64       string
	privKey            *ecdsa.PrivateKey
	subject            string
	allowTestEndpoints bool
	store              SubscriptionStore
	client             *http.Client
	logger             *slog.Logger
	queue              chan Payload
}

// ValidateEndpoint validates Web Push subscription endpoints against SSRF (OWASP A10).
func ValidateEndpoint(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) == 0 || len(trimmed) > 512 {
		return false
	}
	u, err := url.Parse(trimmed)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.User != nil {
		return false
	}
	host := strings.TrimRight(strings.ToLower(strings.TrimSpace(u.Hostname())), ".")
	if host == "" || strings.Contains(host, "%") {
		return false
	}
	if port := u.Port(); port != "" && port != "443" {
		return false
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") ||
		strings.HasSuffix(host, ".arpa") {
		return false
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		if !isPublicUnicastIP(addr) {
			return false
		}
	}
	return true
}

// ValidateSubscriberKeys verifies that browser-supplied p256dh and auth keys are valid RFC 8291 values.
func ValidateSubscriberKeys(p256dhB64, authB64 string) bool {
	pubBytes, err := decodeBase64URL(p256dhB64)
	if err != nil || len(pubBytes) != 65 {
		return false
	}
	if _, err := ecdh.P256().NewPublicKey(pubBytes); err != nil {
		return false
	}
	authBytes, err := decodeBase64URL(authB64)
	return err == nil && len(authBytes) == 16
}

// NewDispatcher validates VAPID keys (including deriving pub == d*G) and constructs an async Web Push dispatcher.
func NewDispatcher(cfg Config, store SubscriptionStore) (*Dispatcher, error) {
	pubRaw, err := decodeBase64URL(cfg.PublicKey)
	if err != nil || len(pubRaw) != 65 || pubRaw[0] != 0x04 {
		return nil, errors.New("HESTIA_VAPID_PUBLIC_KEY must be a base64url-encoded 65-byte uncompressed P-256 public key")
	}
	if _, err := ecdh.P256().NewPublicKey(pubRaw); err != nil {
		return nil, errors.New("HESTIA_VAPID_PUBLIC_KEY is not a valid P-256 public key")
	}
	privRaw, err := decodeBase64URL(cfg.PrivateKey)
	if err != nil || len(privRaw) != 32 {
		return nil, errors.New("HESTIA_VAPID_PRIVATE_KEY must be a base64url-encoded 32-byte P-256 private key")
	}
	ecdhPriv, err := ecdh.P256().NewPrivateKey(privRaw)
	if err != nil {
		return nil, errors.New("HESTIA_VAPID_PRIVATE_KEY is not a valid P-256 private key")
	}
	if subtle.ConstantTimeCompare(ecdhPriv.PublicKey().Bytes(), pubRaw) != 1 {
		return nil, errors.New("HESTIA_VAPID_PUBLIC_KEY does not match HESTIA_VAPID_PRIVATE_KEY")
	}

	subject := strings.TrimSpace(cfg.Subject)
	if subject == "" || (!strings.HasPrefix(subject, "mailto:") && !strings.HasPrefix(subject, "https://")) {
		return nil, errors.New("HESTIA_VAPID_SUBJECT must start with mailto: or https://")
	}

	privKey := &ecdsa.PrivateKey{
		PublicKey: ecdsa.PublicKey{
			Curve: elliptic.P256(),
			X:     new(big.Int).SetBytes(pubRaw[1:33]),
			Y:     new(big.Int).SetBytes(pubRaw[33:65]),
		},
		D: new(big.Int).SetBytes(privRaw),
	}

	client := cfg.HTTPClient
	if client == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		if !cfg.AllowTestEndpoints {
			transport.Proxy = nil // Prevent proxy bypass of DialContext IP validation
			dialer := &net.Dialer{Timeout: 5 * time.Second}
			transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				host, port, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, err
				}
				ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
				if err != nil || len(ips) == 0 {
					return nil, fmt.Errorf("resolve push host: %w", err)
				}
				for _, ip := range ips {
					if !isPublicUnicastIP(ip) {
						return nil, errors.New("push endpoint resolved to non-public IP")
					}
				}
				var lastErr error
				for _, ip := range ips {
					conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
					if dialErr == nil {
						return conn, nil
					}
					lastErr = dialErr
				}
				return nil, lastErr
			}
		}
		client = &http.Client{
			Timeout:   10 * time.Second,
			Transport: transport,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}

	logger := cfg.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	return &Dispatcher{
		publicKeyB64:       base64.RawURLEncoding.EncodeToString(pubRaw),
		privKey:            privKey,
		subject:            subject,
		allowTestEndpoints: cfg.AllowTestEndpoints,
		store:              store,
		client:             client,
		logger:             logger,
		queue:              make(chan Payload, defaultQueueCapacity),
	}, nil
}

// PublicKey returns the raw base64url VAPID application server key for browser PushManager.subscribe().
func (d *Dispatcher) PublicKey() string {
	if d == nil {
		return ""
	}
	return d.publicKeyB64
}

// Enqueue schedules a push notification non-blockingly. Drops newest if the bounded queue is full.
func (d *Dispatcher) Enqueue(p Payload) {
	if d == nil {
		return
	}
	select {
	case d.queue <- p:
	default:
		d.logger.Warn("web push queue full; dropping notification", "title", p.Title)
	}
}

// Run processes queued push notifications until ctx is cancelled.
func (d *Dispatcher) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case p := <-d.queue:
			d.DispatchNow(ctx, p)
		}
	}
}

// DispatchNow sends a single payload to all currently registered push subscriptions.
// Stale endpoints returning 404/410 are pruned automatically.
func (d *Dispatcher) DispatchNow(ctx context.Context, p Payload) {
	if d == nil || d.store == nil {
		return
	}
	subs, err := d.store.ListPushSubscriptions(ctx)
	if err != nil || len(subs) == 0 {
		return
	}
	rawJSON, err := json.Marshal(p)
	if err != nil {
		return
	}
	for _, sub := range subs {
		if ctx.Err() != nil {
			return
		}
		status, err := d.SendToSubscription(ctx, sub, rawJSON)
		if err != nil {
			if status == http.StatusNotFound || status == http.StatusGone {
				_ = d.store.DeletePushSubscription(ctx, sub.UserID, sub.Endpoint)
			} else {
				d.logger.Warn("web push delivery failed", "status", status, "err", err)
			}
		}
	}
}

// SendToSubscription encrypts plaintext per RFC 8291 (aes128gcm) and sends it with RFC 8292 VAPID auth.
func (d *Dispatcher) SendToSubscription(ctx context.Context, sub domain.PushSubscription, plaintext []byte) (int, error) {
	if !d.allowTestEndpoints && !ValidateEndpoint(sub.Endpoint) {
		return 0, errors.New("unsafe push endpoint rejected")
	}
	u, err := url.Parse(strings.TrimSpace(sub.Endpoint))
	if err != nil || u.Hostname() == "" {
		return 0, errors.New("invalid push endpoint")
	}

	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	audience := scheme + "://" + host
	if port != "" && !((scheme == "https" && port == "443") || (scheme == "http" && port == "80")) {
		audience += ":" + port
	}

	jwtTok, err := d.signVAPIDJWT(audience, time.Now().UTC().Add(12*time.Hour))
	if err != nil {
		return 0, err
	}
	body, err := encryptAES128GCM(sub.P256DHKey, sub.AuthKey, plaintext)
	if err != nil {
		return 0, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return 0, errors.New("failed to build push request")
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", fmt.Sprintf("%d", defaultPushTTLSeconds))
	req.Header.Set("Authorization", fmt.Sprintf("vapid t=%s, k=%s", jwtTok, d.publicKeyB64))

	resp, err := d.client.Do(req)
	if err != nil {
		// Unwrap *url.Error so confidential push capability URL tokens are never logged.
		var urlErr *url.Error
		if errors.As(err, &urlErr) && urlErr.Err != nil {
			return 0, fmt.Errorf("push HTTP %s to %s failed: %v", urlErr.Op, host, urlErr.Err)
		}
		return 0, fmt.Errorf("push HTTP request to %s failed", host)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxPushResponseRead))

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp.StatusCode, nil
	}
	return resp.StatusCode, fmt.Errorf("push service %s returned HTTP %d", host, resp.StatusCode)
}

func (d *Dispatcher) signVAPIDJWT(audience string, exp time.Time) (string, error) {
	headerJSON := `{"typ":"JWT","alg":"ES256"}`
	claimsJSON, err := json.Marshal(map[string]any{
		"aud": audience,
		"exp": exp.Unix(),
		"sub": d.subject,
	})
	if err != nil {
		return "", err
	}
	signingInput := base64.RawURLEncoding.EncodeToString([]byte(headerJSON)) + "." +
		base64.RawURLEncoding.EncodeToString(claimsJSON)

	digest := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, d.privKey, digest[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// encryptAES128GCM implements RFC 8291 Web Push message encryption (aes128gcm content coding).
func encryptAES128GCM(p256dhB64, authB64 string, plaintext []byte) ([]byte, error) {
	if len(plaintext) > maxPlaintextBytes {
		return nil, fmt.Errorf("push plaintext exceeds %d-byte single-record limit", maxPlaintextBytes)
	}
	subPubBytes, err := decodeBase64URL(p256dhB64)
	if err != nil || len(subPubBytes) != 65 {
		return nil, errors.New("invalid subscriber p256dh key")
	}
	authSecret, err := decodeBase64URL(authB64)
	if err != nil || len(authSecret) != 16 {
		return nil, errors.New("invalid subscriber auth secret")
	}

	subPub, err := ecdh.P256().NewPublicKey(subPubBytes)
	if err != nil {
		return nil, fmt.Errorf("parse subscriber public key: %w", err)
	}
	ephPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	ephPubBytes := ephPriv.PublicKey().Bytes()

	ecdhSecret, err := ephPriv.ECDH(subPub)
	if err != nil {
		return nil, err
	}

	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, err
	}

	// RFC 8291 Section 3.3: IKM = HKDF-Expand(HKDF-Extract(auth_secret, ecdh_secret), "WebPush: info\0" || ua_public || as_public, 32)
	prkKey, err := hkdf.Extract(sha256.New, ecdhSecret, authSecret)
	if err != nil {
		return nil, err
	}
	keyInfo := make([]byte, 0, len("WebPush: info\x00")+len(subPubBytes)+len(ephPubBytes))
	keyInfo = append(keyInfo, "WebPush: info\x00"...)
	keyInfo = append(keyInfo, subPubBytes...)
	keyInfo = append(keyInfo, ephPubBytes...)
	ikm, err := hkdf.Expand(sha256.New, prkKey, string(keyInfo), 32)
	if err != nil {
		return nil, err
	}

	// RFC 8188 Section 2.2-2.3: PRK = HKDF-Extract(salt, IKM)
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}

	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	// Final record delimiter 0x02 per RFC 8188 Section 2.
	record := make([]byte, len(plaintext)+1)
	copy(record, plaintext)
	record[len(plaintext)] = 0x02
	ciphertext := gcm.Seal(nil, nonce, record, nil)

	// Header: salt (16) || rs (4) || idlen (1) || keyid (65)
	out := make([]byte, 0, 16+4+1+len(ephPubBytes)+len(ciphertext))
	out = append(out, salt...)
	rsBuf := make([]byte, 4)
	binary.BigEndian.PutUint32(rsBuf, defaultRecordSize)
	out = append(out, rsBuf...)
	out = append(out, byte(len(ephPubBytes)))
	out = append(out, ephPubBytes...)
	out = append(out, ciphertext...)
	return out, nil
}

func decodeBase64URL(raw string) ([]byte, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "=")
	return base64.RawURLEncoding.DecodeString(trimmed)
}

func isPublicUnicastIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() ||
		ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified() {
		return false
	}
	for _, p := range blockedSpecialPrefixes {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}
