package server

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/rs/cors"
)

const corsPreflightMaxAgeSeconds = 600

// newCORS is the API CORS policy: credentialed requests from allowlisted frontend origins.
// PATCH is needed by the teacher classes API (PATCH /api/teacher/classes/:id).
func newCORS() *cors.Cors {
	return cors.New(cors.Options{
		AllowOriginFunc:  corsOriginAllowed,
		AllowCredentials: true,
		AllowedMethods: []string{
			http.MethodGet,
			http.MethodPost,
			http.MethodPut,
			http.MethodPatch,
			http.MethodDelete,
			http.MethodOptions,
		},
		AllowedHeaders: []string{"*"},
		// Browsers cache the preflight, so status/notification polls cost one request, not two.
		MaxAge: corsPreflightMaxAgeSeconds,
	})
}

// defaultCORSOrigins are the local dev frontends and Scratch hosts. They are allowed with
// credentials, so in production (CORS_DEV_ORIGINS=false, deploy/backend.prod.yml) only
// CORS_ALLOWED_ORIGINS counts: a page on localhost or on any of these hosts could otherwise read
// API answers with the visitor's cookies.
var defaultCORSOrigins = []string{
	"http://0.0.0.0:3030",
	"http://0.0.0.0:3000",
	"http://0.0.0.0:8601",
	"http://localhost:8601",
	"http://127.0.0.1:8601",
	"http://localhost:3030",
	"http://localhost:3000",
	"http://localhost:8080",
	"http://127.0.0.1:3030",
	"http://127.0.0.1:3000",
	"https://scratch.example.com",
	"http://scratch.example.com",
	"https://scratch-gui.robbo.world",
	"http://127.0.0.1:5001",
	"http://localhost:5001",
	"http://0.0.0.0:5001",
}

func corsOriginAllowed(origin string) bool {
	if origin == "" {
		return false
	}
	for _, allowed := range corsAllowedOriginsList() {
		if origin == allowed {
			return true
		}
	}
	if os.Getenv("CORS_ALLOW_PRIVATE_NETWORK") == "true" {
		return isPrivateNetworkFrontendOrigin(origin)
	}
	return false
}

// corsDevOrigins: the built-in dev list is on unless CORS_DEV_ORIGINS=false.
func corsDevOrigins() bool {
	return strings.TrimSpace(strings.ToLower(os.Getenv("CORS_DEV_ORIGINS"))) != "false"
}

func corsAllowedOriginsList() []string {
	var origins []string
	if corsDevOrigins() {
		origins = append(origins, defaultCORSOrigins...)
	}
	extra := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS"))
	if extra == "" {
		return origins
	}
	for _, part := range strings.Split(extra, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			origins = append(origins, part)
		}
	}
	return origins
}

func isPrivateNetworkFrontendOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" {
		return false
	}
	switch u.Port() {
	case "3030", "3000", "8601", "5001":
	default:
		return false
	}
	host := u.Hostname()
	if host == "localhost" || host == "0.0.0.0" {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate()
}
