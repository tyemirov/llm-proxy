package proxy

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	dictator "github.com/tyemirov/llm-proxy/internal/dictatorspeech"
	"github.com/tyemirov/llm-proxy/pkg/llmproxycontract"
	"golang.org/x/text/unicode/norm"
)

// This type carries only the public codes shared with Dictator. It is also an
// invalid media operation so generic consumers can handle it uniformly.
type dictatorSpeechError string

func (code dictatorSpeechError) Error() string { return string(code) }
func (code dictatorSpeechError) Unwrap() error { return errMediaOperationInvalid }

const (
	higgsMalformed         dictatorSpeechError = llmproxycontract.DictatorControlMalformed
	higgsUnknown           dictatorSpeechError = llmproxycontract.DictatorControlUnknown
	higgsConflict          dictatorSpeechError = llmproxycontract.DictatorControlConflict
	higgsPlacement         dictatorSpeechError = llmproxycontract.DictatorControlPlacement
	higgsTooLong           dictatorSpeechError = llmproxycontract.DictatorControlSpanTooLong
	higgsTokenUnsupported  dictatorSpeechError = llmproxycontract.DictatorControlTokenUnsupported
	higgsFormatUnsupported dictatorSpeechError = llmproxycontract.DictatorControlFormatUnsupported
	higgsSSML              dictatorSpeechError = llmproxycontract.DictatorSSMLUnsupported
	higgsLanguage          dictatorSpeechError = llmproxycontract.DictatorLanguageUnsupported
	higgsReference         dictatorSpeechError = llmproxycontract.DictatorReferenceTextRequired
	dictatorMissingText    dictatorSpeechError = llmproxycontract.DictatorMissingText
	higgsPause                                 = "<|prosody:pause|>"
	higgsLongPause                             = "<|prosody:long_pause|>"
)

// P003 pins the provider vocabulary. Interpretation and selection belong to the
// caller. The gateway only checks which values may coexist in a delivery stack.
type higgsGroup uint8

const (
	higgsEmotion higgsGroup = 1 << iota
	higgsStyle
	higgsSpeed
	higgsPitch
	higgsExpression
	higgsSilence
	higgsSound
)

var (
	higgsToken     = regexp.MustCompile(`<\|([a-z_]+:[a-z_]+)\|>`)
	dictatorMarkup = regexp.MustCompile(`(?i)</?(?:speak|break|prosody|audio|emphasis|lang|lexicon|lookup|mark|meta|metadata|p|phoneme|s|say-as|sub|token|voice|w)(?:[^\p{L}\p{N}_]|$)`)
	higgsTokens    = func() map[string]higgsGroup {
		tokens := make(map[string]higgsGroup)
		declare := func(group higgsGroup, family, values string) {
			for _, value := range strings.Fields(values) {
				tokens[family+":"+value] = group
			}
		}
		declare(higgsEmotion, "emotion", "affection amusement anger arousal awe bitterness confusion contemplation contentment determination disgust elation enthusiasm fear helplessness longing pride relief sadness shame surprise")
		declare(higgsStyle, "style", "singing shouting whispering")
		declare(higgsSpeed, "prosody", "speed_very_slow speed_slow speed_fast speed_very_fast")
		declare(higgsPitch, "prosody", "pitch_low pitch_high")
		declare(higgsExpression, "prosody", "expressive_high expressive_low")
		declare(higgsSilence, "prosody", "pause long_pause")
		declare(higgsSound, "sfx", "cough laughter crying screaming burping humming sigh sniff sneeze")
		return tokens
	}()
)

// Match Dictator's Unicode cleanup for detection only. The submitted bytes
// remain unchanged. Removing well-formed tokens first prevents normalized or
// hidden syntax from becoming a new control.
func normalizedSpeechSyntax(text string) string {
	visible := strings.Map(func(r rune) rune {
		if r == 0x7f || (r < 0x20 && r != '\n' && r != '\r') {
			return -1
		}
		return r
	}, text)
	return norm.NFKC.String(visible)
}

func hasHiggsDelimiter(text string) bool {
	return strings.Contains(text, "<|") || strings.Contains(text, "|>")
}

