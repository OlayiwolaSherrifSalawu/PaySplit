package dojah

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
)

const secret = "test_sk_SECRET123"

// Response bodies copied from the M2 sandbox spike (images removed).
const (
	ninLookup = `{"entity":{"first_name":"John","last_name":"Musa","middle_name":"Doe","date_of_birth":"1982-01-01","gender":"Male","photo":"/9j/xx"}}`
	bvnFlags  = `{"entity":{"bvn":"22222222222","first_name":{"confidence_value":100,"status":true},"last_name":{"confidence_value":0,"status":false},"date_of_birth":{"status":true}}}`
	liveness  = `{"entity":{"face":{"confidence":99.9},"liveness":{"liveness_check":true,"liveness_probability":98}}}`
	ninSelfie = `{"entity":{"first_name":"John","last_name":"Doe","date_of_birth":"1993-05-06","image":"/9j/xx","selfie_verification":{"confidence_value":99.90354919433594,"match":true}}}`
)

var born = time.Date(1982, 1, 1, 0, 0, 0, 0, time.UTC)

// server answers by path; it records the last request's headers and query.
func server(t *testing.T, routes map[string]func(w http.ResponseWriter, r *http.Request)) (*Client, *http.Request) {
	t.Helper()
	last := &http.Request{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*last = *r.Clone(context.Background())
		h, ok := routes[r.URL.Path]
		if !ok {
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(500)
			return
		}
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL, "app-id-1", secret), last
}

func reply(status int, body string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status); _, _ = w.Write([]byte(body)) }
}

