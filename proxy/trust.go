package proxy

import (
	"EZ-Encrypt-Middleware/config"
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var ticket = regexp.MustCompile("^/user/ticket/[0-9]+$")
var poolDownload = regexp.MustCompile("^/xb-access/oa1[.][a-f0-9]{64}$")
var alias = regexp.MustCompile("^/sub/oa1[.][a-f0-9]{64}$")
var token = regexp.MustCompile("^[a-zA-Z0-9_.-]+$")
var single = regexp.MustCompile("^[a-zA-Z0-9_-]{16}$")

func trusted(ip netip.Addr, list string) bool {
	for _, entry := range strings.Split(list, ",") {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(entry))
		if err == nil && prefix.Bits() > 0 && prefix.Contains(ip) {
			return true
		}
	}
	return false
}

func source(r *http.Request) (string, string) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	ip, e := netip.ParseAddr(host)
	if err != nil || e != nil || ip.Zone() != "" {
		return "", "unknown"
	}
	ip = ip.Unmap()
	field, kind := "", "tcp"
	if trusted(ip, os.Getenv("ACCESS_CF_CIDRS")) {
		field, kind = "CF-Connecting-IP", "cf"
	} else if trusted(ip, os.Getenv("ACCESS_PROXY_CIDRS")) {
		field, kind = "X-Edge-IP", "edge"
	}
	if field != "" {
		values := r.Header.Values(field)
		if len(values) != 1 {
			return "", "unknown"
		}
		ip, e = netip.ParseAddr(values[0])
		if e != nil || ip.Zone() != "" {
			return "", "unknown"
		}
	}
	ip = ip.Unmap()
	if ip.IsUnspecified() || ip.IsMulticast() {
		return "", "unknown"
	}
	return ip.String(), kind
}

func clean(h http.Header) {
	for k := range h {
		n := strings.ReplaceAll(strings.ToLower(k), "_", "-")
		if strings.HasPrefix(n, "x-gateway-") || strings.HasPrefix(n, "x-forwarded-") || strings.HasPrefix(n, "cf-") {
			delete(h, k)
			continue
		}
		switch n {
		case "x-iv", "x-real-ip", "forwarded", "x-edge-ip", "true-client-ip", "client-ip", "x-client-ip", "x-http-method-override", "x-original-url", "x-rewrite-url":
			delete(h, k)
		}
	}
}

func digest(b []byte) string { d := sha256.Sum256(b); return hex.EncodeToString(d[:]) }

func mac(key []byte, fields ...string) string {
	m := hmac.New(sha256.New, key)
	for _, f := range fields {
		binary.Write(m, binary.BigEndian, uint32(len(f)))
		io.WriteString(m, f)
	}
	return hex.EncodeToString(m.Sum(nil))
}
func allowed(method, p string, ssp bool) bool {
	if !strings.HasPrefix(p, "/") || path.Clean(p) != p || strings.ContainsAny(p, "\\%?#;") {
		return false
	}
	if method == "OPTIONS" || (method != "GET" && method != "POST" && method != "PUT") {
		return false
	}
	if ssp {
		switch method + " " + p {
		case "POST /auth/send", "POST /auth/register", "POST /getChargeLog", "POST /getuserinviteinfo", "GET /getusershops", "GET /getnewsubtoken", "GET /getnodelist", "GET /getallresourse", "GET /getCaptcha", "GET /globalconfig",
			"GET /user/ajax_data/table/paylist", "GET /user/ajax_data/table/shop", "GET /user/ajax_data/table/ticket", "GET /user/ajax_data/table/traffic_log",
			"POST /user/buy", "POST /user/buy_traffic_package", "POST /user/checkin", "POST /user/coupon_check", "POST /user/password", "POST /user/payment/purchase", "POST /user/ticket", "GET /user/ticket", "POST /auth/login", "POST /auth/device/refresh", "GET /logout", "GET /user/logout", "GET /getuserinfo":
			return true
		}
		if (method == "PUT" && ticket.MatchString(p)) || (method == "GET" && strings.HasSuffix(p, "/view") && ticket.MatchString(strings.TrimSuffix(p, "/view"))) {
			return true
		}
		if strings.HasPrefix(p, "/api/") {
			return false
		}
		if method == "GET" && strings.HasPrefix(p, "/link/") {
			return token.MatchString(p[6:])
		}
	} else {
		if method == "GET" && alias.MatchString(p) {
			return true
		}
		switch method + " " + p {
		case "POST /api/v1/passport/auth/login", "GET /api/v1/user/getSubscribe", "GET /api/v1/user/server/fetch", "GET /api/v1/client/subscribe":
			return true
		}
	}
	for _, entry := range strings.Split(os.Getenv("ACCESS_ROUTES"), ",") {
		if entry == method+" "+p {
			return true
		}
	}
	return false
}

func sign(r *http.Request, ip, kind, iv string, body []byte) error {
	site, id, kid := os.Getenv("ACCESS_SITE"), os.Getenv("ACCESS_GATEWAY"), os.Getenv("ACCESS_KID")
	key, e := hex.DecodeString(os.Getenv("ACCESS_SECRET"))
	if e != nil || len(key) != 32 || !token.MatchString(site) || !token.MatchString(id) || !token.MatchString(kid) || !single.MatchString(iv) {
		return errors.New("gateway config")
	}
	nonce := make([]byte, 16)
	if _, e = rand.Read(nonce); e != nil {
		return e
	}
	fields := []string{"1", id, kid, site, ip, kind, strconv.FormatInt(time.Now().Unix(), 10), hex.EncodeToString(nonce)}
	for i, name := range []string{"Version", "Id", "Kid", "Site", "Client-IP", "Source", "Time", "Nonce"} {
		r.Header.Set("X-Gateway-"+name, fields[i])
	}
	r.Header.Set("X-Gateway-IV", iv)
	fields = append(fields, r.Method, r.URL.RequestURI(), digest(body), digest([]byte(r.Header.Get("Authorization"))), digest([]byte(r.Header.Get("Cookie"))), iv, os.Getenv("ACCESS_PANEL"))
	if os.Getenv("ACCESS_PANEL") == "xb" {
		fields = append(fields, digest([]byte(r.UserAgent())))
	}
	r.Header.Set("X-Gateway-Signature", mac(key, fields...))
	return nil
}

