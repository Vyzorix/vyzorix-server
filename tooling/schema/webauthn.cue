package vyzorix

// WebAuthnCredentialResponse is the authenticator's raw response.
#WebAuthnCredentialResponse: {
        clientDataJSON: string
        attestationObject?: string
        authenticatorData?: string
        signature?: string
        userHandle?: string
}

// WebAuthnCredential is the browser PublicKeyCredential payload.
#WebAuthnCredential: {
        id: string
        rawId: string
        type: string
        authenticatorAttachment?: string
        clientExtensionResults?: _
        response: #WebAuthnCredentialResponse
}

// WebAuthnRegistrationBeginResult starts a registration ceremony. The
// public_key blob is the browser's PublicKeyCredentialCreationOptions and is
// intentionally untyped: the DOM types are the source of truth for it.
#WebAuthnRegistrationBeginResult: {
        session_id: string
        public_key: _
}

// WebAuthnAssertionBeginResult starts a step-up assertion ceremony.
#WebAuthnAssertionBeginResult: {
        public_key: _
}

// WebAuthnCredentialResult is one registered passkey.
#WebAuthnCredentialResult: {
        id: string
        label: string
        created_at: int64
        last_used_at?: int64
}

// WebAuthnCredentialList is the account's registered passkeys.
#WebAuthnCredentialList: {
        credentials: [...#WebAuthnCredentialResult]
}

// WebAuthnStepUpBeginRequest names the challenge to satisfy.
#WebAuthnStepUpBeginRequest: {
        challenge_id: string
}

// WebAuthnStepUpFinishResult is the completed step-up proof.
#WebAuthnStepUpFinishResult: {
        success: bool
        action: string
        expires_at: int64
}

// WebAuthnLoginBeginResult starts a discoverable-credential sign-in ceremony.
#WebAuthnLoginBeginResult: {
        session_id: string
        public_key: _
}
