package middleware

import (
	"strings"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/signin"

	"github.com/gin-gonic/gin"
)

// CountryContext copies the edge's ISO country header onto the request context.
// Cloudflare sends CF-IPCountry; a generic proxy can send X-Country-Code. When
// neither is present the country stays empty and the country risk rule is
// inactive, rather than guessing from the IP.
func CountryContext() gin.HandlerFunc {
	return func(c *gin.Context) {
		country := ""
		for _, header := range []string{"CF-IPCountry", "X-Country-Code"} {
			if value := strings.ToUpper(strings.TrimSpace(c.GetHeader(header))); len(value) == 2 {
				country = value
				break
			}
		}

		if country != "" {
			c.Request = c.Request.WithContext(signin.WithCountry(c.Request.Context(), country))
		}

		c.Next()
	}
}
