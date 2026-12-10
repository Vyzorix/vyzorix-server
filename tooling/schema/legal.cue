package vyzorix

// LegalDocument is one published version of a terms or privacy document.
#LegalDocument: {
        kind: string
        version: string
        title: string
        body_md: string
        body_html: string
        effective_at: int64
        updated_at: int64
        published_at?: int64
        accepted_accounts?: int64
        total_accounts?: int64
        scheduled?: bool
}

// LegalInstanceAdmin is the deployment instance admin's legal identity.
#LegalInstanceAdmin: {
        name: string
        contact_email: string
        jurisdiction: string
        dpa_link?: string
        updated_at: int64
}

// LegalDocumentList is the current or pending documents. The admin list adds
// the full history and the instance admin identity.
#LegalDocumentList: {
        documents: [...#LegalDocument]
        history?: [...#LegalDocument]
        instance_admin?: #LegalInstanceAdmin
}

// AcceptConsentRequest records acceptance of one document version.
#AcceptConsentRequest: {
        kind: string
        version: string
}

// PublishLegalDocumentRequest replaces the current document of its kind.
#PublishLegalDocumentRequest: {
        version: string
        title: string
        body_md?: string
        body_html?: string
        effective_at?: int64
}
