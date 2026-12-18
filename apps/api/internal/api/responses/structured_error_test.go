package responses

import (
	"net/http"
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/errors"
)

// TestStatusToErrorCodeMapsLegalRestriction pins the bare-status adapter: a 451
// must resolve to the compliance code, not to VALIDATION_FAILED.
func TestStatusToErrorCodeMapsLegalRestriction(t *testing.T) {
	if got := StatusToErrorCode(http.StatusUnavailableForLegalReasons); got != errors.CodeComplianceRegionRestricted {
		t.Fatalf("451 code = %q, want %q", got, errors.CodeComplianceRegionRestricted)
	}
}
