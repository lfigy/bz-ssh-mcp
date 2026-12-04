package vault

import "testing"

func TestEncryptDecryptRoundTrip(t *testing.T) {
	cases := []string{
		"",
		"super-secret-password-123!",
		"-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXktdjEAAAA=\n-----END OPENSSH PRIVATE KEY-----",
		"中文密码测试🔐",
	}

	for _, tc := range cases {
		enc, err := EncryptString(tc)
		if err != nil {
			t.Fatalf("EncryptString(%q) failed: %v", tc, err)
		}
		if tc == "" && enc != "" {
			t.Fatalf("expected empty ciphertext for empty input, got %q", enc)
		}
		if tc != "" && enc == tc {
			t.Fatalf("ciphertext should not equal plaintext")
		}
		dec, err := DecryptString(enc)
		if err != nil {
			t.Fatalf("DecryptString failed: %v", err)
		}
		if dec != tc {
			t.Fatalf("round-trip mismatch: got %q, want %q", dec, tc)
		}
	}
}
