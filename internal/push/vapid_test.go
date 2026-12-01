package push

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hestias-harmony/hestias-harmony/internal/domain"
)

type memPushStore struct {
	subs    []domain.PushSubscription
	deleted []string
}

func (m *memPushStore) ListPushSubscriptions(_ context.Context) ([]domain.PushSubscription, error) {
	return m.subs, nil
}

func (m *memPushStore) DeletePushSubscription(_ context.Context, _ uuid.UUID, endpoint string) error {
	m.deleted = append(m.deleted, endpoint)
	return nil
}

func generateTestP256KeyPair(t *testing.T) (priv *ecdh.PrivateKey, pubB64, privB64 string) {
	t.Helper()
	p, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	return p,
		base64.RawURLEncoding.EncodeToString(p.PublicKey().Bytes()),
		base64.RawURLEncoding.EncodeToString(p.Bytes())
}

func decryptAES128GCMForTest(t *testing.T, subPriv *ecdh.PrivateKey, authSecret, body []byte) []byte {
	t.Helper()
	if len(body) < 86+17 {
		t.Fatalf("ciphertext too short: %d", len(body))
	}
	salt := body[:16]
	idLen := int(body[20])
	ephPubBytes := body[21 : 21+idLen]
	ciphertext := body[21+idLen:]

	ephPub, err := ecdh.P256().NewPublicKey(ephPubBytes)
	if err != nil {
		t.Fatalf("parse eph pub: %v", err)
	}
	ecdhSecret, err := subPriv.ECDH(ephPub)
	if err != nil {
		t.Fatalf("ecdh: %v", err)
	}
	prkKey, _ := hkdf.Extract(sha256.New, ecdhSecret, authSecret)
	keyInfo := append([]byte("WebPush: info\x00"), append(subPriv.PublicKey().Bytes(), ephPubBytes...)...)
	ikm, _ := hkdf.Expand(sha256.New, prkKey, string(keyInfo), 32)
	prk, _ := hkdf.Extract(sha256.New, ikm, salt)
	cek, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)

	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plainWithDelim, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		t.Fatalf("decrypt aes128gcm failed: %v", err)
	}
	if len(plainWithDelim) == 0 || plainWithDelim[len(plainWithDelim)-1] != 0x02 {
		t.Fatalf("missing 0x02 final record delimiter")
	}
	return plainWithDelim[:len(plainWithDelim)-1]
}

func TestVAPIDDispatcher_RoundTripCryptoAndPrunesGone(t *testing.T) {
	vapidPrivObj, vapidPub, vapidPriv := generateTestP256KeyPair(t)
	subPrivObj, subPub, _ := generateTestP256KeyPair(t)
	authBytes := make([]byte, 16)
	_, _ = io.ReadFull(rand.Reader, authBytes)
	subAuth := base64.RawURLEncoding.EncodeToString(authBytes)

	var gotEncoding, gotAuth string
	var gotBody []byte

	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotEncoding = r.Header.Get("Content-Encoding")
		gotAuth = r.Header.Get("Authorization")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusCreated)
	}))
	defer okSrv.Close()

	goneSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusGone)
	}))
	defer goneSrv.Close()

	store := &memPushStore{
		subs: []domain.PushSubscription{
			{ID: uuid.New(), UserID: uuid.New(), Endpoint: okSrv.URL + "/push/1", P256DHKey: subPub, AuthKey: subAuth},
			{ID: uuid.New(), UserID: uuid.New(), Endpoint: goneSrv.URL + "/push/2", P256DHKey: subPub, AuthKey: subAuth},
		},
	}

	disp, err := NewDispatcher(Config{
		PublicKey:          vapidPub,
		PrivateKey:         vapidPriv,
		Subject:            "mailto:admin@example.invalid",
		AllowTestEndpoints: true,
	}, store)
	if err != nil {
		t.Fatalf("NewDispatcher: %v", err)
	}

	disp.DispatchNow(context.Background(), Payload{
		Title:    "Study: Ventilate Now",
		Body:     "Outdoor air is 6.5 °C cooler than indoors.",
		Category: "ventilation",
		Severity: "info",
		URL:      "/",
	})

	if gotEncoding != "aes128gcm" {
		t.Fatalf("expected Content-Encoding aes128gcm, got %q", gotEncoding)
	}
	if !strings.HasPrefix(gotAuth, "vapid t=") || !strings.Contains(gotAuth, ", k="+vapidPub) {
		t.Fatalf("unexpected VAPID Authorization header: %q", gotAuth)
	}

	// Verify ES256 VAPID JWT signature cryptographically.
	jwtPart := strings.TrimPrefix(strings.Split(gotAuth, ",")[0], "vapid t=")
	segments := strings.Split(jwtPart, ".")
	if len(segments) != 3 {
		t.Fatalf("invalid JWT format")
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(segments[2])
	if err != nil || len(sigBytes) != 64 {
		t.Fatalf("invalid ES256 signature length")
	}
	vapidPubBytes := vapidPrivObj.PublicKey().Bytes()
	ecdsaPub := &ecdsa.PublicKey{
		Curve: elliptic.P256(),
		X:     new(big.Int).SetBytes(vapidPubBytes[1:33]),
		Y:     new(big.Int).SetBytes(vapidPubBytes[33:65]),
	}
	digest := sha256.Sum256([]byte(segments[0] + "." + segments[1]))
	if !ecdsa.Verify(ecdsaPub, digest[:], new(big.Int).SetBytes(sigBytes[:32]), new(big.Int).SetBytes(sigBytes[32:])) {
		t.Fatalf("VAPID ES256 JWT signature verification failed")
	}

	// Verify RFC 8291 aes128gcm round-trip decryption.
	decrypted := decryptAES128GCMForTest(t, subPrivObj, authBytes, gotBody)
	if !strings.Contains(string(decrypted), "Study: Ventilate Now") {
		t.Fatalf("decrypted payload mismatch: %s", string(decrypted))
	}

	if len(store.deleted) != 1 || store.deleted[0] != goneSrv.URL+"/push/2" {
		t.Fatalf("expected 410 Gone subscription to be auto-deleted, got %v", store.deleted)
	}
}

func TestVAPIDDispatcher_RejectsMismatchedKeyPairAndUnsafeEndpoints(t *testing.T) {
	_, pub1, _ := generateTestP256KeyPair(t)
	_, _, priv2 := generateTestP256KeyPair(t)
	if _, err := NewDispatcher(Config{
		PublicKey:  pub1,
		PrivateKey: priv2,
		Subject:    "mailto:admin@example.invalid",
	}, nil); err == nil {
		t.Fatal("expected error for mismatched VAPID public/private keys")
	}

	unsafe := []string{
		"http://fcm.googleapis.com/fcm/send/abc",
		"https://localhost./push",
		"https://127.0.0.1/push",
		"https://0.0.0.1/push",
		"https://[2002:7f00:1::1]/push",
		"https://fcm.googleapis.com:8443/push",
	}
	for _, ep := range unsafe {
		if ValidateEndpoint(ep) {
			t.Fatalf("expected endpoint %q to be rejected", ep)
		}
	}
	if !ValidateEndpoint("https://fcm.googleapis.com/fcm/send/example-token") {
		t.Fatal("expected valid public HTTPS push endpoint to be accepted")
	}
}
