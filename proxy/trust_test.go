package proxy

import (
	"EZ-Encrypt-Middleware/config"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestSource(t *testing.T) {
	t.Setenv("ACCESS_PROXY_CIDRS", "192.0.2.0/24")
	t.Setenv("ACCESS_CF_CIDRS", "2001:db8::/48")
	for _, c := range []struct{ peer, header, value, want string }{
		{"[::ffff:198.51.100.2]:12", "X-Forwarded-For", "10.1.1.1", "198.51.100.2"},
		{"[2001:db8::1]:443", "CF-Connecting-IP", "2001:db8:1::32", "2001:db8:1::32"},
		{"192.0.2.1:443", "X-Edge-IP", "198.51.100.1", "198.51.100.1"},
		{"192.0.2.1:443", "X-Edge-IP", "198.51.100.1:44", ""},
		{"192.0.2.1:443", "X-Edge-IP", "198.51.100.1, 127.0.0.1", ""},
		{"192.0.2.1:443", "X-Forwarded-For", "198.51.100.1", ""},
		{"192.0.2.1:443", "X-Edge-IP", "::ffff:0.0.0.0", ""},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.peer
		r.Header.Add(c.header, c.value)
		if got, _ := source(r); got != c.want {
			t.Fatal(got)
		}
		if c.header == "X-Edge-IP" {
			r.Header.Add(c.header, c.value)
			if got, _ := source(r); got != "" {
				t.Fatal("duplicate")
			}
		}
	}
}
func TestForward(t *testing.T) {
	t.Setenv("ACCESS_PANEL", "ssp")
	t.Setenv("ACCESS_SITE", "fixture")
	t.Setenv("ACCESS_GATEWAY", "gateway")
	t.Setenv("ACCESS_KID", "test")
	t.Setenv("ACCESS_SECRET", strings.Repeat("01", 32))
	var fixture bytes.Buffer
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Forwarded-For") != "198.51.100.2" || r.Header.Get("Forwarded") != "" || r.Header.Get("Cf-Connecting-Ip") != "" || r.Header.Get("X-Gateway-Fake") != "" || r.Header.Get("X-IV") != "" {
			t.Error("untrusted headers")
		}
		h := map[string]string{}
		for k := range r.Header {
			h[k] = r.Header.Get(k)
		}
		b, _ := io.ReadAll(r.Body)
		json.NewEncoder(&fixture).Encode([]any{h, r.Method, r.RequestURI, string(b)})
		w.Header().Add("Set-Cookie", "a=1; Secure")
		w.Header().Add("Set-Cookie", "b=2; Secure")
		w.WriteHeader(201)
	}))
	defer backend.Close()
	config.AppConfig = &config.Config{BackendAPIURL: backend.URL + "/root"}
	for _, signed := range []bool{true, false} {
		fixture.Reset()
		r := httptest.NewRequest("POST", "/gw", strings.NewReader("id=test&next=synthetic"))
		r.RemoteAddr = "198.51.100.2:443"
		r.Header.Set("Cookie", "atlas_device=test.access")
		r.Header.Set("Origin", "https://site.example")
		r.Header.Set("X-IV", "0123456789abcdef")
		for _, k := range []string{"X-Forwarded-For", "Forwarded", "CF-Connecting-IP", "X-Gateway-Fake", "X-Gateway-Signature"} {
			r.Header.Add(k, "spoof")
			r.Header.Add(k, "spoof")
		}
		target, _ := url.Parse(backend.URL + "/root/auth/device/refresh?a=1%2B2&b=2")
		w := httptest.NewRecorder()
		Forward(w, r, target, signed, nil)
		if w.Code != 201 || len(w.Header().Values("Set-Cookie")) != 2 || strings.Contains(fixture.String(), "X-Gateway-Signature") != signed || !strings.Contains(fixture.String(), "https://site.example") {
			t.Fatal(w.Code)
		}
		if signed && os.Getenv("ACCESS_VECTOR") != "" {
			if err := os.WriteFile(os.Getenv("ACCESS_VECTOR"), fixture.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
}
func TestAllowlist(t *testing.T) {
	for _, p := range []string{"/api/v1/app/applogin", "/auth//login", "/getuserinfo/..", "/link/a/b", "/link/%2F"} {
		if allowed("GET", p, true) {
			t.Fatal(p)
		}
	}
	if !allowed("GET", "/getnewsubtoken", true) || allowed("POST", "/getNewSubToken", true) || allowed("GET", "/auth/login", true) || !allowed("GET", "/link/oa1.test", true) {
		t.Fatal("route")
	}
}

func TestProtectedCache(t *testing.T) {
	t.Setenv("ACCESS_SITE", "fixture")
	t.Setenv("ACCESS_GATEWAY", "gateway")
	t.Setenv("ACCESS_KID", "test")
	t.Setenv("ACCESS_SECRET", strings.Repeat("01", 32))
	for _, tc := range []struct {
		panel      string
		code, want int
	}{{"ssp", 200, 200}, {"ssp", 304, 502}, {"", 304, 304}} {
		t.Setenv("ACCESS_PANEL", tc.panel)
		backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, header := range []string{"If-None-Match", "If-Modified-Since"} {
				if (r.Header.Get(header) == "") != (tc.panel != "") {
					t.Error(header)
				}
			}
			w.Header().Set("Cache-Control", "public")
			w.Header().Set("ETag", "old")
			w.WriteHeader(tc.code)
		}))
		target, _ := url.Parse(backend.URL + "/getnodelist")
		config.AppConfig = &config.Config{BackendAPIURL: backend.URL}
		r := httptest.NewRequest("GET", "/gw", nil)
		r.Header.Set("X-IV", "0123456789abcdef")
		r.Header.Set("If-None-Match", "old")
		r.Header.Set("If-Modified-Since", "old")
		w := httptest.NewRecorder()
		Forward(w, r, target, true, nil)
		backend.Close()
		if w.Code != tc.want {
			t.Fatal(w.Code)
		}
		if tc.want == 200 && (w.Header().Get("ETag") != "" || w.Header().Get("Cache-Control") != "private, no-store") {
			t.Fatal("cache isolation")
		}
		if tc.panel == "" && w.Header().Get("ETag") != "old" {
			t.Fatal("legacy validators changed")
		}
	}
}

