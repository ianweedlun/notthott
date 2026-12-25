package apiv1

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
)

// TestAskViewEnvelopesValidateLivePG validates the typed-view ask responses
// against the authored OpenAPI AskResult schema (including the Ask*View
// branches) on the live PG statement model.
func TestAskViewEnvelopesValidateLivePG(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live ask view schema validation")
	}
	ctx := context.Background()
	pool, err := platform.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()
	store := livePGStore{pool: pool}
	cfg := Config{Limiter: NewRateLimiter(), AskRateLimit: 1000}
	for _, q := range []string{
		"where is Chef Grual?",
		"what do I kill for quest 9",
		"how do I get from Stormwind to Ironforge",
		"what chain leads to quest 240",
		"What quests are in Duskwood?",
		"rare mobs in Duskwood",
		"where does item 2589 drop?",
		"Stormwind reputation",
		"what level should I be for Uldaman?",
		"what is in the Netherwind Regalia set?",
		"who sells coarse thread?",
		"who teaches Divine Shield rank 2?",
		"what changed between Classic Era and Forever?",
	} {
		code, body, _ := doRouter(t, store, cfg, "/api/v1/ask?q="+q)
		if code != http.StatusOK {
			t.Fatalf("%s: status=%d", q, code)
		}
		if err := schemaVal.validate(body, schemaFor("AskResult")); err != nil {
			viewKind := ""
			if v, ok := body["view"].(map[string]any); ok {
				viewKind, _ = v["kind"].(string)
			}
			spec := loadSpecDoc()
			comps := spec["components"].(map[string]any)["schemas"].(map[string]any)
			var branchErrs []string
			if ar, ok := comps["AskResult"].(map[string]any); ok {
				props := ar["properties"].(map[string]any)
				viewSchema := props["view"].(map[string]any)
				for _, br := range viewSchema["anyOf"].([]any) {
					bm, _ := br.(map[string]any)
					ref, _ := bm["$ref"].(string)
					name := ref[strings.LastIndex(ref, "/")+1:]
					if sub, ok := comps[name]; ok {
						if e2 := schemaVal.validate(body["view"], sub); e2 != nil {
							branchErrs = append(branchErrs, name+": "+e2.Error())
						}
					}
				}
			}
			t.Errorf("%s: AskResult view=%s does not match the authored schema: %v; branches=%v", q, viewKind, err, branchErrs)
		}
	}
}
