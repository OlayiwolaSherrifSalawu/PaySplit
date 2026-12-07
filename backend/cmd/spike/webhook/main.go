// Spike: receive Paystack test webhooks locally and verify their signature.
//
// Run:   make spike-webhook            (listens on :9000)
// Then:  cloudflared tunnel --url http://localhost:9000
// and paste the printed https URL into Paystack Dashboard → Settings →
// API Keys & Webhooks → *Test* Webhook URL.
//
// Each event is printed and saved to backend/spike-out/ for the findings doc.
package main

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/cmd/spike/internal/spikehttp"
)

func main() {
	secret := spikehttp.Env("PAYSTACK_SECRET_KEY")
	outDir := "spike-out"
	spikehttp.Must(os.MkdirAll(outDir, 0o700))

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20)) // cap at 1 MiB
		if err != nil {
			http.Error(w, "read error", http.StatusBadRequest)
			return
		}

		// Paystack signs the RAW body: hex(HMAC-SHA512(body, secret key)).
		// We must hash the exact bytes received, before any JSON parsing.
		mac := hmac.New(sha512.New, []byte(secret))
		mac.Write(body)
		expected := hex.EncodeToString(mac.Sum(nil))
		got := r.Header.Get("x-paystack-signature")
		// hmac.Equal compares in constant time, so an attacker can't learn the
		// correct signature byte by byte from response timings.
		valid := hmac.Equal([]byte(expected), []byte(got))

		var evt struct {
			Event string `json:"event"`
		}
		_ = json.Unmarshal(body, &evt)

		name := fmt.Sprintf("%s_%s.json", time.Now().Format("150405.000"), evt.Event)
		_ = os.WriteFile(filepath.Join(outDir, name), body, 0o600)

		log.Printf("event=%q signature_valid=%v bytes=%d saved=%s", evt.Event, valid, len(body), name)
		var pretty map[string]any
		if json.Unmarshal(body, &pretty) == nil {
			b, _ := json.MarshalIndent(pretty, "", "  ")
			fmt.Println(string(b))
		}

		// Always 200 quickly: Paystack retries on non-2xx/timeouts.
		w.WriteHeader(http.StatusOK)
	})

	log.Println("spike webhook receiver listening on :9000")
	log.Fatal(http.ListenAndServe(":9000", nil))
}
