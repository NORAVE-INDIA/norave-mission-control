// Package httpapi holds the HTTP layer: router, middleware chain, the error
// envelope and JSON helpers. Domain packages register their routes here.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
)

// MaxBodyBytes is the largest request body any endpoint accepts.
const MaxBodyBytes = 1 << 20

// ErrorBody is the one error shape every endpoint returns.
type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

// ErrorDetail explains what went wrong in plain words.
type ErrorDetail struct {
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields,omitempty"`
	RequestID string            `json:"request_id,omitempty"`
}

// JSON writes v with the status code.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("could not write response", "error", err)
	}
}

// Error writes the error envelope. Never pass internal error text as message.
func Error(w http.ResponseWriter, r *http.Request, status int, code, message string, fields map[string]string) {
	JSON(w, status, ErrorBody{Error: ErrorDetail{
		Code: code, Message: message, Fields: fields, RequestID: logging.RequestID(r.Context()),
	}})
}

// StatusClientClosed is the answer to a request the browser gave up on (the common 499), so the request log
// shows it as a cancelled request rather than a fault.
const StatusClientClosed = 499

// Internal logs err with the request and answers a plain 500. A request the browser cancelled (a reload, or
// moving to another page mid load) is not a fault: nobody is waiting, so it is noted quietly and answered 499.
func Internal(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, context.Canceled) && r.Context().Err() != nil {
		slog.DebugContext(r.Context(), "request cancelled by the browser")
		w.WriteHeader(StatusClientClosed)
		return
	}
	slog.ErrorContext(r.Context(), "request failed", "error", err)
	Error(w, r, http.StatusInternalServerError, "INTERNAL", "Something went wrong on our side. Please try again.", nil)
}

// Problem is an error a service returns to say exactly what the person should
// see. Fail turns it into the error envelope.
type Problem struct {
	Status     int
	Code       string
	Message    string
	Fields     map[string]string
	RetryAfter time.Duration // sent as Retry-After when above zero
	// Items is a list sent as fields.items (the readiness list of a NOT_READY answer).
	Items any
}

func (p *Problem) Error() string { return p.Code + ": " + p.Message }

// Fail writes err as the error envelope when it is a Problem, and as a logged
// 500 otherwise.
func Fail(w http.ResponseWriter, r *http.Request, err error) {
	var p *Problem
	if !errors.As(err, &p) {
		Internal(w, r, err)
		return
	}
	if p.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(p.RetryAfter.Seconds()))))
	}
	if p.Items != nil {
		fields := map[string]any{"items": p.Items}
		for k, v := range p.Fields {
			fields[k] = v
		}
		JSON(w, p.Status, map[string]any{"error": map[string]any{
			"code": p.Code, "message": p.Message, "fields": fields, "request_id": logging.RequestID(r.Context()),
		}})
		return
	}
	Error(w, r, p.Status, p.Code, p.Message, p.Fields)
}

var validate = validator.New(validator.WithRequiredStructEnabled())

func init() {
	validate.RegisterTagNameFunc(func(f reflect.StructField) string {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" {
			return ""
		}
		return name
	})
}

// Decode reads a JSON body into dst, rejecting unknown fields, trailing data
// and bodies over 1 MB, then runs validator tags. On failure it has already
// written a 400 or 422 and returns false.
func Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	return DecodeStatus(w, r, dst, http.StatusUnprocessableEntity)
}

// DecodeStatus is Decode with a chosen status for validator failures, for
// endpoints whose contract says 400 VALIDATION instead of 422.
func DecodeStatus(w http.ResponseWriter, r *http.Request, dst any, validationStatus int) bool {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var tooBig *http.MaxBytesError
		switch {
		case errors.As(err, &tooBig):
			Error(w, r, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "The request is too large.", nil)
		case errors.Is(err, io.EOF):
			Error(w, r, http.StatusBadRequest, "BODY_REQUIRED", "The request body is empty.", nil)
		default:
			Error(w, r, http.StatusBadRequest, "BAD_JSON", "The request body is not valid JSON for this endpoint.", nil)
		}
		return false
	}
	if dec.More() {
		Error(w, r, http.StatusBadRequest, "BAD_JSON", "The request body has extra data after the JSON.", nil)
		return false
	}
	if err := validate.Struct(dst); err != nil {
		var ve validator.ValidationErrors
		if errors.As(err, &ve) {
			fields := make(map[string]string, len(ve))
			for _, fe := range ve {
				fields[fe.Field()] = fieldMessage(fe)
			}
			Error(w, r, validationStatus, "VALIDATION", "Please check the highlighted fields.", fields)
			return false
		}
		Internal(w, r, fmt.Errorf("validate: %w", err))
		return false
	}
	return true
}

func fieldMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "This is required."
	case "email":
		return "Enter a valid email address."
	case "min":
		return "Too short or too small (minimum " + fe.Param() + ")."
	case "max":
		return "Too long or too large (maximum " + fe.Param() + ")."
	case "oneof":
		return "Choose one of: " + fe.Param() + "."
	}
	return "This value is not valid."
}
