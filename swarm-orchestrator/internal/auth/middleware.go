package auth

import (
	"net/http"
	"os"
	"strings"

	"github.com/labstack/echo/v4"
)

// APIKeyMiddleware gates all routes behind an X-API-Key header when the
// API_KEY environment variable is set. In dev mode (API_KEY="") every
// request is allowed through so local workflows require no configuration.
//
// WebSocket upgrade requests are exempt: browsers cannot set custom headers
// during WS negotiation. Token-based WS auth should be added separately
// via a short-lived ticket mechanism once the overall auth scheme is decided.
func APIKeyMiddleware() echo.MiddlewareFunc {
	apiKey := strings.TrimSpace(os.Getenv("API_KEY"))
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if apiKey == "" {
				return next(c) // dev mode – no key configured
			}
			// Skip WebSocket upgrade requests (browsers can't set custom headers).
			if strings.EqualFold(c.Request().Header.Get("Upgrade"), "websocket") {
				return next(c)
			}
			key := c.Request().Header.Get("X-API-Key")
			if key == "" {
				key = c.QueryParam("api_key")
			}
			if key != apiKey {
				return echo.NewHTTPError(http.StatusUnauthorized, "invalid or missing API key")
			}
			return next(c)
		}
	}
}
