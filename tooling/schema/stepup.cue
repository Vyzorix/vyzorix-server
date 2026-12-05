package vyzorix

// StepUpRequest asks for a challenge for one action.
#StepUpRequest: {
        action: string
        resource?: string
}

// StepUpChallengeResult is what the client opens the modal with.
#StepUpChallengeResult: {
        challenge_id: string
        action: string
        methods: [...string]
        expires_at: int64
        required: bool
}

// StepUpVerifyRequest proves possession for an issued challenge.
#StepUpVerifyRequest: {
        challenge_id: string
        code: string
}

// StepUpVerifyResult is the successful proof response.
#StepUpVerifyResult: {
        success: bool
        action: string
        expires_at: int64
}
