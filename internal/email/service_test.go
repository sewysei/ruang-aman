package email

import (
	"strings"
	"testing"
)

func TestVerificationEmailHTMLUsesClickableTextAndEscapesContent(t *testing.T) {
	link := "https://api.example.test/api/auth/verify-email?token=abc&next=1"
	body := verificationEmailHTML("<script>alert(1)</script>", link)
	if strings.Contains(body, "<script>") || strings.Contains(body, ">"+link+"<") {
		t.Fatal("email exposes unescaped content or visible token URL")
	}
	if !strings.Contains(body, `href="https://api.example.test/api/auth/verify-email?token=abc&amp;next=1"`) ||
		!strings.Contains(body, ">Verifikasi Email</a>") || !strings.Contains(body, ">klik di sini</a>") {
		t.Fatal("verification action is missing or URL was not escaped")
	}
}
