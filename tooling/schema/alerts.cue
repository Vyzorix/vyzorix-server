package vyzorix

// AlertRuleRequest.
#AlertRuleRequest: {
        name: string
        metric: string
        condition: string
        severity: string
        group_by: string
        kind: string
        slo_target: float64
        slo_window_seconds: int
        slo_short_window_seconds: int
        slo_long_window_seconds: int
        labels: {[string]: string}
        annotations: {[string]: string}
        webhook_url: string
        on_no_data: string
        on_error: string
        threshold: float64
        for_seconds: int
        notify_interval_seconds: int
        enabled: bool
}

// AlertInstance.
#AlertInstance: {
        evaluated_at: int64
        device_id: string
        since: int64
        acknowledged_at: int64
        acknowledged_by: string
        assigned_at: int64
        assigned_to: string
        silenced_until: int64
        labels: {[string]: string}
        state: string
        value: float64
}

// AlertInstanceEntry.
#AlertInstanceEntry: {
        id: string
        rule_id: string
        rule_name: string
        severity: string
        device_id: string
        labels: {[string]: string}
        state: string
        value: float64
        since: int64
        evaluated_at: int64
        acknowledged_at: int64
        acknowledged_by: string
        assigned_at: int64
        assigned_to: string
        silenced_until: int64
}

// AlertAssignRequest.
#AlertAssignRequest: {
        user_id: string
}

// AlertInstanceListResult.
#AlertInstanceListResult: {
        instances: [...#AlertInstanceEntry]
        total: int
}

// AlertSummaryResult.
#AlertSummaryResult: {
        firing: int
        pending: int
        no_data: int
        error: int
        silenced: int
        acknowledged: int
        rules_enabled: int
        rules_disabled: int
        last_evaluated_at: int64
}

// AlertSilenceRequest.
#AlertSilenceRequest: {
        reason: string
        starts_at: int64
        ends_at: int64
}

// AlertSilence.
#AlertSilence: {
        id: string
        rule_id: string
        labels_hash: string
        reason: string
        created_by: string
        starts_at: int64
        ends_at: int64
        created_at: int64
}

// AlertSilenceListResult.
#AlertSilenceListResult: {
        silences: [...#AlertSilence]
}

// AlertRule.
#AlertRule: {
        created_at: int64
        updated_at: int64
        webhook_url: string
        severity: string
        group_by: string
        kind: string
        slo_target: float64
        slo_window_seconds: int
        slo_short_window_seconds: int
        slo_long_window_seconds: int
        labels: {[string]: string}
        annotations: {[string]: string}
        metric: string
        condition: string
        id: string
        name: string
        org_id: string
        on_no_data: string
        on_error: string
        instances: [...#AlertInstance]
        silenced_until: int64
        last_evaluated_at: int64
        state_counts: {[string]: int}
        threshold: float64
        for_seconds: int
        notify_interval_seconds: int
        enabled: bool
}

// AlertRuleListResult.
#AlertRuleListResult: {
        rules: [...#AlertRule]
}

// AlertHistoryEvent.
#AlertHistoryEvent: {
        created_at: int64
        id: string
        rule_id: string
        rule_name: string
        severity: string
        reason: string
        labels: {[string]: string}
        from_state: string
        to_state: string
        value: float64
}

// AlertHistoryResult.
#AlertHistoryResult: {
        events: [...#AlertHistoryEvent]
        total: int
        limit: int
        offset: int
        has_more: bool
}

// AlertEvaluateResult.
#AlertEvaluateResult: {
        rule_id: string
        transitioned: bool
}

// AlertPreviewSeries.
#AlertPreviewSeries: {
        labels: {[string]: string}
        value: float64
        breached: bool
        no_data: bool
}

// AlertPreviewResult.
#AlertPreviewResult: {
        series: [...#AlertPreviewSeries]
        error: string
        evaluated_at: int64
}
