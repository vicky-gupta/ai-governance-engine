package pipeline

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/vicky-gupta/ai-governance-engine/internal/apierr"
	"github.com/vicky-gupta/ai-governance-engine/internal/audit"
	"github.com/vicky-gupta/ai-governance-engine/internal/auth"
	"github.com/vicky-gupta/ai-governance-engine/internal/explain"
)

// Recorder writes audit entries. audit.Store implements it; tests use a fake.
type Recorder interface {
	Record(ctx context.Context, e audit.Entry) error
}

type providerKey struct{}

// ProviderFrom returns the provider the pipeline chose for this request.
// The proxy router uses it to decide where to send the request.
func ProviderFrom(r *http.Request) string {
	p, _ := r.Context().Value(providerKey{}).(string)
	return p
}

type requestIDKey struct{}
type requestKey struct{}

// HeldRequest describes a held request for the reviewer: the messages as
// the model would have seen them, with personal data already replaced.
func HeldRequest(req *Request, reason string) Held {
	h := Held{
		RequestID:   req.ID,
		SystemID:    req.System.ID,
		SystemName:  req.System.Name,
		Model:       req.Model,
		Reason:      reason,
		RequestHash: req.BodyHash,
	}
	for _, m := range req.Messages {
		h.Messages = append(h.Messages, HeldMessage{Role: m.Role(), Text: m.Text()})
	}
	return h
}

// RequestIDFrom returns the gateway's ID for this request, the same one
// that is in the audit log and the X-Request-ID header.
func RequestIDFrom(r *http.Request) string {
	id, _ := r.Context().Value(requestIDKey{}).(string)
	return id
}

// WithRequest stores the checked request in ctx.
func WithRequest(ctx context.Context, req *Request) context.Context {
	return context.WithValue(ctx, requestKey{}, req)
}

// RequestFrom returns the request as the pipeline saw it, after all
// changes. Response checks use it to know who asked for what.
func RequestFrom(r *http.Request) (*Request, bool) {
	req, ok := r.Context().Value(requestKey{}).(*Request)
	return req, ok
}

// maxBodyBytes limits request size. Chat requests with long histories can
// be large, but 10 MB is far beyond any normal one.
const maxBodyBytes = 10 << 20

