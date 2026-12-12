package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"studio.local/lds/internal/artifact"
	"studio.local/lds/internal/gitstore"
)

func TestBevestigingVertraagdEnAfwijkend(t *testing.T) {
	for _, mode := range []string{"later", "andere", "verboden", "annulering"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			want := strings.Repeat("a", 40)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				i := calls.Add(1)
				actual := want
				switch mode {
				case "later":
					if i == 1 {
						w.WriteHeader(404)
						return
					}
				case "andere":
					actual = strings.Repeat("b", 40)
				case "verboden":
					w.WriteHeader(403)
					return
				case "annulering":
					cancel()
					w.WriteHeader(404)
					return
				}
				fmt.Fprintf(w, `{"commit":{"id":%q}}`, actual)
			}))
			defer srv.Close()
			c := Client{Base: srv.URL, User: "test", http: srv.Client()}
			e := c.confirmRef(ctx, artifact.ID(), "main", want)
			if mode == "later" {
				if e != nil || calls.Load() != 2 {
					t.Fatal("niet gewacht op bevestiging", e)
				}
			} else if e == nil || calls.Load() != 1 || mode == "andere" && !errors.Is(e, gitstore.ErrConflict) {
				t.Fatal("te lang gewacht of onjuiste bevestiging")
			}
		})
	}
}
