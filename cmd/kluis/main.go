// Standaardinvoer begint met een URL-veilige base64-sleutel zonder padding, gevolgd door een regelovergang.
package main

import (
	"bufio"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
	"studio.local/lds/internal/vault"
)

func run() error {
	if len(os.Args) != 2 {
		return errors.New("kies bewaar of herstel")
	}
	in := bufio.NewReader(os.Stdin)
	line, err := in.ReadSlice('\n')
	if err != nil || len(line) > 64 {
		return errors.New("herstelsleutel ontbreekt")
	}
	key, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(string(line)))
	if err != nil {
		return errors.New("ongeldige sleutelindeling")
	}
	root := "/data"
	if os.Geteuid() == 568 {
		if os.Getegid() != 568 {
			return errors.New("ongeldig wizardprofiel")
		}
		root = "/appdata/lds"
		if os.Args[1] == "herstel" {
			entries, err := os.ReadDir("/appdata")
			if err != nil || len(entries) != 0 {
				return errors.New("herstel vereist een lege appdataset")
			}
			if err = os.Mkdir(root, 0700); err != nil {
				return err
			}
		}
	}
	switch os.Args[1] {
	case "bewaar":
		return vault.Backup(root, os.Stdout, key)
	case "herstel":
		return vault.Restore(root, in, key, vault.MaxRestore)
	default:
		return errors.New("onbekende opdracht")
	}
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "Kopie geweigerd.", e)
		os.Exit(1)
	}
}
