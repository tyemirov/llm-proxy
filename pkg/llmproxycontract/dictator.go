package llmproxycontract

// Dictator speech formats and limits describe the model input, in Unicode code
// points after removing controls and folding spaces. A request can span chunks.
const (
	DictatorTextPlain              = "plain"
	DictatorTextHiggsControlTokens = "higgs_control_tokens"
	HiggsChunkCharacters           = 400
	HiggsDenseChunkCharacters      = 130 // Japanese, Korean and Chinese
	HiggsReferenceSeconds          = 30
)

// Public validation codes of the Dictator Speech v1 control grammar.
const (
	higgsError                       = "dictator.synthesis.higgs_tts3."
	DictatorControlMalformed         = higgsError + "control_malformed"
	DictatorControlUnknown           = higgsError + "control_unknown"
	DictatorControlConflict          = higgsError + "control_conflict"
	DictatorControlPlacement         = higgsError + "control_placement"
	DictatorControlSpanTooLong       = higgsError + "control_span_too_long"
	DictatorControlTokenUnsupported  = higgsError + "control_token_unsupported"
	DictatorControlFormatUnsupported = higgsError + "control_format_unsupported"
	DictatorSSMLUnsupported          = higgsError + "ssml_unsupported"
	DictatorLanguageUnsupported      = higgsError + "language_unsupported"
	DictatorReferenceTextRequired    = higgsError + "reference_text_required"
	DictatorMissingText              = "dictator.grpc.voice.missing_text"
)

// DictatorSpeechCode retains only public validation codes, never a provider message.
func DictatorSpeechCode(code string) string {
	switch code {
	case DictatorControlMalformed, DictatorControlUnknown, DictatorControlConflict,
		DictatorControlPlacement, DictatorControlSpanTooLong, DictatorControlTokenUnsupported,
		DictatorControlFormatUnsupported, DictatorSSMLUnsupported, DictatorLanguageUnsupported,
		DictatorReferenceTextRequired, DictatorMissingText:
		return code
	}
	return ""
}
