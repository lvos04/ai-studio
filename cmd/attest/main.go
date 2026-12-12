// Los hulpprogramma. Installeer uitsluitend op een aparte ondertekenplek.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"studio.local/lds/internal/attest"
)

func writeNew(path string, b []byte, mode os.FileMode) error {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if e != nil {
		return errors.New("kies een nieuwe bestandsnaam in een eigen map")
	}
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	if c := f.Close(); e == nil {
		e = c
	}
	if e != nil {
		os.Remove(path)
		return errors.New("schrijven mislukt")
	}
	return nil
}

func read(path string, secret bool) (string, error) {
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Size() > 256 || secret && info.Mode().Perm()&0077 != 0 {
		return "", errors.New("kies een geldig sleutelbestand met beperkte toegang")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return "", errors.New("sleutel niet gelezen")
	}
	return strings.TrimSpace(string(b)), nil
}
func run(args []string) error {
	usage := errors.New("kies nieuw, onderteken of controleer met -privaat, -publiek, -bestand, -doel en -bewijs waar van toepassing")
	if len(args) == 0 {
		return usage
	}
	f := flag.NewFlagSet("lds-attest", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	private := f.String("privaat", "", "Bestand voor eigen privésleutel")
	public := f.String("publiek", "", "Vertrouwd publiek bestand")
	input := f.String("bestand", "", "Te controleren bestand")
	purpose := f.String("doel", "release", "release of inventaris")
	proof := f.String("bewijs", "", "Afzonderlijk handtekeningbestand")
	if f.Parse(args[1:]) != nil || f.NArg() != 0 {
		return usage
	}
	if args[0] == "nieuw" {
		if *private == "" || *public == "" || *private == *public {
			return usage
		}
		pub, priv, e := attest.Keys()
		if e != nil {
			return e
		}
		if e = writeNew(*private, []byte(priv+"\n"), 0600); e != nil {
			return e
		}
		if e = writeNew(*public, []byte(pub+"\n"), 0644); e != nil {
			os.Remove(*private)
			return e
		}
		fmt.Println("Nieuw sleutelpaar geschreven. Houd het privébestand buiten de werkplaats.")
		return nil
	}
	if *proof == "" || *input == "" {
		return usage
	}
	source, e := os.Open(*input)
	if e != nil {
		return errors.New("invoer ontbreekt")
	}
	defer source.Close()
	h := sha256.New()
	if _, e = io.Copy(h, source); e != nil {
		return errors.New("invoer niet leesbaar")
	}
	digest := hex.EncodeToString(h.Sum(nil))
	switch args[0] {
	case "onderteken":
		key, e := read(*private, true)
		if e != nil {
			return e
		}
		d, e := attest.Sign(key, *purpose, digest)
		if e != nil {
			return e
		}
		data, e := json.Marshal(d)
		if e != nil {
			return e
		}
		if e = writeNew(*proof, append(data, '\n'), 0644); e != nil {
			return e
		}
		fmt.Println("Handtekening vastgelegd voor SHA-256", digest)
	case "controleer":
		raw, e := read(*public, false)
		if e != nil {
			return e
		}
		pub, e := attest.Public(raw)
		if e != nil {
			return e
		}
		signed, e := os.Open(*proof)
		if e != nil {
			return errors.New("handtekening ontbreekt")
		}
		defer signed.Close()
		doc, e := attest.Read(signed)
		if e != nil || !attest.Verify(pub, *purpose, digest, doc) {
			return errors.New("handtekening geweigerd")
		}
		fmt.Println("Handtekening bevestigd voor SHA-256", digest)
	default:
		return usage
	}
	return nil
}
func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
