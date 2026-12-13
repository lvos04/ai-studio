package vault

// SealSecret bindt een geheim aan het doel waarvoor het werd aangemaakt.
func SealSecret(key []byte, purpose string, plain []byte) ([]byte, error) {
	a, err := crypt(key)
	if err != nil {
		return nil, err
	}
	return a.Seal(nil, nil, plain, []byte(purpose)), nil
}

func OpenSecret(key []byte, purpose string, sealed []byte) ([]byte, error) {
	a, err := crypt(key)
	if err != nil {
		return nil, err
	}
	return a.Open(nil, nil, sealed, []byte(purpose))
}