func dictatorLiteral(text string, reserved dictatorSpeechError) error {
	visible := normalizedSpeechSyntax(text)
	if hasHiggsDelimiter(visible) {
		return reserved
	}
	if dictatorMarkup.MatchString(visible) {
		return higgsSSML
	}
	return nil
}

func dictatorHasSpeech(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) })
}

func dictatorSpeechTarget(model, text string, controls dictatorCanonicalControls) (dictator.SynthesisTextFormat, error) {
	const invalid = dictator.SynthesisTextFormat_SYNTHESIS_TEXT_FORMAT_UNSPECIFIED
	if controls.TextFormat == llmproxycontract.DictatorTextHiggsControlTokens && model != ModelNameDictatorHiggsTTS3 {
		return invalid, higgsFormatUnsupported
	}
	language, _, _ := strings.Cut(strings.ReplaceAll(strings.ToLower(controls.Language), "_", "-"), "-")
	if model == ModelNameDictatorHiggsTTS3 {
		if !slices.Contains(dictatorHiggsLanguages, language) {
			return invalid, higgsLanguage
		}
		if controls.SampleRateHz != 24000 && controls.SampleRateHz != 48000 {
			return invalid, errMediaOperationInvalid
		}
	} else if model != ModelNameDictatorPocketTTS || !slices.Contains(dictatorPocketLanguages, controls.Language) || controls.SampleRateHz != dictatorPocketSampleRateHz {
		return invalid, errMediaOperationInvalid
	}
	switch controls.TextFormat {
	case llmproxycontract.DictatorTextPlain:
		if err := dictatorLiteral(text, higgsTokenUnsupported); err != nil {
			return invalid, err
		}
		if !dictatorHasSpeech(text) {
			return invalid, dictatorMissingText
		}
		return dictator.SynthesisTextFormat_SYNTHESIS_TEXT_FORMAT_PLAIN_TEXT, nil
	case llmproxycontract.DictatorTextHiggsControlTokens:
		if err := validateHiggsControls(language, text); err != nil {
			return invalid, err
		}
		return dictator.SynthesisTextFormat_SYNTHESIS_TEXT_FORMAT_HIGGS_CONTROL_TOKENS, nil
	case "ssml":
		return invalid, higgsSSML
	default:
		return invalid, errMediaOperationInvalid
	}
}

func validateHiggsControls(language, text string) error {
	if err := dictatorLiteral(higgsToken.ReplaceAllString(text, ""), higgsMalformed); err != nil {
		return err
	}
	limit := llmproxycontract.HiggsChunkCharacters
	switch language {
	case "ja", "ko", "zh":
		limit = llmproxycontract.HiggsDenseChunkCharacters
	}
	hasSentence, missingSpeech := false, false
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("\r\n\v\f\x1c\x1d\x1e\u0085\u2028\u2029", r) }) {
		line = strings.TrimSpace(line)
		for line != "" {
			end := higgsSentenceEnd(line)
			// Dictator checks for missing speech after parsing all controls.
			// Dictator treats the unit separator as whitespace within a
			// sentence but not when looking for a sentence boundary.
			sentence := strings.TrimSpace(strings.ReplaceAll(line[:end], "\x1f", " "))
			if sentence == "" {
				line = strings.TrimSpace(line[end:])
				continue
			}
			hasSentence = true
			if err := validateHiggsSentence(sentence, limit); err == dictatorMissingText {
				missingSpeech = true
			} else if err != nil {
				return err
			}
			line = strings.TrimSpace(line[end:])
		}
	}
	if !hasSentence || missingSpeech {
		return dictatorMissingText
	}
	return nil
}

