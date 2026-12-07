// Package spikehttp is a tiny HTTP helper shared by the throwaway sandbox
// spikes. Spikes exist to learn how providers behave; they are not product code.
package spikehttp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

var client = &http.Client{Timeout: 30 * time.Second}

// Do sends a request with an optional JSON body, prints the status and the
// pretty-printed response, and returns the decoded JSON (nil if not JSON).
// Header values are never printed, because they carry secret keys.
func Do(method, url string, headers map[string]string, body any) (map[string]any, int) {
	return do(method, url, headers, body, true)
}

// DoSilent is Do without printing the response body — for calls whose
// response contains a secret (e.g. a login that returns an access token).
func DoSilent(method, url string, headers map[string]string, body any) (map[string]any, int) {
	return do(method, url, headers, body, false)
}

func do(method, url string, headers map[string]string, body any, printBody bool) (map[string]any, int) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		Must(err)
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, reader)
	Must(err)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	res, err := client.Do(req)
	Must(err)
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)

	fmt.Printf("\n%s %s -> %d\n", method, url, res.StatusCode)
	var out map[string]any
	if !printBody {
		_ = json.Unmarshal(raw, &out)
		return out, res.StatusCode
	}
	if json.Unmarshal(raw, &out) == nil {
		pretty, _ := json.MarshalIndent(out, "", "  ")
		fmt.Println(string(pretty))
	} else {
		fmt.Println(string(raw))
	}
	return out, res.StatusCode
}

// Env returns a required environment variable or exits with a clear message.
func Env(key string) string {
	v := os.Getenv(key)
	if v == "" {
		fmt.Fprintf(os.Stderr, "missing %s — set it in .env (see .env.example)\n", key)
		os.Exit(2)
	}
	return v
}

// EnvOr returns an environment variable or a default.
func EnvOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func Must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
