package vyzorix

// MeAuthProvider is one sign-in method as the signed-in user sees it.
// `configured` is whether the deployment has OAuth credentials for it;
// `connected` is whether this account has linked it.
#MeAuthProvider: {
        id: string
        label: string
        configured: bool
        connected: bool
}

// MeAuthenticationResult is the account's sign-in methods.
#MeAuthenticationResult: {
        providers: [...#MeAuthProvider]
        has_password: bool
}

// SetPasswordRequest sets or changes the account password. `current_password`
// is required only when a password already exists.
#SetPasswordRequest: {
        current_password?: string
        new_password: string
}
