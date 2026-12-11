package notifications

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	notificationdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
)

const defaultOpsgenieEndpoint = "https://api.opsgenie.com"

// OpsgenieChannel sends alerts to the Opsgenie Alerts API. The API key is the
// contact point secret; the alias is stable per rule + labels so resolve closes
// the same alert.
type OpsgenieChannel struct {
	resolver ProviderConnectionResolver
	client   *http.Client
	endpoint string
}

// NewOpsgenieChannel creates an OpsgenieChannel. An empty endpoint uses the
// public API; tests pass a local server.
func NewOpsgenieChannel(endpoint string, resolvers ...ProviderConnectionResolver) *OpsgenieChannel {
	if endpoint == "" {
		endpoint = os.Getenv("OPSGENIE_API_URL")
	}
	if endpoint == "" {
		endpoint = defaultOpsgenieEndpoint
	}
	channel := &OpsgenieChannel{client: &http.Client{Timeout: 10 * time.Second}, endpoint: strings.TrimRight(endpoint, "/")}
	if len(resolvers) > 0 {
		channel.resolver = resolvers[0]
	}
	return channel
}

// Available reports whether the member resolver is configured.
func (c *OpsgenieChannel) Available() bool {
	return c != nil && c.resolver != nil
}

// Send creates or closes an Opsgenie alert for each selected member.
func (c *OpsgenieChannel) Send(ctx context.Context, cp *notificationdomain.ContactPoint, msg *notificationdomain.Message) error {
	members := providerMembers(cp.Config["members"])
	if len(members) == 0 {
		return fmt.Errorf("opsgenie contact point %s has no members", cp.ID)
	}
	if c.resolver == nil {
		return errors.New("opsgenie member resolver is not configured")
	}

	var errs []error
	for _, userID := range members {
		connection, err := c.resolver.Resolve(ctx, cp.OrgID, userID, notificationdomain.ProviderOpsgenie)
		if err != nil {
			errs = append(errs, fmt.Errorf("opsgenie member %s: %w", userID, err))
			continue
		}
		if err := c.sendWithKey(ctx, cp, msg, connection.Secret, userID); err != nil {
			errs = append(errs, fmt.Errorf("opsgenie member %s: %w", userID, err))
		}
	}
	return errors.Join(errs...)
}

func (c *OpsgenieChannel) sendWithKey(ctx context.Context, cp *notificationdomain.ContactPoint, msg *notificationdomain.Message, key, memberID string) error {
	alias := dedupKeyFor(cp, msg.Data)
	if memberID != "" {
		alias += ":" + memberID
	}
	headers := map[string]string{"Authorization": "GenieKey " + key}

	if msg.Event == "resolved" || msg.Event == "inactive" {
		endpoint := c.endpoint + "/v2/alerts/" + url.PathEscape(alias) + "/close?identifierType=alias"
		return postJSON(ctx, c.client, endpoint, map[string]interface{}{
			"source": "vyzorix",
			"note":   msg.Data["reason"],
		}, headers)
	}

	return postJSON(ctx, c.client, c.endpoint+"/v2/alerts", map[string]interface{}{
		"message":     truncate(msg.Subject, 130),
		"description": msg.Body,
		"alias":       alias,
		"priority":    opsgeniePriority(msg.Data["severity"]),
		"source":      "vyzorix",
		"details":     msg.Data,
	}, headers)
}

func opsgeniePriority(severity string) string {
	switch severity {
	case "critical":
		return "P1"
	case "warning":
		return "P2"
	case "info":
		return "P3"
	default:
		return "P3"
	}
}

// truncate caps a string at maxRunes, preserving valid UTF-8.
func truncate(value string, maxRunes int) string {
	if maxRunes <= 0 {
		return value
	}
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}
	return string(runes[:maxRunes])
}
