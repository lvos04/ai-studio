// Uitgaande stdio-adapter voor één afzonderlijke, tijdelijk toegewezen taak.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"studio.local/lds/internal/broker"
)

func main() {
	file := flag.String("sessie", "", "Beschermd sessiebestand voor één taak")
	flag.Parse()
	client, e := broker.Open(*file)
	if e != nil {
		fmt.Fprintln(os.Stderr, "Ongeldige of verlopen taaksessie.")
		os.Exit(1)
	}
	defer client.HTTP.CloseIdleConnections()
	ctx, cancel := context.WithDeadline(context.Background(), client.Lease.Until)
	defer cancel()
	go func() { <-ctx.Done(); _ = os.Stdin.Close() }()
	if e = broker.Serve(ctx, os.Stdin, os.Stdout, client.Execute); e != nil && ctx.Err() == nil {
		fmt.Fprintln(os.Stderr, "Invoerstroom gestopt.")
		os.Exit(1)
	}
}
