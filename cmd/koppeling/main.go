// Afzonderlijke CLI voor een afgeschermde runtime. Geen opdrachtkanaal.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"studio.local/lds/internal/runtimecheck"
)

func run() error {
	p := runtimecheck.Probe{}
	flag.StringVar(&p.Provider, "dienst", "", "Dienstcode uit Integraties")
	flag.StringVar(&p.Executable, "programma", "", "Absoluut pad van het gecontroleerde programma")
	profile := flag.String("overzicht", "", "Alleen Multica. Eigen, afgeschermde profielmap voor een handmatige leesproef")
	flag.Parse()
	if flag.NArg() != 0 || *profile != "" && p.Provider != "multica" {
		return runtimecheck.ErrProbe
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	r, e := p.Inspect(ctx)
	if e != nil {
		return e
	}
	if *profile != "" {
		r, e = p.Overview(ctx, r, *profile)
		if e != nil {
			return e
		}
	}
	return json.NewEncoder(os.Stdout).Encode(r)
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "Controle afgebroken.", e)
		os.Exit(1)
	}
}
