package blizzardapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBlizzardAPIClientMock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "tok123"})
		case GuardPath:
			w.Header().Set("Battlenet-Namespace", ExpectedResolvedNamespace)
			_, _ = w.Write([]byte(`{"classes":[]}`))
		case "/data/wow/achievement/index":
			_, _ = w.Write([]byte(`{"achievements":[{"id":1}]}`))
		case "/data/wow/achievement/1":
			_, _ = w.Write([]byte(`{"id":1,"name":"Test"}`))
		case "/data/wow/item-set/index":
			_, _ = w.Write([]byte(`{"item_sets":[]}`))
		case "/data/wow/talent/index":
			_, _ = w.Write([]byte(`{"talents":[]}`))
		case "/data/wow/talent-tree/index":
			_, _ = w.Write([]byte(`{"spec_talent_trees":[],"class_talent_trees":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	rep, err := ImportToPG(context.Background(), nil, Options{
		Host:         srv.URL,
		TokenURL:     srv.URL + "/token",
		ClientID:     "id",
		ClientSecret: "sec",
		CacheDir:     t.TempDir(),
		RPS:          100,
	})
	if err != nil {
		t.Fatalf("ImportToPG: %v", err)
	}
	if rep.Counts["achievement"] != 1 || rep.Build != ExpectedBuild {
		t.Fatalf("unexpected report: %+v", rep)
	}
}
