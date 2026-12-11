package middleware

import "github.com/gin-gonic/gin"

// rateLimitKey scopes a bucket to the authenticated user when one is present,
// and to the client IP for unauthenticated requests (login, registration).
// Per-user buckets are what let 100k users behind one NAT share a deployment
// without being throttled as a single client.
func rateLimitKey(c *gin.Context) string {
	if u := GetUserFromContext(c); u != nil && u.ID != "" {
		return "user:" + u.ID
	}
	return "ip:" + c.ClientIP()
}