func TestXBoardPrivateRoute(t *testing.T) {
	t.Setenv("ACCESS_PANEL", "xb")
	t.Setenv("ACCESS_SITE", "fixture")
	t.Setenv("ACCESS_GATEWAY", "gateway")
	t.Setenv("ACCESS_KID", "test")
	t.Setenv("ACCESS_SECRET", strings.Repeat("01", 32))
	path := "/xb-access/oa1." + strings.Repeat("a", 64)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("X-Gateway-Signature") == "" || r.Header.Get("X-Gateway-Client-IP") != "198.51.100.2" {
			t.Error("incorrect private request")
		}
		if r.UserAgent() == "fallback" {
			io.WriteString(w, "public fallback")
			return
		}
		w.Header().Set("X-XB-Pool", "1")
		w.Header().Set("Set-Cookie", "testing")
		io.WriteString(w, "subscription")
	}))
	defer backend.Close()
	previous := config.AppConfig
	defer func() { config.AppConfig = previous }()
	config.AppConfig = &config.Config{BackendAPIURL: backend.URL}
	for _, test := range []struct {
		path, ua string
		status   int
	}{{path, "Atlas", 200}, {path, "fallback", 502}, {path + "x", "Atlas", 404}} {
		r := httptest.NewRequest("GET", "/gw", nil)
		r.RemoteAddr = "198.51.100.2:123"
		r.Header.Set("X-IV", "0123456789abcdef")
		r.Header.Set("User-Agent", test.ua)
		r.Header.Set("Authorization", "test")
		r.Header.Set("Cookie", "test=1")
		r.Header.Set("X-Forwarded-For", "192.0.2.1")
		w := httptest.NewRecorder()
		target, _ := url.Parse(backend.URL + test.path)
		Forward(w, r, target, true, nil)
		if w.Code != test.status || w.Header().Get("Set-Cookie") != "" || strings.Contains(w.Body.String(), "fallback") || w.Code == 200 && !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal(w.Code)
		}
	}
}
