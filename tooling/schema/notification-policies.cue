package vyzorix

// NotificationPolicyRequest.
#NotificationPolicyRequest: {
        name: string
        enabled: bool
        order: int
        rule_id: string
        escalation_policy_id: string
        severities: [...string]
        match_labels: {[string]: string}
        contact_point_ids: [...string]
}

// NotificationPolicy.
#NotificationPolicy: {
        id: string
        org_id: string
        name: string
        enabled: bool
        order: int
        rule_id: string
        escalation_policy_id: string
        severities: [...string]
        match_labels: {[string]: string}
        contact_point_ids: [...string]
        created_at: int64
        updated_at: int64
}

// NotificationPolicyListResult.
#NotificationPolicyListResult: {
        policies: [...#NotificationPolicy]
}
