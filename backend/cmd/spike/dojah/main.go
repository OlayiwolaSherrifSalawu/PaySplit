// Spike: Dojah SANDBOX — NIN lookup, BVN (full lookup and validate), liveness.
//
// Sandbox test values (docs.dojah.io sandbox page): NIN 70123456789, BVN 22222222222.
//
//	make spike-dojah ARGS="nin -nin 70123456789"
//	make spike-dojah ARGS="bvn-full -bvn 22222222222"
//	make spike-dojah ARGS="bvn-validate -bvn 22222222222 -first John -last Doe -dob 1990-01-01"
//	make spike-dojah ARGS="liveness -image /path/to/selfie.jpg"
//	make spike-dojah ARGS="nin-selfie -nin 70123456789 -image /path/to/selfie.jpg"
//	make spike-dojah ARGS="bvn-selfie -bvn 22222222222 -image /path/to/selfie.jpg"
//
// Note: Dojah no longer sells BVN full lookup to new API customers; BVN
// Validate (name/dob match) is the API option. We test both in sandbox.
package main

import (
	"encoding/base64"
	"flag"
	"fmt"
	"net/url"
	"os"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/cmd/spike/internal/spikehttp"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: dojah <nin|bvn-full|bvn-validate|liveness|nin-selfie|bvn-selfie> [flags]")
		os.Exit(2)
	}
	base := spikehttp.EnvOr("DOJAH_BASE_URL", "https://sandbox.dojah.io")
	// Dojah wants the secret key as-is in Authorization (no "Bearer").
	auth := map[string]string{
		"AppId":         spikehttp.Env("DOJAH_APP_ID"),
		"Authorization": spikehttp.Env("DOJAH_SECRET_KEY"),
	}

	cmd, args := os.Args[1], os.Args[2:]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)

	switch cmd {
	case "nin":
		nin := fs.String("nin", "70123456789", "NIN")
		spikehttp.Must(fs.Parse(args))
		spikehttp.Do("GET", base+"/api/v1/kyc/nin?nin="+url.QueryEscape(*nin), auth, nil)

	case "bvn-full":
		bvn := fs.String("bvn", "22222222222", "BVN")
		spikehttp.Must(fs.Parse(args))
		spikehttp.Do("GET", base+"/api/v1/kyc/bvn/full?bvn="+url.QueryEscape(*bvn), auth, nil)

	case "bvn-validate":
		bvn := fs.String("bvn", "22222222222", "BVN")
		first := fs.String("first", "", "first name to match")
		last := fs.String("last", "", "last name to match")
		dob := fs.String("dob", "", "date of birth yyyy-mm-dd")
		spikehttp.Must(fs.Parse(args))
		q := url.Values{"bvn": {*bvn}}
		if *first != "" {
			q.Set("first_name", *first)
		}
		if *last != "" {
			q.Set("last_name", *last)
		}
		if *dob != "" {
			q.Set("dob", *dob)
		}
		spikehttp.Do("GET", base+"/api/v1/kyc/bvn?"+q.Encode(), auth, nil)

	case "liveness":
		path := fs.String("image", "", "path to a selfie JPEG/PNG")
		spikehttp.Must(fs.Parse(args))
		img, err := os.ReadFile(*path)
		spikehttp.Must(err)
		spikehttp.Do("POST", base+"/api/v1/ml/liveness", auth, map[string]any{
			"image": base64.StdEncoding.EncodeToString(img),
		})

	case "nin-selfie", "bvn-selfie":
		// Face match: is the selfie the same person as the ID record's photo?
		kind := cmd[:3] // "nin" or "bvn"
		id := fs.String(kind, map[string]string{"nin": "70123456789", "bvn": "22222222222"}[kind], kind)
		path := fs.String("image", "", "path to a selfie JPEG")
		spikehttp.Must(fs.Parse(args))
		img, err := os.ReadFile(*path)
		spikehttp.Must(err)
		spikehttp.Do("POST", base+"/api/v1/kyc/"+kind+"/verify", auth, map[string]any{
			kind:           *id,
			"selfie_image": base64.StdEncoding.EncodeToString(img), // raw base64, no data: prefix
		})

	default:
		fmt.Println("unknown command:", cmd)
		os.Exit(2)
	}
}
