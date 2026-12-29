package formatter

import (
	"strings"

	"github.com/jorwoods/sqlfmt/parser"
)

// passThroughComments re-inserts the input's block comments and own-line
// comments into output, the rendered SQL (which has no comments), with
// their text unchanged. It runs after every other pass, so nothing that
// rewrites the rendered text can touch a comment.
//
// Each comment is anchored to the first token after it in the input and
// inserted before that token's counterpart in the output; the guard's
// normalized token sequences pair them up one to one. A comment that sits
// on its own line in the input goes on its own line, indented to that
// token's column -- breaking the line first if the token is mid-line. A
// block comment with code beside it stays inline, just before the token.
//
// Trailing line comments (code before them on the same line) aren't
// handled yet; they're left out, so Format refuses input that has one.
// If the token sequences don't pair up, output is returned unchanged and
// Format refuses it.
func passThroughComments(input, output string, rules RulesConfig) string {
	inTokens, inComments, err := lexForGuard(input, rules)
	if err != nil || len(inComments) == 0 {
		return output
	}
	outTokens, outComments, err := lexForGuard(output, rules)
	if err != nil || len(outComments) > 0 {
		return output
	}
	in, out := normalizeGuardTokens(inTokens, rules), normalizeGuardTokens(outTokens, rules)
	if len(in) != len(out) {
		return output
	}
	for i := range in {
		if in[i].key != out[i].key {
			return output
		}
	}

	src := []rune(input)
	var inserts []commentInsert
	anchor := 0
	for _, c := range inComments {
		ownLine, trailing := commentPlacement(src, c)
		if trailing {
			continue
		}
		for anchor < len(in) && in[anchor].start < c.start {
			anchor++
		}
		inserts = append(inserts, commentInsert{anchor: anchor, text: c.text, ownLine: ownLine})
	}

	// Apply from the last anchor back, so earlier offsets stay valid;
	// comments sharing an anchor are inserted together, in input order.
	result := []rune(output)
	for end := len(inserts); end > 0; {
		start := end - 1
		for start > 0 && inserts[start-1].anchor == inserts[end-1].anchor {
			start--
		}
		result = insertComments(result, out, inserts[start:end])
		end = start
	}
	return string(result)
}

type commentInsert struct {
	anchor  int // index into the normalized output tokens; len means end of output
	text    string
	ownLine bool
}

// commentPlacement reports whether comment c is alone on its line(s) in
// src, or is a line comment trailing code on the same line.
func commentPlacement(src []rune, c guardItem) (ownLine, trailing bool) {
	startsLine := true
	for i := c.start - 1; i >= 0 && src[i] != '\n'; i-- {
		if src[i] != ' ' && src[i] != '\t' && src[i] != '\r' {
			startsLine = false
			break
		}
	}
	if c.ttype != parser.SnowflakeLexerSQL_COMMENT {
		// a line comment runs to the end of its line
		return startsLine, !startsLine
	}
	restBlank := true
	for i := c.stop + 1; i < len(src) && src[i] != '\n'; i++ {
		if src[i] != ' ' && src[i] != '\t' && src[i] != '\r' {
			restBlank = false
			break
		}
	}
	return startsLine && restBlank, false
}

// insertComments inserts the comments in group, which share an anchor,
// before that anchor token in out (or at the end of out).
func insertComments(out []rune, tokens []guardItem, group []commentInsert) []rune {
	anchor := group[0].anchor
	if anchor == len(tokens) {
		body := strings.TrimRight(string(out), " \t\r\n")
		tail := string(out)[len(body):]
		for _, c := range group {
			body += "\n" + c.text
		}
		return []rune(body + tail)
	}

	p := tokens[anchor].start
	lineStart := p
	for lineStart > 0 && out[lineStart-1] != '\n' {
		lineStart--
	}
	col := p - lineStart
	atLineStart := strings.TrimSpace(string(out[lineStart:p])) == ""
	indent := strings.Repeat(" ", col)

	var b strings.Builder
	hasOwnLine := false
	for _, c := range group {
		if c.ownLine {
			b.WriteString(c.text + "\n" + indent)
			hasOwnLine = true
		} else {
			b.WriteString(c.text + " ")
		}
	}

	at := p
	insert := b.String()
	if hasOwnLine && !atLineStart {
		// break the line before the token, dropping the space before it
		for at > lineStart && (out[at-1] == ' ' || out[at-1] == '\t') {
			at--
		}
		insert = "\n" + indent + insert
	}
	result := make([]rune, 0, len(out)+len(insert))
	result = append(result, out[:at]...)
	result = append(result, []rune(insert)...)
	return append(result, out[p:]...)
}