func TestNINLookupMatch(t *testing.T) {
	c, _ := server(t, map[string]func(http.ResponseWriter, *http.Request){"/api/v1/kyc/nin": reply(200, ninLookup)})
	got, err := c.VerifyIdentity(context.Background(), domain.IDTypeNIN, "70123456789", "john", "MUSA", born)
	want := app.IdentityResult{Found: true, FirstNameMatch: true, LastNameMatch: true, DOBMatch: true}
	if err != nil || got != want {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestNINLookupMismatchDOB(t *testing.T) {
	c, _ := server(t, map[string]func(http.ResponseWriter, *http.Request){"/api/v1/kyc/nin": reply(200, ninLookup)})
	got, err := c.VerifyIdentity(context.Background(), domain.IDTypeNIN, "70123456789", "John", "Musa", born.AddDate(1, 0, 0))
	if err != nil || !got.Found || got.DOBMatch {
		t.Fatalf("got %+v, %v; want DOBMatch=false", got, err)
	}
}

func TestParseDojahDate(t *testing.T) {
	for in, want := range map[string]string{"1982-01-01": "1982-01-01", "28-Jun-2000": "2000-06-28"} {
		got, err := parseDojahDate(in)
		if err != nil || got.Format("2006-01-02") != want {
			t.Errorf("parseDojahDate(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := parseDojahDate("June 2000"); err == nil {
		t.Error("garbage date accepted")
	}
}

func TestBVNValidateFlags(t *testing.T) {
	c, last := server(t, map[string]func(http.ResponseWriter, *http.Request){"/api/v1/kyc/bvn": reply(200, bvnFlags)})
	got, err := c.VerifyIdentity(context.Background(), domain.IDTypeBVN, "22222222222", "John", "Musa", born)
	want := app.IdentityResult{Found: true, FirstNameMatch: true, LastNameMatch: false, DOBMatch: true}
	if err != nil || got != want {
		t.Fatalf("got %+v, %v", got, err)
	}
	q := last.URL.Query()
	if q.Get("bvn") != "22222222222" || q.Get("first_name") != "John" || q.Get("last_name") != "Musa" || q.Get("dob") != "1982-01-01" {
		t.Fatalf("query = %v", q)
	}
}

func TestSendsAuthHeaders(t *testing.T) {
	c, last := server(t, map[string]func(http.ResponseWriter, *http.Request){"/api/v1/kyc/nin": reply(200, ninLookup)})
	_, _ = c.VerifyIdentity(context.Background(), domain.IDTypeNIN, "70123456789", "John", "Musa", born)
	if last.Header.Get("AppId") != "app-id-1" || last.Header.Get("Authorization") != secret {
		t.Fatalf("headers = %v", last.Header)
	}
}

func TestSelfiePass(t *testing.T) {
	c, last := server(t, map[string]func(http.ResponseWriter, *http.Request){
		"/api/v1/ml/liveness":    reply(200, liveness),
		"/api/v1/kyc/nin/verify": reply(200, ninSelfie),
	})
	got, err := c.CheckSelfie(context.Background(), domain.IDTypeNIN, "70123456789", []byte{0xFF, 0xD8, 0xFF})
	want := app.SelfieResult{Live: true, LivenessProbability: 98, FaceMatch: true, MatchConfidence: 99.90354919433594}
	if err != nil || got != want {
		t.Fatalf("got %+v, %v", got, err)
	}
	if last.URL.Path != "/api/v1/kyc/nin/verify" || last.Method != http.MethodPost {
		t.Fatalf("last call = %s %s", last.Method, last.URL.Path)
	}
}

// Review Focus #1: a 200 with missing fields must never become a pass.
func TestSelfieMissingFieldsIsError(t *testing.T) {
	for name, routes := range map[string]map[string]func(http.ResponseWriter, *http.Request){
		"liveness entity empty": {"/api/v1/ml/liveness": reply(200, `{"entity":{}}`)},
		"liveness entity null":  {"/api/v1/ml/liveness": reply(200, `{"entity":null}`)},
		"no selfie_verification": {
			"/api/v1/ml/liveness":    reply(200, liveness),
			"/api/v1/kyc/nin/verify": reply(200, `{"entity":{"first_name":"John"}}`),
		},
		"not json": {"/api/v1/ml/liveness": reply(200, `<html>`)},
	} {
		c, _ := server(t, routes)
		if _, err := c.CheckSelfie(context.Background(), domain.IDTypeNIN, "70123456789", []byte{0xFF}); !errors.Is(err, app.ErrProviderUnavailable) {
			t.Errorf("%s: err = %v, want ErrProviderUnavailable", name, err)
		}
	}
	c, _ := server(t, map[string]func(http.ResponseWriter, *http.Request){"/api/v1/kyc/nin": reply(200, `{"entity":{"first_name":"John"}}`)})
	if _, err := c.VerifyIdentity(context.Background(), domain.IDTypeNIN, "70123456789", "John", "Musa", born); !errors.Is(err, app.ErrProviderUnavailable) {
		t.Errorf("NIN record without last name/DOB: err = %v", err)
	}
}

// Review Focus #2: "no such ID" is the user's problem (counted); auth, quota
// and outages are ours (never counted).
func TestLookupNotFound(t *testing.T) {
	for _, status := range []int{400, 404} {
		c, _ := server(t, map[string]func(http.ResponseWriter, *http.Request){"/api/v1/kyc/nin": reply(status, `{"error":"NIN not found"}`)})
		got, err := c.VerifyIdentity(context.Background(), domain.IDTypeNIN, "70123456789", "John", "Musa", born)
		if err != nil || got.Found {
			t.Errorf("%d: got %+v, %v; want Found=false, nil", status, got, err)
		}
	}
}

func TestSelfieRejectedImageCountsAsNotLive(t *testing.T) {
	c, _ := server(t, map[string]func(http.ResponseWriter, *http.Request){"/api/v1/ml/liveness": reply(400, `{"error":"no face detected"}`)})
	got, err := c.CheckSelfie(context.Background(), domain.IDTypeNIN, "70123456789", []byte{0xFF})
	if err != nil || got.Live {
		t.Fatalf("got %+v, %v; want Live=false, nil", got, err)
	}
}

func TestAuthAndServerErrors(t *testing.T) {
	for _, status := range []int{401, 403, 429, 500, 503} {
		c, _ := server(t, map[string]func(http.ResponseWriter, *http.Request){"/api/v1/kyc/nin": reply(status, `{"error":"x"}`)})
		_, err := c.VerifyIdentity(context.Background(), domain.IDTypeNIN, "70123456789", "John", "Musa", born)
		if !errors.Is(err, app.ErrProviderUnavailable) || strings.Contains(err.Error(), secret) {
			t.Errorf("%d: err = %v", status, err)
		}
	}
	c, _ := server(t, map[string]func(http.ResponseWriter, *http.Request){"/api/v1/kyc/nin": func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(200 * time.Millisecond)
	}})
	c.HTTP.Timeout = 50 * time.Millisecond
	_, err := c.VerifyIdentity(context.Background(), domain.IDTypeNIN, "70123456789", "John", "Musa", born)
	if !errors.Is(err, app.ErrProviderUnavailable) || strings.Contains(err.Error(), secret) {
		t.Errorf("timeout: err = %v", err)
	}
}

// A 4xx only counts against the user when it is Dojah's own JSON refusal.
// A 404 HTML page (wrong DOJAH_BASE_URL, a proxy) must not burn attempts
// and permanently reject every user.
func TestNonDojah4xxIsProviderError(t *testing.T) {
	for name, h := range map[string]func(http.ResponseWriter, *http.Request){
		"html 404":            reply(404, `<html>Not Found</html>`),
		"empty 400":           reply(400, ``),
		"json no error field": reply(404, `{"message":"route not found"}`),
	} {
		c, _ := server(t, map[string]func(http.ResponseWriter, *http.Request){"/api/v1/kyc/nin": h})
		_, err := c.VerifyIdentity(context.Background(), domain.IDTypeNIN, "70123456789", "John", "Musa", born)
		if !errors.Is(err, app.ErrProviderUnavailable) {
			t.Errorf("%s: err = %v, want ErrProviderUnavailable", name, err)
		}
	}
}

// Liveness already passed, so the photo has a face. A refusal from the
// face-match call is about the ID record (e.g. no photo on file), which
// the user can't fix by retaking: not a counted face_mismatch.
func TestSelfieVerifyRefusedIsProviderError(t *testing.T) {
	c, _ := server(t, map[string]func(http.ResponseWriter, *http.Request){
		"/api/v1/ml/liveness":    reply(200, liveness),
		"/api/v1/kyc/nin/verify": reply(400, `{"error":"no image on record"}`),
	})
	_, err := c.CheckSelfie(context.Background(), domain.IDTypeNIN, "70123456789", []byte{0xFF})
	if !errors.Is(err, app.ErrProviderUnavailable) {
		t.Fatalf("err = %v, want ErrProviderUnavailable", err)
	}
}
