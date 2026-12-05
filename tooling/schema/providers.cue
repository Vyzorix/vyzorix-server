package vyzorix

// ProviderConnection.
#ProviderConnection: {
        id: string
        provider: string
        label: string
        user_id: string
        auth_kind: string
        account_name: string
        account_subdomain: string
        service_id: string
        service_name: string
        user_email: string
        needs_service: bool
        created_at: int64
        updated_at: int64
}

// ProviderConnectionListResult.
#ProviderConnectionListResult: {
        connections: [...#ProviderConnection]
}

// ProviderConnectRequest.
#ProviderConnectRequest: {
        secret: string
        label: string
}

// PagerDutyService.
#PagerDutyService: {
        id: string
        name: string
        html_url: string
}

// PagerDutyServiceListResult.
#PagerDutyServiceListResult: {
        services: [...#PagerDutyService]
}

// PagerDutyServiceSelection.
#PagerDutyServiceSelection: {
        service_id: string
}

// ProviderMember.
#ProviderMember: {
        user_id: string
        label: string
        provider: string
}

// ProviderMemberListResult.
#ProviderMemberListResult: {
        members: [...#ProviderMember]
}
