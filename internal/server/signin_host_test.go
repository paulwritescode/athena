package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// Sign-in works under a local host name such as honeygyde.localhost:3000: the
// server accepts any Host, the origin check compares the Origin with that
// Host, and the session cookie is host-only.
func TestSignInHostLocalName(t *testing.T) {
	f := newAccessFixture(t)
	f.user(t, "hanna")
	const host = "honeygyde.localhost:3000"
	post := func(path, body, origin string, cookie *http.Cookie, csrf string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, f.url+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if csrf != "" {
			req.Header.Set(csrfHeader, csrf)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { resp.Body.Close() })
		return resp
	}
	login := `{"username":"hanna","password":"` + testPassword + `"}`

	if resp := post("/athena.v1.AuthService/Login", login, "http://other.example:3000", nil, ""); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("a foreign Origin got %d, want 403", resp.StatusCode)
	}
	resp := post("/athena.v1.AuthService/Login", login, "http://"+host, nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login on %s got %d", host, resp.StatusCode)
	}
	var cookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == sessionCookieName {
			cookie = c
		}
	}
	if cookie == nil || cookie.Value == "" || !cookie.HttpOnly || cookie.Secure || cookie.Domain != "" {
		t.Fatalf("session cookie = %+v", cookie)
	}
	var body struct {
		Session struct {
			Authenticated bool   `json:"authenticated"`
			CSRFToken     string `json:"csrfToken"`
		} `json:"session"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || !body.Session.Authenticated || body.Session.CSRFToken == "" {
		t.Fatalf("login body = %+v (%v)", body, err)
	}
	if resp := post("/athena.v1.AuthService/GetSession", `{}`, "http://"+host, cookie, body.Session.CSRFToken); resp.StatusCode != http.StatusOK {
		t.Fatalf("session call got %d", resp.StatusCode)
	}
}
