package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEndpoints(t *testing.T) {
	s := newServer()
	h := s.routes()

	cases := []struct {
		path string
		code int
		body string
	}{
		{"/", http.StatusOK, `"app":"hello-gitops"`},
		{"/healthz", http.StatusOK, "ok"},
		{"/readyz", http.StatusOK, "ready"},
		{"/metrics", http.StatusOK, "hello_gitops_requests_total 1"},
		{"/nope", http.StatusNotFound, ""},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.path, nil))
		if rec.Code != c.code {
			t.Errorf("%s: code %d, attendu %d", c.path, rec.Code, c.code)
		}
		if !strings.Contains(rec.Body.String(), c.body) {
			t.Errorf("%s: corps %q ne contient pas %q", c.path, rec.Body.String(), c.body)
		}
	}
}

func TestNotReady(t *testing.T) {
	s := newServer()
	s.ready.Store(false)
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("code %d, attendu 503", rec.Code)
	}
}
