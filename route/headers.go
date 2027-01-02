package route

import "net/http"

// securityHeaderWriter adds the security headers as the response is written, so that the ones a proxied service set
// itself (file downloads have their own Content-Security-Policy) are kept rather than replaced or duplicated.
type securityHeaderWriter struct {
	http.ResponseWriter
}

func (w securityHeaderWriter) addHeaders() {
	for key, value := range map[string]string{
		"X-Content-Type-Options":  "nosniff",
		"Referrer-Policy":         "no-referrer",
		"Content-Security-Policy": "frame-ancestors 'self'",
		"X-Frame-Options":         "SAMEORIGIN",
	} {
		if w.Header().Get(key) == "" {
			w.Header().Set(key, value)
		}
	}
}

func (w securityHeaderWriter) WriteHeader(code int) {
	w.addHeaders()
	w.ResponseWriter.WriteHeader(code)
}

func (w securityHeaderWriter) Write(b []byte) (int, error) {
	w.addHeaders()
	return w.ResponseWriter.Write(b)
}

// Unwrap lets the reverse proxy flush and hijack (websockets) through http.ResponseController.
func (w securityHeaderWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
