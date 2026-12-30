package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	"github.com/dwi-mahardika05/go-pawcore/handler/dto"
)

const maxBodyBytes = 1 << 20 // 1 MiB is plenty for every JSON body of this API

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write response: %v", err)
	}
}

func WriteNoContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

// writeTokens answers with a token pair. Such responses must never be cached.
func WriteTokens(w http.ResponseWriter, status int, t dto.TokenResponse) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	resp := dto.Response{Code: http.StatusOK, Message: "success", Data: t}
	WriteJSON(w, status, resp)
}

// DecodeJSON reads the request body into dst. On failure it writes the error response itself
// and returns false, so callers just return.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	return DecodeJSONMax(w, r, dst, maxBodyBytes)
}

// DecodeJSONMax is DecodeJSON with its own size limit, for the few bodies that may be larger
// than maxBodyBytes (the rich-text content of a page).
func DecodeJSONMax(w http.ResponseWriter, r *http.Request, dst any, max int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, max)
	dec := json.NewDecoder(r.Body)
	err := dec.Decode(dst)
	if err == nil && dec.Decode(&struct{}{}) != io.EOF {
		err = errors.New("unexpected data after the JSON body")
	}
	if err == nil {
		return true
	}
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		WriteJSON(w, http.StatusRequestEntityTooLarge, dto.ErrorResponse{Code: "request_too_large", Message: "request body is too large"})
		return false
	}
	WriteJSON(w, http.StatusBadRequest, dto.ErrorResponse{Code: "invalid_json", Message: "request body must be valid JSON"})
	return false
}

// WriteError maps an error from core (or a middleware) to the HTTP status and the stable
// error code of dto.ErrorResponse. Anything unrecognised is a 500 whose details stay in the log.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	status, code, msg := classify(err)
	switch {
	case status >= 500:
		log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
	case status == http.StatusUnauthorized && code == "unauthenticated":
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	WriteJSON(w, status, dto.ErrorResponse{Code: code, Message: msg})
}

func classify(err error) (status int, code, msg string) {
	switch {
	case errors.Is(err, constants.ErrInvalid):
		return http.StatusBadRequest, "invalid_input", detail(err, constants.ErrInvalid)
	case errors.Is(err, constants.ErrInvalidCredentials):
		return http.StatusUnauthorized, "invalid_credentials", constants.ErrInvalidCredentials.Error()
	case errors.Is(err, constants.ErrUnauthenticated):
		return http.StatusUnauthorized, "unauthenticated", constants.ErrUnauthenticated.Error()
	case errors.Is(err, constants.ErrPasswordChangeRequired):
		return http.StatusForbidden, "password_change_required", constants.ErrPasswordChangeRequired.Error()
	case errors.Is(err, constants.ErrForbidden):
		return http.StatusForbidden, "forbidden", detail(err, constants.ErrForbidden)
	case errors.Is(err, constants.ErrNotFound):
		return http.StatusNotFound, "not_found", constants.ErrNotFound.Error()
	case errors.Is(err, constants.ErrEmailTaken):
		return http.StatusConflict, "email_taken", constants.ErrEmailTaken.Error()
	case errors.Is(err, constants.ErrRoleExists):
		return http.StatusConflict, "role_exists", constants.ErrRoleExists.Error()
	case errors.Is(err, constants.ErrIdentityExists):
		return http.StatusConflict, "identity_exists", constants.ErrIdentityExists.Error()
	case errors.Is(err, constants.ErrSlugTaken):
		return http.StatusConflict, "slug_taken", constants.ErrSlugTaken.Error()
	case errors.Is(err, constants.ErrRateLimited):
		return http.StatusTooManyRequests, "rate_limited", constants.ErrRateLimited.Error()
	case errors.Is(err, constants.ErrUnavailable):
		return http.StatusServiceUnavailable, "unavailable", constants.ErrUnavailable.Error()
	}
	return http.StatusInternalServerError, "internal_error", "something went wrong"
}

// detail returns the message core attached to a sentinel ("invalid input: name is required"
// becomes "name is required"), or the sentinel's own text when nothing was attached.
func detail(err, sentinel error) string {
	if msg, ok := strings.CutPrefix(err.Error(), sentinel.Error()+": "); ok && msg != "" {
		return msg
	}
	return sentinel.Error()
}
