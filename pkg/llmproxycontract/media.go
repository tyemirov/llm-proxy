package llmproxycontract

import "strings"

// ValidMediaTypeHeader checks presence and HTTP field safety. The gateway
// determines whether the declaration is a supported media type.
func ValidMediaTypeHeader(value string) bool {
	return strings.TrimSpace(value) != "" && strings.IndexFunc(value, func(character rune) bool {
		return character < ' ' && character != '\t' || character == 0x7f
	}) == -1
}