// Forward is shared by callbacks and decrypted requests. Only the latter may be signed.
func Forward(w http.ResponseWriter, r *http.Request, target *url.URL, decrypted bool, transport http.RoundTripper) {
	base, e := url.Parse(config.AppConfig.BackendAPIURL)
	if e != nil || base.Host == "" || target.Host != base.Host || target.Scheme != base.Scheme || target.User != nil || target.Fragment != "" {
		http.Error(w, "target", 400)
		return
	}
	panel := os.Getenv("ACCESS_PANEL")
	protected := decrypted && (panel == "ssp" || panel == "v3" || panel == "xb")
	pool := false
	ip, kind := source(r)
	if ip == "" {
		log.Print("client_ip=unknown")
		if protected {
			http.Error(w, "source unavailable", 503)
			return
		}
	}
	iv := r.Header.Get("X-IV")
	if protected {
		if len(r.Header.Values("Connection")) > 1 || r.Header.Get("X-HTTP-Method-Override") != "" || r.Header.Get("Upgrade") != "" {
			http.Error(w, "request", 400)
			return
		}
		host := target.Hostname()
		if target.Scheme != "https" && host != "127.0.0.1" && host != "::1" {
			http.Error(w, "TLS required", 503)
			return
		}
		route := strings.TrimPrefix(target.Path, strings.TrimRight(base.Path, "/"))
		if target.RawPath != "" || target.EscapedPath() != target.Path || path.Clean(route) != route || strings.ContainsAny(route, "\\%?#;") {
			http.Error(w, "path", 400)
			return
		}
		if panel == "xb" {
			pool = poolDownload.MatchString(route)
			// Never sign arbitrary routes or forward an invalid dedicated download as a public alias.
			if strings.HasPrefix(route, "/xb-access/") && (!pool || r.Method != http.MethodGet || target.RawQuery != "" || target.ForceQuery) {
				http.Error(w, "route", 404)
				return
			}
			protected = r.Method == http.MethodGet && (pool || route == "/api/v1/user/getSubscribe")
			if protected {
				if len(r.Header.Values("User-Agent")) != 1 || r.UserAgent() == "" || len(r.Header.Values("X-IV")) != 1 || r.ContentLength != 0 {
					http.Error(w, "request", 400)
					return
				}
				if pool {
					r.Header.Del("Cookie")
					r.Header.Del("Authorization")
				}
			}
		} else if !allowed(r.Method, route, panel == "ssp") {
			if panel == "ssp" {
				http.Error(w, "route", 404)
				return
			}
			protected = false
		}
	}
	clean(r.Header)
	if protected {
		if len(r.Header.Values("Authorization")) > 1 || len(r.Header.Values("Cookie")) > 1 || len(r.Header.Values("Connection")) > 0 && !strings.EqualFold(r.Header.Get("Connection"), "keep-alive") && !strings.EqualFold(r.Header.Get("Connection"), "close") || len(r.Trailer) > 0 {
			http.Error(w, "headers", 400)
			return
		}
		// Old clients can carry validators from another audience or policy revision.
		if r.Method == http.MethodGet {
			r.Header.Del("If-None-Match")
			r.Header.Del("If-Modified-Since")
			r.Header.Set("Cache-Control", "no-cache")
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
		if err != nil {
			http.Error(w, "body", 413)
			return
		}
		if r.Header.Get("Authorization") != "" {
			if values := target.Query(); len(values["auth_data"]) > 1 || (values.Has("auth_data") && values.Get("auth_data") != r.Header.Get("Authorization")) {
				http.Error(w, "credentials", 400)
				return
			}
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		copy := r.Clone(r.Context())
		copy.URL = target
		if sign(copy, ip, kind, iv, body) != nil {
			http.Error(w, "signature unavailable", 503)
			return
		}
		r.Header = copy.Header
	}
	proxy := &httputil.ReverseProxy{Transport: transport, ErrorLog: log.New(io.Discard, "", 0), Rewrite: func(pr *httputil.ProxyRequest) {
		out := pr.Out
		*out.URL = *target
		out.Host = target.Host
		if ip != "" {
			out.Header.Set("X-Real-IP", ip)
			out.Header.Set("X-Forwarded-For", ip)
		}
	}}
	if decrypted {
		proxy.ModifyResponse = func(resp *http.Response) error {
			if pool {
				if resp.StatusCode < 400 && (resp.StatusCode != 200 || resp.Header.Get("X-XB-Pool") != "1") {
					return errors.New("private subscription unavailable")
				}
				resp.Header.Del("X-XB-Pool")
				resp.Header.Del("Location")
				resp.Header.Del("Set-Cookie")
			}
			if protected {
				resp.Header.Set("Cache-Control", "private, no-store")
				resp.Header.Del("ETag")
				resp.Header.Del("Last-Modified")
				if resp.StatusCode == http.StatusNotModified {
					return errors.New("protected response requires fresh content")
				}
			}
			for k := range resp.Header {
				if strings.HasPrefix(strings.ToLower(k), "access-control-") {
					delete(resp.Header, k)
				}
			}
			return nil
		}
	}
	proxy.ServeHTTP(w, r)
}
