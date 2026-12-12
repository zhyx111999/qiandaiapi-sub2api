//go:build unit

package routes

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestQiandaiGPT63Catalog(t *testing.T) {
	const id = "gpt-6.3-astra"
	const previous = "gpt-6.2-astra"
	newPool := func() *unionFixture {
		f := newUnionFixture()
		f.key.GroupIDs = []int64{1}
		f.accounts.groups[1] = []service.Account{
			{ID: 101, Platform: service.PlatformOpenAI, Type: service.AccountTypeOAuth, Status: service.StatusActive, Schedulable: true},
			{ID: 102, Platform: service.PlatformOpenAI, Type: service.AccountTypeOAuth, Status: service.StatusActive, Schedulable: true, Extra: map[string]any{"openai_passthrough": true}},
		}
		return f
	}
	t.Run("ordinary list and retrieve", func(t *testing.T) {
		r := newPool().router(t, "", nil, nil)
		for _, path := range []string{"/v1/models", "/models"} {
			ids := unionIDs(t, unionRequest(r, http.MethodGet, path))
			require.Contains(t, ids, id)
			require.Contains(t, ids, previous)
			require.NotContains(t, ids, "gpt-6.3-astra-pro")
			require.NotContains(t, ids, "gpt-6.3-sol")
		}
		w := unionRequest(r, http.MethodGet, "/v1/models/"+id)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var model openai.Model
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &model))
		require.Equal(t, id, model.ID)
		require.Equal(t, "GPT-6.3 Astra", model.DisplayName)
		require.Equal(t, "openai", model.OwnedBy)
	})
	t.Run("allowlist remains authoritative", func(t *testing.T) {
		f := newPool()
		f.groups.groups[1].ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{previous}}
		r := f.router(t, "", nil, nil)
		require.Equal(t, []string{previous}, unionIDs(t, unionRequest(r, http.MethodGet, "/v1/models")))
		require.Equal(t, http.StatusNotFound, unionRequest(r, http.MethodGet, "/v1/models/"+id).Code)
	})
	t.Run("explicit mappings only", func(t *testing.T) {
		f := newUnionFixture()
		f.key.GroupIDs = []int64{1}
		require.ElementsMatch(t, []string{"text-model", "shared-model"}, unionIDs(t, unionRequest(f.router(t, "", nil, nil), http.MethodGet, "/v1/models")))
	})
	t.Run("multi-group union and user denial", func(t *testing.T) {
		f := newPool()
		f.key.GroupIDs = []int64{1, 2}
		f.groups.groups[1].ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{id, previous}}
		f.accounts.groups[2][0].Credentials = map[string]any{"model_mapping": map[string]any{id: id}}
		list := func() []string {
			return unionIDs(t, unionRequest(f.router(t, "", nil, nil), http.MethodGet, "/v1/models"))
		}
		require.ElementsMatch(t, []string{id, previous}, list())
		f.rates.denied[1] = []string{id}
		require.ElementsMatch(t, []string{id, previous}, list())
		f.rates.denied[2] = []string{id}
		require.Equal(t, []string{previous}, list())
	})
}