// Middleware runs the pipeline on every chat request before it reaches
// the proxy, and records every decision in the audit log. It must sit
//
// approvals may be nil: then a held request is simply refused.
func Middleware(p *Pipeline, rec Recorder, approvals Approvals, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sys, ok := auth.SystemFrom(r.Context())
			if !ok {
				// Wiring mistake: auth didn't run first. Fail closed.
				log.Error("pipeline: no AI system in request context")
				apierr.Write(w, http.StatusInternalServerError, "gateway_error", "internal error")
				return
			}

			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
			if err != nil {
				var tooBig *http.MaxBytesError
				if errors.As(err, &tooBig) {
					apierr.Write(w, http.StatusRequestEntityTooLarge, "invalid_request_error", "request body too large")
					return
				}
				apierr.Write(w, http.StatusBadRequest, "invalid_request_error", "could not read request body")
				return
			}

			req, err := ParseRequest(body)
			if err != nil {
				apierr.Write(w, http.StatusBadRequest, "invalid_request_error", err.Error())
				return
			}
			req.System = sys
			// Created before the checks run, so a check that stores data
			// (like the PII vault) can link it to this request.
			requestID := newRequestID()
			req.ID = requestID
			req.BodyHash = audit.HashBytes(body)

			res := p.Run(r.Context(), req)

			// A held request either opens an approval, or, sent again with
			// an approval ID, uses one.
			var approvalID string
			var approvalErr error
			approved := false
			if res.Action == Hold && approvals != nil {
				if id := r.Header.Get(ApprovalHeader); id != "" {
					reviewer, err := approvals.Use(r.Context(), id, sys.ID, req.BodyHash, requestID)
					if err == nil {
						approved = true
						res.Reason = fmt.Sprintf("approved by %s (approval %s); held because: %s", reviewer, id, res.Reason)
						res.Action, res.Check = Allow, "approval"
					} else {
						approvalErr = err
						res.Reason = fmt.Sprintf("%s (approval %s can't be used: %v)", res.Reason, id, err)
					}
				} else {
					id, err := approvals.Open(r.Context(), HeldRequest(req, res.Reason))
					if err != nil {
						log.Error("could not open an approval", "request_id", requestID, "error", err)
						apierr.Write(w, http.StatusServiceUnavailable, "gateway_error",
							"approval workflow unavailable; request not processed")
						return
					}
					approvalID = id
					res.Reason = fmt.Sprintf("%s (approval %s)", res.Reason, id)
				}
			}
			w.Header().Set("X-Request-ID", requestID)
			w.Header().Set("X-Aigov-Decision", string(res.Action))
			log.Info("decision",
				"request_id", requestID,
				"ai_system", sys.Name,
				"action", res.Action,
				"check", res.Check,
				"reason", res.Reason,
				"trace", res.Trace,
			)

			// What gets forwarded: the original bytes, or the modified request.
			// An approved request goes out as the checks left it (for example
			// with the policy's max_tokens cap).
			forward := body
			if res.Action == Modify || approved {
				forward, err = req.Encode()
				if err != nil {
					log.Error("pipeline: re-encoding request failed", "error", err)
					apierr.Write(w, http.StatusInternalServerError, "gateway_error", "internal error")
					return
				}
			}

			trace, _ := json.Marshal(res.Trace)
			entry := audit.Entry{
				RequestID:     requestID,
				SystemID:      sys.ID,
				SystemName:    sys.Name,
				Model:         req.Model,
				Provider:      req.Provider,
				Region:        req.Region,
				Action:        string(res.Action),
				Check:         res.Check,
				Reason:        res.Reason,
				Trace:         trace,
				RequestHash:   req.BodyHash,
				PolicyVersion: req.PolicyVersion,
			}
			if res.Action == Allow || res.Action == Modify {
				entry.ForwardedHash = audit.HashBytes(forward)
			}

			// No record, no request: if the decision can't be written down,
			// the request is refused rather than handled without a trace.
			if err := rec.Record(r.Context(), entry); err != nil {
				log.Error("audit write failed", "request_id", requestID, "error", err)
				apierr.Write(w, http.StatusServiceUnavailable, "gateway_error",
					"audit log unavailable; request not processed")
				return
			}
			explainRequest(r.Context(), req, res, approved)

			switch res.Action {
			case Block:
				apierr.Write(w, http.StatusForbidden, "policy_violation",
					"blocked by "+res.Check+": "+res.Reason)
				return
			case Hold:
				msg := "held for human review by " + res.Check + ": " + res.Reason
				switch {
				case approvalErr != nil:
					apierr.Write(w, http.StatusForbidden, "approval_invalid", msg)
				case approvalID != "":
					w.Header().Set("X-Aigov-Approval-Id", approvalID)
					apierr.Write(w, http.StatusForbidden, "approval_required", msg+
						". Once a reviewer approves it, send the same request again with the header "+
						ApprovalHeader+": "+approvalID)
				default:
					apierr.Write(w, http.StatusForbidden, "approval_required", msg)
				}
				return
			}

			// The body was consumed above, so give the next handler a fresh
			// reader over the (possibly modified) bytes.
			r.Body = io.NopCloser(bytes.NewReader(forward))
			ctx := context.WithValue(r.Context(), providerKey{}, req.Provider)
			ctx = context.WithValue(ctx, requestIDKey{}, requestID)
			ctx = WithRequest(ctx, req)
			r = r.WithContext(ctx)
			r.Body = io.NopCloser(bytes.NewReader(forward))
			r.ContentLength = int64(len(forward))
			r.Header.Set("Content-Length", strconv.Itoa(len(forward)))
			next.ServeHTTP(w, r)
		})
	}
}

// explainRequest hands the request checks' outcome to the playground's
// explanation, if one is being collected: the messages as the model
// receives them (redacted), each check, and the decision.
func explainRequest(ctx context.Context, req *Request, res Result, approved bool) {
	c := explain.From(ctx)
	if c == nil {
		return
	}
	steps := make([]explain.Step, len(res.Trace))
	redacted := false
	for i, s := range res.Trace {
		steps[i] = explain.Step{Stage: "request", Check: s.Check, Action: string(s.Action), Reason: s.Reason,
			DurationMS: float64(s.Duration.Microseconds()) / 1000}
		redacted = redacted || s.Check == "pii_redaction"
	}
	// Only text that went through redaction. A request stopped before it
	// (say, by the model policy) still holds the original personal data.
	var messages []explain.Message
	if redacted {
		for _, m := range req.Messages {
			messages = append(messages, explain.Message{Role: m.Role(), Text: m.Text()})
		}
	}
	c.Request(req.ID, req.Model, req.Provider, req.Region, messages, steps)
	check := res.Check
	if check == "" {
		check = "pipeline" // allowed or modified: no single check decided
	}
	c.Decide("request", check, string(res.Action), res.Reason, true)
	if res.Action == Allow || res.Action == Modify || approved {
		c.Forwarded()
	}
}

// newRequestID returns a random ID that links a response to its audit
// entry. Callers see it in the X-Request-ID response header.
func newRequestID() string {
	b := make([]byte, 12)
	rand.Read(b)
	return hex.EncodeToString(b)
}
