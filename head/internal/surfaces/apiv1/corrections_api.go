package apiv1

import (
	"net/http"

	"github.com/ianweedlun/notthott/head/internal/surfaces/corrections"
)

// handleCorrectionsPublicAPI serves the canonical keyless public correction
// proposal log using the exact public serializer of /corrections?format=json.
func handleCorrectionsPublicAPI(w http.ResponseWriter, r *http.Request) {
	setAPICORS(w)
	corrections.WritePublicLogJSON(w, r)
}
