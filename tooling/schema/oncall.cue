package vyzorix

// OnCallShift.
#OnCallShift: {
        user_id: string
        user_name: string
        user_email: string
        starts_at: int64
        ends_at: int64
}

// OnCallScheduleRequest.
#OnCallScheduleRequest: {
        name: string
        timezone: string
        shifts: [...#OnCallShift]
        enabled: bool
}

// OnCallSchedule.
#OnCallSchedule: {
        id: string
        org_id: string
        name: string
        timezone: string
        shifts: [...#OnCallShift]
        enabled: bool
        created_at: int64
        updated_at: int64
}

// OnCallScheduleListResult.
#OnCallScheduleListResult: {
        schedules: [...#OnCallSchedule]
}

// EscalationStep.
#EscalationStep: {
        delay_seconds: int
        contact_point_ids: [...string]
        schedule_id: string
}

// EscalationPolicyRequest.
#EscalationPolicyRequest: {
        name: string
        steps: [...#EscalationStep]
        enabled: bool
}

// EscalationPolicy.
#EscalationPolicy: {
        id: string
        org_id: string
        name: string
        steps: [...#EscalationStep]
        enabled: bool
        created_at: int64
        updated_at: int64
}

// EscalationPolicyListResult.
#EscalationPolicyListResult: {
        policies: [...#EscalationPolicy]
}
