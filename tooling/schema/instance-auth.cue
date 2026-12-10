package vyzorix

// InstanceAuthSettings is the deployment-wide authentication policy.
#InstanceAuthSettings: {
        registration_mode: string
        allowed_registration_domains: [...string]
        google_allowed_hd: [...string]
        github_allowed_orgs: [...string]
        password_sign_in: bool
        updated_at: int64
}

// SetInstanceAuthSettingsRequest replaces the whole policy. Scalar fields are
// pointers so a missing field is distinguishable from an empty one; the handler
// refuses a partial body rather than silently disabling password sign-in.
#SetInstanceAuthSettingsRequest: {
        registration_mode?: *string
        allowed_registration_domains?: [...string]
        google_allowed_hd?: [...string]
        github_allowed_orgs?: [...string]
        password_sign_in?: *bool
        expected_updated_at?: int64
}

// AuthMethodUsage is the account count for one sign-in method.
#AuthMethodUsage: {
        id: string
        label: string
        accounts: int64
}

// AuthProviderAvailability is whether a deployment has credentials for a
// provider.
#AuthProviderAvailability: {
        id: string
        label: string
        configured: bool
}

// InstanceAuthUsage is the aggregate usage of each sign-in method.
#InstanceAuthUsage: {
        methods: [...#AuthMethodUsage]
        providers: [...#AuthProviderAvailability]
        total_accounts: int64
        mfa_accounts: int64
        password_only_accounts: int64
}

// AuthMethodsResult is the public availability of sign-in methods.
#AuthMethodsResult: {
        password: bool
        passkey: bool
        google: bool
        github: bool
}
