package main

// auth.go — minimal passkey/WebAuthn authentication for akvarelo.
//
// Single-user design: the first visitor registers a passkey; all subsequent
// visits require authentication. Credentials are stored in .akvarelo-auth.json.
// Sessions are signed cookies (random token) with a 24-hour expiry.
//
// HOW TO INTEGRATE (add to main.go in serve()):
//
//   // At the top of serve(), before registering any http.HandleFuncs, add:
//   if err := initAuth(baseDir); err != nil {
//       log.Fatalf("auth init: %v", err)
//   }
//
//   // Wrap the mux with auth middleware (replace log.Fatal at the end):
//   addr := fmt.Sprintf(":%d", port)
//   fmt.Printf("Preview server: http://localhost%s\n", addr)
//   log.Fatal(http.ListenAndServe(addr, authMiddleware(http.DefaultServeMux)))
//
// The two lines above replace the existing log.Fatal(http.ListenAndServe(addr, nil)) call.

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/go-webauthn/webauthn/webauthn"
)

var waa *webauthn.WebAuthn

const sessionCookieName = "akvarelo_session"
const waaSessionKey = "waa_ceremony"

// basePath is the URL prefix when running behind a reverse proxy (e.g. "/akvarelo")
var basePath = os.Getenv("AKVARELO_BASE_PATH") // e.g. "/akvarelo"

func authPath(p string) string {
	return basePath + p
}

// initAuth initialises the WebAuthn instance and loads stored credentials.
// baseDir is the working directory of the server (used for config).
// port is the HTTP port the server listens on (used to build the default origin).
func initAuth(baseDir string, port ...int) error {
	if err := store.load(); err != nil {
		return fmt.Errorf("loading auth store: %w", err)
	}

	// Derive RPID from environment or default to localhost.
	rpID := os.Getenv("AKVARELO_RPID")
	if rpID == "" {
		rpID = "localhost"
	}
	rpOrigin := os.Getenv("AKVARELO_ORIGIN")
	if rpOrigin == "" {
		p := 8080
		if len(port) > 0 {
			p = port[0]
		}
		rpOrigin = fmt.Sprintf("http://localhost:%d", p)
	}

	var err error
	waa, err = webauthn.New(&webauthn.Config{
		RPDisplayName: "Akvarelo",
		RPID:          rpID,
		RPOrigins:     []string{rpOrigin},
	})
	if err != nil {
		return fmt.Errorf("webauthn config: %w", err)
	}

	// Pre-create the user ID so it's stable before the first request.
	store.getOrCreateUserID()
	if err := store.save(); err != nil {
		log.Printf("auth: warning: could not persist user ID: %v", err)
	}

	// Register auth routes on the default mux.
	http.HandleFunc("/auth/register", handleRegisterPage)
	http.HandleFunc("/auth/register/begin", handleRegisterBegin)
	http.HandleFunc("/auth/register/finish", handleRegisterFinish)
	http.HandleFunc("/auth/login", handleLoginPage)
	http.HandleFunc("/auth/login/begin", handleLoginBegin)
	http.HandleFunc("/auth/login/finish", handleLoginFinish)
	http.HandleFunc("/auth/logout", handleLogout)

	return nil
}

// authMiddleware wraps an http.Handler and requires a valid session cookie
// for all paths except /auth/*.
func authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/auth/") {
			next.ServeHTTP(w, r)
			return
		}

		cookie, err := r.Cookie(sessionCookieName)
		if err == nil && store.validSession(cookie.Value) {
			next.ServeHTTP(w, r)
			return
		}

		// Redirect to registration if no credentials exist yet, else login.
		if !store.hasCredentials() {
			http.Redirect(w, r, authPath("/auth/register"), http.StatusFound)
		} else {
			http.Redirect(w, r, authPath("/auth/login"), http.StatusFound)
		}
	})
}

// --- Registration ---

