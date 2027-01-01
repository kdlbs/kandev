package apiv1

import _ "embed"

// openAPISpec is the canonical release document. It is embedded so the native
// CLI can export the same bytes offline that the release publishes.
//
//go:embed openapi.yaml
var openAPISpec []byte

// OpenAPISpec returns the canonical OpenAPI document bytes.
func OpenAPISpec() []byte {
	return openAPISpec
}
