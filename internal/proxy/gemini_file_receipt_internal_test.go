package proxy

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func TestGeminiFileReceiptRejectsUnverifiedMetadata(t *testing.T) {
	const baseURL = "https://provider.test/v1beta"
	digest := sha256.Sum256([]byte("a"))
	attachment := messageMedia{sizeBytes: 1, mimeType: "audio/mp4", contentSHA256: hex.EncodeToString(digest[:])}
	encode := base64.StdEncoding.EncodeToString
	valid := geminiFile{
		Name: "files/recording", URI: baseURL + "/files/recording", State: "ACTIVE", MIMEType: "audio/m4a", SizeBytes: "1",
		SHA256Hash: encode([]byte(attachment.contentSHA256)),
	}
	for _, test := range []struct {
		name, code string
		change     func(*geminiFile)
	}{
		{"invalid size", "size", func(file *geminiFile) { file.SizeBytes = "invalid" }},
		{"wrong size", "size", func(file *geminiFile) { file.SizeBytes = "2" }},
		{"wrong MIME type", "mime_type", func(file *geminiFile) { file.MIMEType = "audio/mp4" }},
		{"invalid name", "identity", func(file *geminiFile) { file.Name = "files/a/b" }},
		{"foreign URI", "identity", func(file *geminiFile) { file.URI = "https://other.test/v1beta/files/recording" }},
		{"wrong URI", "identity", func(file *geminiFile) { file.URI = baseURL + "/files/other" }},
		{"wrong path", "identity", func(file *geminiFile) { file.URI = baseURL + "/other/files/recording" }},
		{"query", "identity", func(file *geminiFile) { file.URI += "?private" }},
		{"missing digest", "digest_encoding", func(file *geminiFile) { file.SHA256Hash = "" }},
		{"invalid base64", "digest_encoding", func(file *geminiFile) { file.SHA256Hash = "!" }},
		{"extra newline", "digest_encoding", func(file *geminiFile) { file.SHA256Hash += "\n" }},
		{"binary digest", "digest_encoding", func(file *geminiFile) { file.SHA256Hash = encode(digest[:]) }},
		{"upper case", "digest_encoding", func(file *geminiFile) { file.SHA256Hash = encode([]byte(strings.ToUpper(attachment.contentSHA256))) }},
		{"different digest", "digest_mismatch", func(file *geminiFile) { file.SHA256Hash = encode([]byte(strings.Repeat("0", 64))) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			file := valid
			test.change(&file)
			result, err := validatedGeminiFileObject(file, &attachment, baseURL)
			_, _, retryable, upstream, codes := providerFailureMetadata(err)
			if result != (geminiFile{}) || !errors.Is(err, ErrProviderAPI) || err.Error() != ErrProviderAPI.Error() || upstream || retryable || len(codes) != 1 || codes[0] != "gemini_file."+test.code {
				t.Fatalf("receipt returned=%v error=%v retryable=%v upstream=%v codes=%v", result != (geminiFile{}), err, retryable, upstream, codes)
			}
		})
	}
}
