package dojah

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/domain"
)

type livenessResponse struct {
	Entity *struct {
		Liveness *struct {
			Check       *bool    `json:"liveness_check"`
			Probability *float64 `json:"liveness_probability"`
		} `json:"liveness"`
	} `json:"entity"`
}

type verifyResponse struct {
	Entity *struct {
		Selfie *struct {
			Match      *bool    `json:"match"`
			Confidence *float64 `json:"confidence_value"`
		} `json:"selfie_verification"`
	} `json:"entity"`
}

// CheckSelfie makes two calls: passive liveness (is this a live person?),
// then face match against the ID's photo (is it the ID's owner?). If the
// liveness call rejects the image (e.g. no face), the result is "not live",
// which counts as an attempt so the user retakes the photo. A refusal from
// the face-match call is NOT counted: liveness already found a face, so it's
// about the ID record (e.g. no photo on file), which a retake can't fix.
func (c *Client) CheckSelfie(ctx context.Context, t domain.IDType, number string, jpeg []byte) (app.SelfieResult, error) {
	img := base64.StdEncoding.EncodeToString(jpeg) // raw base64: Dojah wants no data: prefix

	var lr livenessResponse
	err := c.do(ctx, http.MethodPost, "/api/v1/ml/liveness", map[string]string{"image": img}, &lr)
	if errors.As(err, new(errNotFound)) {
		return app.SelfieResult{}, nil
	}
	if err != nil {
		return app.SelfieResult{}, err
	}
	if lr.Entity == nil || lr.Entity.Liveness == nil || lr.Entity.Liveness.Check == nil || lr.Entity.Liveness.Probability == nil {
		return app.SelfieResult{}, unavailable("liveness result")
	}
	res := app.SelfieResult{Live: *lr.Entity.Liveness.Check, LivenessProbability: *lr.Entity.Liveness.Probability}

	var vr verifyResponse
	err = c.do(ctx, http.MethodPost, "/api/v1/kyc/"+string(t)+"/verify", map[string]string{string(t): number, "selfie_image": img}, &vr)
	if errors.As(err, new(errNotFound)) {
		return app.SelfieResult{}, fmt.Errorf("%w (dojah refused face match)", app.ErrProviderUnavailable)
	}
	if err != nil {
		return app.SelfieResult{}, err
	}
	if vr.Entity == nil || vr.Entity.Selfie == nil || vr.Entity.Selfie.Match == nil || vr.Entity.Selfie.Confidence == nil {
		return app.SelfieResult{}, unavailable("selfie_verification")
	}
	res.FaceMatch, res.MatchConfidence = *vr.Entity.Selfie.Match, *vr.Entity.Selfie.Confidence
	return res, nil
}
