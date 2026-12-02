package check

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dbasdanis/uptime/internal/config"
)

func TestRun(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.Write([]byte("<h1>Welcome to MenuClick</h1>"))
		case "/error":
			w.WriteHeader(http.StatusBadGateway)
		case "/slow":
			time.Sleep(300 * time.Millisecond)
		}
	}))
	defer srv.Close()

	site := func(path, keyword string) config.Site {
		return config.Site{Name: path, URL: srv.URL + path, ExpectedStatus: 200, Keyword: keyword, Timeout: 100 * time.Millisecond}
	}
	tests := []struct {
		site    config.Site
		ok      bool
		errHas  string
		wantMsg string
	}{
		{site("/ok", ""), true, "", "plain 200"},
		{site("/ok", "MenuClick"), true, "", "keyword present"},
		{site("/ok", "Maintenance"), false, "keyword", "keyword missing"},
		{site("/error", ""), false, "HTTP 502", "wrong status"},
		{site("/slow", ""), false, "timeout", "timeout"},
		{config.Site{Name: "dns", URL: "http://nonexistent.invalid", ExpectedStatus: 200, Timeout: time.Second}, false, "", "dns failure"},
	}
	for _, tc := range tests {
		r := Run(context.Background(), tc.site)
		if r.OK != tc.ok || !strings.Contains(r.Error, tc.errHas) {
			t.Errorf("%s: ok=%v err=%q, want ok=%v err containing %q", tc.wantMsg, r.OK, r.Error, tc.ok, tc.errHas)
		}
	}
}
