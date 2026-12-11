package notifications

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	notificationdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/security/oauth"
)

// PagerDutyAccessTokenSource returns a usable access token for an OAuth-linked
// member, refreshing it when needed.
type PagerDutyAccessTokenSource interface {
	AccessToken(ctx context.Context, connection *notificationdomain.ProviderConnection) (string, error)
}

// PagerDutyChannel creates and resolves incidents for OAuth-linked members. Each
// member's account link names the service the incident goes to, so the channel
// never handles a routing key.
type PagerDutyChannel struct {
	api       *oauth.PagerDutyClient
	resolver  ProviderConnectionResolver
	tokens    PagerDutyAccessTokenSource
	incidents notificationdomain.PagerDutyIncidentStore
}

// NewPagerDutyChannel creates a PagerDutyChannel. The client and incident store
// are required: PagerDuty delivery is OAuth-only.
func NewPagerDutyChannel(api *oauth.PagerDutyClient, tokens PagerDutyAccessTokenSource, incidents notificationdomain.PagerDutyIncidentStore, resolvers ...ProviderConnectionResolver) *PagerDutyChannel {
	channel := &PagerDutyChannel{api: api, tokens: tokens, incidents: incidents}
	if len(resolvers) > 0 {
		channel.resolver = resolvers[0]
	}
	return channel
}

// Available reports whether OAuth delivery is configured.
func (c *PagerDutyChannel) Available() bool {
	return c != nil && c.api != nil && c.tokens != nil && c.resolver != nil
}

// Send triggers or resolves a PagerDuty incident for each selected member.
func (c *PagerDutyChannel) Send(ctx context.Context, cp *notificationdomain.ContactPoint, msg *notificationdomain.Message) error {
	members := providerMembers(cp.Config["members"])
	if len(members) == 0 {
		return fmt.Errorf("pagerduty contact point %s has no members", cp.ID)
	}
	if c.api == nil || c.tokens == nil {
		return errors.New("pagerduty oauth delivery is not configured")
	}
	if c.resolver == nil {
		return errors.New("pagerduty member resolver is not configured")
	}

	var errs []error
	for _, userID := range members {
		connection, err := c.resolver.Resolve(ctx, cp.OrgID, userID, notificationdomain.ProviderPagerDuty)
		if err != nil {
			errs = append(errs, fmt.Errorf("pagerduty member %s: %w", userID, err))
			continue
		}
		if !connection.UsesOAuth() {
			errs = append(errs, fmt.Errorf("pagerduty member %s must reconnect PagerDuty with an account", userID))
			continue
		}
		if err := c.sendIncident(ctx, cp, msg, connection, userID); err != nil {
			errs = append(errs, fmt.Errorf("pagerduty member %s: %w", userID, err))
		}
	}
	return errors.Join(errs...)
}

func (c *PagerDutyChannel) sendIncident(ctx context.Context, cp *notificationdomain.ContactPoint, msg *notificationdomain.Message, connection *notificationdomain.ProviderConnection, memberID string) error {
	if strings.TrimSpace(connection.ServiceID) == "" {
		return errors.New("member has not selected a PagerDuty service")
	}
	token, err := c.tokens.AccessToken(ctx, connection)
	if err != nil {
		return err
	}

	dedup := dedupKeyFor(cp, msg.Data)
	if memberID != "" {
		dedup += ":" + memberID
	}

	if msg.Event == "resolved" || msg.Event == "inactive" {
		if c.incidents == nil {
			return errors.New("pagerduty incident store is not configured")
		}
		incidentID, ok, lookupErr := c.incidents.Lookup(ctx, cp.OrgID, dedup)
		if lookupErr != nil {
			return lookupErr
		}
		if !ok {
			// Nothing was opened for this dedup key (for example the process
			// restarted before the mapping was written); there is nothing to close.
			return nil
		}
		if err = c.api.ResolveIncident(ctx, token, connection.UserEmail, incidentID); err != nil {
			return err
		}
		return c.incidents.Forget(ctx, cp.OrgID, dedup)
	}

	incidentID, err := c.api.CreateIncident(ctx, token, connection.UserEmail, oauth.PagerDutyIncident{
		Title:     msg.Subject,
		Details:   incidentDetails(msg),
		ServiceID: connection.ServiceID,
		Urgency:   pagerDutyUrgency(msg.Data["severity"]),
	})
	if err != nil {
		return err
	}
	if c.incidents != nil {
		return c.incidents.Remember(ctx, cp.OrgID, dedup, incidentID)
	}
	return nil
}

func incidentDetails(msg *notificationdomain.Message) string {
	details := strings.TrimSpace(msg.Body)
	if details == "" {
		details = msg.Subject
	}
	return details
}

// pagerDutyUrgency maps an alert severity onto the two urgency levels the REST
// API accepts.
func pagerDutyUrgency(severity string) string {
	switch severity {
	case "critical", "warning":
		return "high"
	default:
		return "low"
	}
}

// dedupKeyFor returns the stable incident key, falling back to the contact
// point for test messages that carry no rule id.
func dedupKeyFor(cp *notificationdomain.ContactPoint, data map[string]string) string {
	if key := alertDedupKey(data); key != "" {
		return key
	}
	return "contact-point:" + cp.ID
}

// alertDedupKey is stable across transitions for one rule + label set.
func alertDedupKey(data map[string]string) string {
	if strings.TrimSpace(data["ruleId"]) == "" {
		return ""
	}
	parts := []string{data["ruleId"]}
	keys := make([]string, 0)
	for key := range data {
		if strings.HasPrefix(key, "label.") {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		parts = append(parts, data[key])
	}
	return strings.Join(parts, ":")
}

// postJSON sends a JSON body and treats a non-2xx response as an error. The
// Opsgenie channel uses it too.
func postJSON(ctx context.Context, client *http.Client, endpoint string, payload interface{}, headers map[string]string) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("%s returned %d: %s", endpoint, resp.StatusCode, strings.TrimSpace(string(detail)))
	}
	return nil
}