// A closing quote stays in the preceding sentence. East Asian stops and a
// control immediately after a stop also create a boundary with no whitespace.
func higgsSentenceEnd(line string) int {
	var stop rune
	var closingQuote int
	for offset, r := range line {
		if offset < closingQuote {
			continue
		}
		switch stop {
		case '.', '!', '?', '…':
			if strings.ContainsRune("\"“”'’»）)]」』", r) {
				continue
			}
			if unicode.IsSpace(r) {
				// In French dialogue the space before » belongs to the
				// quotation. Scan it once and keep the original bytes.
				tail := strings.TrimLeftFunc(line[offset:], unicode.IsSpace)
				if strings.HasPrefix(tail, "»") {
					closingQuote = len(line) - len(tail)
					continue
				}
				return offset
			}
			if strings.HasPrefix(line[offset:], "<|") {
				return offset
			}
		case '。', '！', '？':
			if strings.ContainsRune("」』”", r) {
				continue
			}
			return offset
		}
		stop = r
	}
	return len(line)
}

func validateHiggsSentence(sentence string, limit int) error {
	var used higgsGroup
	prefix, previousPause := 0, 0
	for _, match := range higgsToken.FindAllStringSubmatchIndex(sentence, -1) {
		start, end := match[0], match[1]
		before, _ := utf8.DecodeLastRuneInString(sentence[:start])
		after, _ := utf8.DecodeRuneInString(sentence[end:])
		group := higgsTokens[sentence[match[2]:match[3]]]
		switch group {
		case 0:
			return higgsUnknown
		case higgsSilence:
			if (!unicode.IsSpace(before) && !unicode.IsSpace(after)) || !dictatorHasSpeech(higgsToken.ReplaceAllString(sentence[previousPause:start], "")) {
				return higgsPlacement
			}
			previousPause = end
		case higgsSound:
			if (start != prefix && start != previousPause && !unicode.IsSpace(before)) || !unicode.IsLetter(after) {
				return higgsPlacement
			}
		default:
			if start != prefix {
				return higgsPlacement
			}
			if used&group != 0 {
				return higgsConflict
			}
			used |= group
			prefix = end
		}
	}
	first, _ := utf8.DecodeRuneInString(sentence[prefix:])
	if prefix != 0 && (prefix == len(sentence) || unicode.IsSpace(first)) {
		return higgsPlacement
	}
	if previousPause != 0 && !dictatorHasSpeech(higgsToken.ReplaceAllString(sentence[previousPause:], "")) {
		return higgsPlacement
	}
	return validateHiggsPhrases(sentence[prefix:], limit)
}

// A pause and the two adjoining words form one indivisible phrase. Dictator
// balances longer unmarked words and packs phrases within its language limit.
// Check every resulting chunk for speech without synthesizing or rewriting it.
func validateHiggsPhrases(body string, limit int) error {
	var length int
	var spoken, missingSpeech bool
	appendPart := func(text string, width int) {
		if length != 0 && length+1+width > limit {
			missingSpeech = missingSpeech || !spoken
			length, spoken = 0, false
		}
		if length != 0 {
			length++
		}
		length += width
		spoken = spoken || dictatorHasSpeech(text)
	}
	words := strings.Fields(body)
	start := 0
	for index, word := range words {
		if index+1 < len(words) {
			next := words[index+1]
			// A spaced dash or quotation mark is part of the phrase beside
			// it. Punctuation cannot take the place of a spoken word.
			if strings.HasSuffix(word, higgsPause) || strings.HasSuffix(word, higgsLongPause) ||
				strings.HasPrefix(next, higgsPause) || strings.HasPrefix(next, higgsLongPause) ||
				!dictatorHasSpeech(higgsToken.ReplaceAllString(word, "")) || !dictatorHasSpeech(higgsToken.ReplaceAllString(next, "")) {
				continue
			}
		}
		phrase := strings.Join(words[start:index+1], " ")
		start = index + 1
		visible := strings.Join(strings.Fields(higgsToken.ReplaceAllString(phrase, "")), " ")
		width := utf8.RuneCountInString(visible)
		if width <= limit {
			appendPart(visible, width)
			continue
		}
		if strings.Contains(phrase, "<|") {
			return higgsTooLong
		}
		symbols := []rune(visible)
		count := (width + limit - 1) / limit
		step := (width + count - 1) / count
		for offset := 0; offset < width; offset += step {
			part := symbols[offset:min(offset+step, width)]
			appendPart(string(part), len(part))
		}
	}
	if !spoken || missingSpeech {
		return dictatorMissingText
	}
	return nil
}
