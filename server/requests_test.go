package server

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"guaita/request"
)

func TestRequestInboxUsesExistingAccessControl(t *testing.T) {
	server := New(Config{AdminToken: "fixture-admin-token", RequestSources: []string{"fixture"}})
	store := server.RequestStore()
	store.SetOnline("fixture", true)
	store.Open(request.Request{
		ID: "fixture-id", Source: "fixture", Session: "fixture-session", Questions: []request.Question{
			{ID: "1", Text: "Fictional question", Custom: true},
		},
	}, func(context.Context, request.Answers) error { return nil })
	handler := server.Routes()
	run := func(method, path, token, origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://localhost:8085"+path, strings.NewReader(`{"1":["fictional response"]}`))
		req.RemoteAddr = "127.0.0.1:12345"
		req.Header.Set("X-Guaita-Admin-Token", token)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, req)
		return out
	}
	if got := run("GET", "/api/requests", "", ""); got.Code != 401 || strings.Contains(got.Body.String(), "Fictional") {
		t.Fatalf("unauthorized response: %d %s", got.Code, got.Body)
	}
	if got := run("GET", "/api/requests", "fixture-admin-token", ""); got.Code != 200 || !strings.Contains(got.Body.String(), "Fictional question") {
		t.Fatalf("authenticated response: %d %s", got.Code, got.Body)
	}
	path := "/api/requests/fixture-id/reply"
	if got := run("POST", path, "fixture-admin-token", "http://example.test"); got.Code != 403 {
		t.Fatalf("cross-origin response: %d %s", got.Code, got.Body)
	}
	if got := run("POST", path, "fixture-admin-token", "http://localhost:8085"); got.Code != 202 {
		t.Fatalf("first response: %d %s", got.Code, got.Body)
	}
	if got := run("POST", path, "fixture-admin-token", "http://localhost:8085"); got.Code != 409 {
		t.Fatalf("replayed response: %d %s", got.Code, got.Body)
	}
}
