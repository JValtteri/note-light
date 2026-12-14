package httpapi

import (
	"mime"
	"net/http"
	"net/url"
	"strings"
)

// security applies the CSRF/origin check, the JSON content-type rule and the
// request-size limit.
func (h *Handler) security(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isMutating(r.Method) && !h.validOrigin(r) {
			writeError(w, http.StatusForbidden, "forbidden", "Request origin is not allowed.")
			return
		}

		hasBody := requestHasBody(r)
		if hasBody && !isJSONContentType(r.Header.Get("Content-Type")) {
			writeError(w, http.StatusUnsupportedMediaType, "invalid_content_type",
				"Requests with a body must use application/json.")
			return
		}

		if hasBody {
			if r.ContentLength > h.requestSizeLimit {
				writeError(w, http.StatusRequestEntityTooLarge, "too_large", "Request body is too large.")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, h.requestSizeLimit)
		}

		next.ServeHTTP(w, r)
	})
}

func isMutating(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func requestHasBody(r *http.Request) bool {
	return r.ContentLength != 0 || len(r.TransferEncoding) > 0
}

func isJSONContentType(value string) bool {
	if value == "" {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(value)
	if err != nil {
		return false
	}
	return mediaType == "application/json"
}

func (h *Handler) validOrigin(r *http.Request) bool {
	// Browsers set Sec-Fetch-Site; same-origin is the strongest signal we need.
	if r.Header.Get("Sec-Fetch-Site") == "same-origin" {
		return true
	}

	raw := r.Header.Get("Origin")
	if raw == "" {
		return false
	}
	origin, err := url.Parse(raw)
	if err != nil || origin.Scheme == "" || origin.Host == "" {
		return false
	}
	return strings.EqualFold(origin.Scheme, h.origin.Scheme) &&
		strings.EqualFold(origin.Host, h.origin.Host)
}
