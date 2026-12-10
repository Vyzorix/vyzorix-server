package vyzorix

// TerminalSessionInfo.
#TerminalSessionInfo: {
	sessionId: string
	deviceId: string
	userId: string
	openedAt: int64
	expiresAt: int64
	lastSeenAt: int64
	recording: bool
}

// TerminalSessionList.
#TerminalSessionList: {
	sessions: [...#TerminalSessionInfo]
}

// TerminalSessionClosed.
#TerminalSessionClosed: {
	sessionId: string
	closed: bool
}

// TerminalRecording.
#TerminalRecording: {
	sessionId: string
	deviceId: string
	operator: string
	startedAt: int64
	endedAt: int64
	durationMs: int64
	sizeBytes: int64
	state: string
}

// TerminalRecordingList.
#TerminalRecordingList: {
	recordings: [...#TerminalRecording]
}

// TerminalLocalGrantRequest.
#TerminalLocalGrantRequest: {
	ttlSeconds?: int64
}

// TerminalLocalGrant.
#TerminalLocalGrant: {
	token: string
	grantId: string
	deviceId: string
	expiresAt: int64
	idleExpiresAt: int64
	port: int
	deviceKeyFingerprint: string
}

// TerminalLocalGrantRevoked.
#TerminalLocalGrantRevoked: {
	grantId: string
	revoked: bool
	pushed: bool
}

// TerminalLocalRevocation.
#TerminalLocalRevocation: {
	grantId: string
	deviceId: string
	userId: string
	revokedAt: int64
}

// TerminalLocalRevocationList.
#TerminalLocalRevocationList: {
	revocations: [...#TerminalLocalRevocation]
}

// TerminalLocalAuditEvent.
#TerminalLocalAuditEvent: {
	kind: string
	userId: string
	sessionId?: string
	grantId?: string
	op?: string
	path?: string
	reason?: string
	recording?: bool
	mode?: string
	result?: string
	at?: int64
}

// TerminalLocalAuditBatch.
#TerminalLocalAuditBatch: {
	events: [...#TerminalLocalAuditEvent]
}

// TerminalLocalAuditAccepted.
#TerminalLocalAuditAccepted: {
	accepted: int
}
