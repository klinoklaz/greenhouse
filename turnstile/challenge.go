package turnstile

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/klinoklaz/greenhouse/config"
	"github.com/klinoklaz/greenhouse/util"
)

//go:embed challenge.html
var htmlTpl []byte

var (
	html        atomic.Pointer[[]byte]
	secret      []byte
	tokenName   string
	sessionName string
)

func init() {
	secret = make([]byte, 32)
	rand.Read(secret)
	// obfuscate cookie names to disrupt machine learning
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("gh_cf_turnstile_tk"))
	b := mac.Sum(nil)
	tokenName = base64.URLEncoding.EncodeToString(b)[:16]
	mac.Reset()
	mac.Write([]byte("gh_challenge_free_session"))
	b = mac.Sum(nil)
	sessionName = base64.URLEncoding.EncodeToString(b)[:16]
}

func Init() {
	if t := config.Turnstile(); t.ChallengePage != "" {
		content, _ := os.ReadFile(t.ChallengePage)
		html.Store(&content)
	} else {
		content := bytes.Replace(htmlTpl,
			[]byte("__SITE_KEY__"), []byte(t.SiteKey), 1)
		content = bytes.Replace(content,
			[]byte("__TOKEN_NAME__"), []byte(tokenName), 1)
		html.Store(&content)
	}
}

func showChallenge(w http.ResponseWriter) error {
	w.WriteHeader(http.StatusUnauthorized)
	_, err := w.Write(*html.Load())
	return err
}

func newSessionCookie() string {
	var val [8 + 16 + 32]byte // timestamp + uuid + signature
	binary.Encode(val[:8], binary.BigEndian, time.Now().Unix())
	id := uuid.New()
	copy(val[8:24], id[:])
	mac := hmac.New(sha256.New, secret)
	mac.Write(val[:24])
	mac.Sum(val[:24])
	return base64.StdEncoding.EncodeToString(val[:])
}

func checkSessionCookie(val string, ttl time.Duration) bool {
	buf, err := base64.StdEncoding.DecodeString(val)
	if err != nil {
		return false
	}
	if len(buf) != 8+16+32 {
		return false
	}
	var ts int64
	binary.Decode(buf[:8], binary.BigEndian, &ts)
	if time.Since(time.Unix(ts, 0)) > ttl {
		return false // expired
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(buf[:24])
	if !hmac.Equal(mac.Sum(nil), buf[24:]) {
		return false // invalid signature
	}
	return true
}

func Has3rdPartyCookie(r *http.Request) bool {
	for _, c := range r.Cookies() {
		if c.Name != sessionName && c.Name != tokenName {
			return true
		}
	}
	return false
}

func HasSessionCookie(r *http.Request) bool {
	_, err := r.Cookie(sessionName)
	return err == nil
}

func ChallengeHTTP(w http.ResponseWriter, r *http.Request) (
	abort bool, err error) {
	tConfig := config.Turnstile()
	if !tConfig.Enabled() {
		return false, nil
	}
	defer func() {
		if err != nil {
			err = fmt.Errorf("turnstile challenge: %w", err)
		}
	}()

	session, err := r.Cookie(sessionName)
	if err == nil && checkSessionCookie(
		session.Value, tConfig.SessionTTL.Val) {
		return false, nil
	}

	token, err := r.Cookie(tokenName)
	// show challenge page
	if err != nil {
		return true, showChallenge(w)
	}

	// validate token
	err = verify(token.Value, util.GetRealIP(r))
	if err != nil {
		return true, errors.Join(err, showChallenge(w))
	}
	// clear token, issue session cookie
	token.MaxAge = -1
	token.Path = "/"
	token.Value = ""
	session = &http.Cookie{
		Path:   "/",
		Name:   sessionName,
		Value:  newSessionCookie(),
		Domain: r.Host,
		MaxAge: int(tConfig.SessionTTL.Val.Seconds()),
	}
	w.Header().Add("Set-Cookie", token.String())
	w.Header().Add("Set-Cookie", session.String())
	return false, nil
}
