package auth

import "context"

// InvitationChecker answers whether an address holds a pending invitation.
//
// Invite-only registration uses it to decide that an account may be created: the
// organisation invitation flow already delivers the link, so the deployment does
// not need a second invitation system just to gate sign-up.
type InvitationChecker interface {
	HasPendingInvitationForEmail(ctx context.Context, email string) (bool, error)
}