func handleRegisterPage(w http.ResponseWriter, r *http.Request) {
	if store.hasCredentials() {
		// Already registered; show login instead.
		http.Redirect(w, r, authPath("/auth/login"), http.StatusFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<script>window.AKVARELO_BASE=%q;</script>`, basePath)
	fmt.Fprint(w, registerHTML)
}

func handleRegisterBegin(w http.ResponseWriter, r *http.Request) {
	if store.hasCredentials() {
		http.Error(w, "already registered", http.StatusForbidden)
		return
	}

	user := akvareloUser{}
	creation, sessionData, err := waa.BeginRegistration(user)
	if err != nil {
		http.Error(w, "begin registration failed: "+err.Error(), http.StatusInternalServerError)
		return
	}

	store.setWaaSession(waaSessionKey+"_reg", *sessionData)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(creation)
}

func handleRegisterFinish(w http.ResponseWriter, r *http.Request) {
	sd, ok := store.getWaaSession(waaSessionKey + "_reg")
	if !ok {
		http.Error(w, "no registration session", http.StatusBadRequest)
		return
	}
	store.deleteWaaSession(waaSessionKey + "_reg")
	// Re-check: a registration begun before the owner registered must
	// not be finishable afterwards (single-user design).
	if store.hasCredentials() {
		http.Error(w, "already registered", http.StatusForbidden)
		return
	}

	user := akvareloUser{}
	cred, err := waa.FinishRegistration(user, sd, r)
	if err != nil {
		http.Error(w, "finish registration failed: "+err.Error(), http.StatusBadRequest)
		return
	}

	if err := store.addCredential(cred); err != nil {
		http.Error(w, "saving credential: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Issue a session immediately after registration.
	token, err := store.createSession()
	if err != nil {
		http.Error(w, "session error", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	w.Header().Set("Content-Type", "application/json")
	fmt.Fprint(w, `{"ok":true}`)
}

// --- Login ---

func handleLoginPage(w http.ResponseWriter, r *http.Request) {
	if !store.hasCredentials() {
		http.Redirect(w, r, authPath("/auth/register"), http.StatusFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<script>window.AKVARELO_BASE=%q;</script>`, basePath)
	fmt.Fprint(w, loginHTML)
}

func handleLoginBegin(w http.ResponseWriter, r *http.Request) {
	user := akvareloUser{}
	assertion, sessionData, err := waa.BeginLogin(user)
	if err != nil {
		http.Error(w, "begin login failed: "+err.Error(), http.StatusInternalServerError)
		return
	}

	store.setWaaSession(waaSessionKey+"_login", *sessionData)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(assertion)
}

func handleLoginFinish(w http.ResponseWriter, r *http.Request) {
	sd, ok := store.getWaaSession(waaSessionKey + "_login")
	if !ok {
		http.Error(w, "no login session", http.StatusBadRequest)
		return
	}
	store.deleteWaaSession(waaSessionKey + "_login")

	user := akvareloUser{}
	cred, err := waa.FinishLogin(user, sd, r)
	if err != nil {
		http.Error(w, "finish login failed: "+err.Error(), http.StatusUnauthorized)
		return
	}

	// Persist updated sign counter.
	if err := store.updateCredential(cred); err != nil {
		log.Printf("auth: warning: could not update credential: %v", err)
	}

	token, err := store.createSession()
	if err != nil {
		http.Error(w, "session error", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	w.Header().Set("Content-Type", "application/json")
	fmt.Fprint(w, `{"ok":true}`)
}

// --- Logout ---

func handleLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		store.deleteSession(cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:   sessionCookieName,
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})
	http.Redirect(w, r, authPath("/auth/login"), http.StatusFound)
}

// --- Inline HTML pages ---

const registerHTML = `<!DOCTYPE html>
<html lang="eo">
<head>
<meta charset="utf-8">
<title>Registriĝo — Akvarelo</title>
<style>
  body { background: #1a1a1a; color: #eee; font-family: sans-serif;
         display: flex; align-items: center; justify-content: center; min-height: 100vh; margin: 0; }
  .box { background: #252525; border: 1px solid #444; border-radius: 8px;
         padding: 2rem 2.5rem; max-width: 380px; width: 100%; text-align: center; }
  h1 { font-size: 1.3rem; margin-bottom: 0.5rem; }
  p  { color: #aaa; font-size: 0.9rem; margin-bottom: 1.5rem; }
  button { background: #3a7bd5; color: #fff; border: none; border-radius: 5px;
           padding: 0.6rem 1.4rem; font-size: 1rem; cursor: pointer; }
  button:hover { background: #2e67be; }
  #msg { margin-top: 1rem; font-size: 0.9rem; color: #f88; }
</style>
</head>
<body>
<div class="box">
  <h1>Akvarelo</h1>
  <p>Bonvenon. Registru ensalutŝlosilon por protekti ĉi tiun ilon.</p>
  <button id="btn">Registri ensalutŝlosilon</button>
  <div id="msg"></div>
</div>
<script>
const msg = document.getElementById('msg');

async function register() {
  try {
    const beginRes = await fetch((window.AKVARELO_BASE||'')+'/auth/register/begin', { method: 'POST' });
    if (!beginRes.ok) { msg.textContent = await beginRes.text(); return; }
    const opts = await beginRes.json();

    // Convert base64url → ArrayBuffer where needed.
    opts.publicKey.challenge = base64url(opts.publicKey.challenge);
    opts.publicKey.user.id  = base64url(opts.publicKey.user.id);
    if (opts.publicKey.excludeCredentials) {
      opts.publicKey.excludeCredentials = opts.publicKey.excludeCredentials.map(c => ({
        ...c, id: base64url(c.id)
      }));
    }

    const cred = await navigator.credentials.create({ publicKey: opts.publicKey });

    const finishRes = await fetch((window.AKVARELO_BASE||'')+'/auth/register/finish', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(credToJSON(cred))
    });
    if (finishRes.ok) {
      window.location.href = (window.AKVARELO_BASE||'') + '/';
    } else {
      msg.textContent = await finishRes.text();
    }
  } catch (e) {
    msg.textContent = 'Eraro: ' + e.message;
  }
}

document.getElementById('btn').onclick = register;

function base64url(val) {
  if (val instanceof ArrayBuffer) return val;
  const str = atob(val.replace(/-/g, '+').replace(/_/g, '/'));
  const buf = new Uint8Array(str.length);
  for (let i = 0; i < str.length; i++) buf[i] = str.charCodeAt(i);
  return buf.buffer;
}

function ab2b64(buf) {
  return btoa(String.fromCharCode(...new Uint8Array(buf)))
    .replace(/\+/g, '-').replace(/\//g, '_').replace(/=/g, '');
}

function credToJSON(cred) {
  return {
    id: cred.id,
    rawId: ab2b64(cred.rawId),
    type: cred.type,
    response: {
      attestationObject: ab2b64(cred.response.attestationObject),
      clientDataJSON:    ab2b64(cred.response.clientDataJSON),
    },
  };
}
</script>
</body>
</html>`

const loginHTML = `<!DOCTYPE html>
<html lang="eo">
<head>
<meta charset="utf-8">
<title>Ensaluto — Akvarelo</title>
<style>
  body { background: #1a1a1a; color: #eee; font-family: sans-serif;
         display: flex; align-items: center; justify-content: center; min-height: 100vh; margin: 0; }
  .box { background: #252525; border: 1px solid #444; border-radius: 8px;
         padding: 2rem 2.5rem; max-width: 380px; width: 100%; text-align: center; }
  h1 { font-size: 1.3rem; margin-bottom: 0.5rem; }
  p  { color: #aaa; font-size: 0.9rem; margin-bottom: 1.5rem; }
  button { background: #3a7bd5; color: #fff; border: none; border-radius: 5px;
           padding: 0.6rem 1.4rem; font-size: 1rem; cursor: pointer; }
  button:hover { background: #2e67be; }
  #msg { margin-top: 1rem; font-size: 0.9rem; color: #f88; }
</style>
</head>
<body>
<div class="box">
  <h1>Akvarelo</h1>
  <p>Ensalutu per via ensalutŝlosilo por daŭrigi.</p>
  <button id="btn">Ensaluti</button>
  <div id="msg"></div>
</div>
<script>
const msg = document.getElementById('msg');

async function login() {
  try {
    const beginRes = await fetch((window.AKVARELO_BASE||'')+'/auth/login/begin', { method: 'POST' });
    if (!beginRes.ok) { msg.textContent = await beginRes.text(); return; }
    const opts = await beginRes.json();

    opts.publicKey.challenge = base64url(opts.publicKey.challenge);
    if (opts.publicKey.allowCredentials) {
      opts.publicKey.allowCredentials = opts.publicKey.allowCredentials.map(c => ({
        ...c, id: base64url(c.id)
      }));
    }

    const cred = await navigator.credentials.get({ publicKey: opts.publicKey });

    const finishRes = await fetch((window.AKVARELO_BASE||'')+'/auth/login/finish', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(assertionToJSON(cred))
    });
    if (finishRes.ok) {
      window.location.href = (window.AKVARELO_BASE||'') + '/';
    } else {
      msg.textContent = await finishRes.text();
    }
  } catch (e) {
    msg.textContent = 'Eraro: ' + e.message;
  }
}

document.getElementById('btn').onclick = login;

function base64url(val) {
  if (val instanceof ArrayBuffer) return val;
  const str = atob(val.replace(/-/g, '+').replace(/_/g, '/'));
  const buf = new Uint8Array(str.length);
  for (let i = 0; i < str.length; i++) buf[i] = str.charCodeAt(i);
  return buf.buffer;
}

function ab2b64(buf) {
  return btoa(String.fromCharCode(...new Uint8Array(buf)))
    .replace(/\+/g, '-').replace(/\//g, '_').replace(/=/g, '');
}

function assertionToJSON(cred) {
  return {
    id: cred.id,
    rawId: ab2b64(cred.rawId),
    type: cred.type,
    response: {
      authenticatorData: ab2b64(cred.response.authenticatorData),
      clientDataJSON:    ab2b64(cred.response.clientDataJSON),
      signature:         ab2b64(cred.response.signature),
      userHandle: cred.response.userHandle ? ab2b64(cred.response.userHandle) : null,
    },
  };
}
</script>
</body>
</html>`
