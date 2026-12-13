package mail

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSendViaSequenzy_Success(t *testing.T) {
	var gotAuth string
	var gotMethod string
	var gotBody sequenzyRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotMethod = r.Method
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"emailSendId":"send_123"}`))
	}))
	defer srv.Close()

	id, err := sendViaSequenzy(
		"sq_test_key",
		srv.URL,
		"NekoBox <noreply@example.com>",
		"user@example.com",
		"New question",
		"<p>Hello</p>",
		srv.Client(),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != "send_123" {
		t.Fatalf("expected emailSendId send_123, got %q", id)
	}
	if gotMethod != http.MethodPost {
		t.Fatalf("expected POST, got %q", gotMethod)
	}
	if gotAuth != "Bearer sq_test_key" {
		t.Fatalf("expected Bearer sq_test_key, got %q", gotAuth)
	}
	if gotBody.To != "user@example.com" || gotBody.Body != "<p>Hello</p>" {
		t.Fatalf("unexpected payload: %+v", gotBody)
	}
}

func TestSendViaSequenzy_ErrorDoesNotLeakKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"success":false,"error":"Invalid key"}`))
	}))
	defer srv.Close()

	_, err := sendViaSequenzy(
		"sq_secret_token",
		srv.URL,
		"noreply@example.com",
		"user@example.com",
		"Fail",
		"<p>Fail</p>",
		srv.Client(),
	)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected 401 in error, got %q", err.Error())
	}
	if strings.Contains(err.Error(), "sq_secret_token") {
		t.Fatalf("error leaked API key: %q", err.Error())
	}
}

func TestSendViaSequenzy_RejectsMalformed200Response(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`<html>proxy error</html>`))
	}))
	defer srv.Close()

	_, err := sendViaSequenzy(
		"sq_test_key",
		srv.URL,
		"noreply@example.com",
		"user@example.com",
		"Check",
		"<p>Check</p>",
		srv.Client(),
	)
	if err == nil {
		t.Fatalf("expected decode error for malformed 200 response, got nil")
	}
}
