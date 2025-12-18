package crypto

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
)

// KeyPair represents an Ed25519 key pair
type KeyPair struct {
	PublicKey  ed25519.PublicKey  `json:"public_key"`
	PrivateKey ed25519.PrivateKey `json:"private_key"`
}

// GenerateKeyPair generates a new Ed25519 key pair
func GenerateKeyPair() (*KeyPair, error) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("failed to generate key pair: %w", err)
	}

	return &KeyPair{
		PublicKey:  publicKey,
		PrivateKey: privateKey,
	}, nil
}

// SaveKeyPair saves the key pair to a file
func SaveKeyPair(kp *KeyPair, path string) error {
	data, err := json.MarshalIndent(map[string]string{
		"public_key":  base64.StdEncoding.EncodeToString(kp.PublicKey),
		"private_key": base64.StdEncoding.EncodeToString(kp.PrivateKey),
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal key pair: %w", err)
	}

	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("failed to write key pair: %w", err)
	}

	return nil
}

// LoadKeyPair loads a key pair from a file
func LoadKeyPair(path string) (*KeyPair, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read key pair: %w", err)
	}

	var keys map[string]string
	if err := json.Unmarshal(data, &keys); err != nil {
		return nil, fmt.Errorf("failed to unmarshal key pair: %w", err)
	}

	publicKey, err := base64.StdEncoding.DecodeString(keys["public_key"])
	if err != nil {
		return nil, fmt.Errorf("failed to decode public key: %w", err)
	}

	privateKey, err := base64.StdEncoding.DecodeString(keys["private_key"])
	if err != nil {
		return nil, fmt.Errorf("failed to decode private key: %w", err)
	}

	return &KeyPair{
		PublicKey:  ed25519.PublicKey(publicKey),
		PrivateKey: ed25519.PrivateKey(privateKey),
	}, nil
}

// Sign creates a signature for the given message
func Sign(message []byte, privateKey ed25519.PrivateKey) string {
	signature := ed25519.Sign(privateKey, message)
	return base64.StdEncoding.EncodeToString(signature)
}

// Verify checks if a signature is valid for the given message and public key
func Verify(message []byte, signatureStr string, publicKeyStr string) (bool, error) {
	signature, err := base64.StdEncoding.DecodeString(signatureStr)
	if err != nil {
		return false, fmt.Errorf("failed to decode signature: %w", err)
	}

	publicKey, err := base64.StdEncoding.DecodeString(publicKeyStr)
	if err != nil {
		return false, fmt.Errorf("failed to decode public key: %w", err)
	}

	return ed25519.Verify(ed25519.PublicKey(publicKey), message, signature), nil
}

// PublicKeyToString converts a public key to base64 string
func PublicKeyToString(key ed25519.PublicKey) string {
	return base64.StdEncoding.EncodeToString(key)
}
