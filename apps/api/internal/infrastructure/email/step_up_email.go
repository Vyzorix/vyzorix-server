package email

import (
	"context"
	"fmt"
	"html"
)

// SendStepUpCodeEmail delivers the one-time code used to confirm a sensitive
// account action when the member has not enrolled MFA. The code is short-lived
// and never logged.
func (s *Service) SendStepUpCodeEmail(ctx context.Context, to, name, code string) error {
	displayName := name
	if displayName == "" {
		displayName = "there"
	}

	body := fmt.Sprintf(
		`<p>Hello %s,</p>
<p>Use this code to confirm a sensitive action in Vyzorix:</p>
<p style="font-size:28px;letter-spacing:6px;font-weight:600;margin:16px 0">%s</p>
<p>The code expires in 10 minutes. If you did not request it, sign out and change your password.</p>`,
		html.EscapeString(displayName), html.EscapeString(code),
	)

	return s.SendNotificationEmail(ctx, to, "Your Vyzorix confirmation code", body)
}
