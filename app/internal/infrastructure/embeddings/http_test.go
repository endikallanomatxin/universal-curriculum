package embeddings

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEndpointFormats(t *testing.T) {
	for _, body := range []string{`{"data":[{"embedding":[1,2]}]}`, `{"embeddings":[[1,2]]}`} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var input map[string]string
			if json.NewDecoder(r.Body).Decode(&input) != nil || input["model"] != "model" || input["input"] != "query" {
				t.Error("wrong request")
			}
			fmt.Fprint(w, body)
		}))
		c, err := New(s.URL, "model", "", "")
		if err != nil {
			t.Fatal(err)
		}
		v, err := c.Embed(t.Context(), "query")
		s.Close()
		if err != nil || len(v) != 2 || v[1] != 2 {
			t.Fatal(v, err)
		}
	}
}
