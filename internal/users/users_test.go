package users

import "testing"

func TestValidateUsername(t *testing.T) {
	for _, username := range []string{"ab", "A_user", "user.name"} {
		if err := ValidateUsername(username); err == nil {
			t.Errorf("ValidateUsername(%q) = nil, want error", username)
		}
	}
	if err := ValidateUsername("alice"); err != nil {
		t.Errorf("ValidateUsername(\"alice\") = %v, want nil", err)
	}
}

func TestPasswordRoundtrip(t *testing.T) {
	password := "correct horse battery"
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	ok, err := VerifyPassword(password, hash)
	if err != nil {
		t.Fatalf("VerifyPassword(correct): %v", err)
	}
	if !ok {
		t.Error("VerifyPassword(correct) = false, want true")
	}
	ok, err = VerifyPassword("incorrect horse battery", hash)
	if err != nil {
		t.Fatalf("VerifyPassword(wrong): %v", err)
	}
	if ok {
		t.Error("VerifyPassword(wrong) = true, want false")
	}
}

func TestLanguageRegistry(t *testing.T) {
	want := []string{"ro", "en", "de", "fr", "es", "it", "pt", "pl", "nl", "hu"}
	if len(LanguageRegistry) != len(want) {
		t.Fatalf("len(LanguageRegistry) = %d, want %d", len(LanguageRegistry), len(want))
	}
	for i, code := range want {
		if LanguageRegistry[i].Code != code {
			t.Errorf("LanguageRegistry[%d].Code = %q, want %q", i, LanguageRegistry[i].Code, code)
		}
	}
}
