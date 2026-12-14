// Algorithm based on a tutorial by Vivek Alhat
// https://dev.to/vivekalhat/rate-limiting-for-beginners-what-it-is-and-how-to-build-one-in-go-955
//
// Original source code hosted here:
// https://github.com/VivekAlhat/go-rate-limiter

package ratelimiter

import (
	"fmt"
	"net"
	"net/http"
	"strings"
)

func RateLimiter(limiter *IPLimiter, handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := ClientIP(r, false)
		ipLimiter := limiter.GetBucket(ip)
		if ipLimiter.Allow() {
			handler(w, r)
		} else {
			http.Error(w, fmt.Sprintln("Rate Limit Exceeded"), http.StatusTooManyRequests)
		}
	}
}

// ClientIP returns the address used to key a rate limiter bucket. When
// trustProxy is true, the first address in X-Forwarded-For wins.
func ClientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
			first := strings.TrimSpace(strings.Split(forwarded, ",")[0])
			if first != "" {
				return first
			}
		}
	}
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}
