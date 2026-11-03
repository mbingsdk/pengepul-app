# Controlled document visual fixture

`sale.pdf` is the existing synthetic `sale` export from
`backend/internal/documents/pdf_test.go` (`DOCUMENT_PDF_ARTIFACT_DIR`).
All identities are fixed test UUIDs; it is not a customer's document.
SHA-256: `3bcc12f0f1934d822e70519cad272120d96458dd4cfdbeb1d4a724b91fd3e40b`.

Used only by `DocumentVisualTest` to check native PDF presentation. It does not
prove HTTP authorization or a new business transaction; those remain separate
repository/API tests. Never include this asset in main sources.
