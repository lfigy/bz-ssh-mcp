//go:build windows

package vault

import (
	"encoding/base64"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// EncryptString protects a plaintext secret using the current Windows user's DPAPI key
// and returns a base64-encoded ciphertext string.
func EncryptString(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	raw := []byte(plain)
	in := windows.DataBlob{
		Size: uint32(len(raw)),
		Data: &raw[0],
	}
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", fmt.Errorf("dpapi encrypt: %w", err)
	}
	defer func() {
		if out.Data != nil {
			_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
		}
	}()

	encrypted := make([]byte, out.Size)
	copy(encrypted, unsafe.Slice(out.Data, out.Size))
	return base64.StdEncoding.EncodeToString(encrypted), nil
}

// DecryptString unprotects a base64-encoded DPAPI ciphertext string.
func DecryptString(cipherB64 string) (string, error) {
	if cipherB64 == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(cipherB64)
	if err != nil {
		return "", fmt.Errorf("dpapi base64 decode: %w", err)
	}
	if len(raw) == 0 {
		return "", nil
	}
	in := windows.DataBlob{
		Size: uint32(len(raw)),
		Data: &raw[0],
	}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", fmt.Errorf("dpapi decrypt: %w", err)
	}
	defer func() {
		if out.Data != nil {
			_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
		}
	}()

	plain := make([]byte, out.Size)
	copy(plain, unsafe.Slice(out.Data, out.Size))
	return string(plain), nil
}
