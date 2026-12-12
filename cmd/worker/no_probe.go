//go:build !acties

package main

// Het standaardimage bevat geen shell en kan geen Forgejo-pipeline uitvoeren.
func initProbe(c *client) (func(), error) { return func() {}, nil }
