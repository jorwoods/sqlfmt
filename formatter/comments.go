package formatter

import (
	"sort"
	"strings"

	"github.com/jorwoods/sqlfmt/parser"
)

// passThroughComments re-inserts the input's comments into output, the
// rendered SQL (which has no comments), with their text unchanged. It runs after every other pass, so nothing that
// rewrites the rendered text can touch a comment.
//
// Each comment is anchored to the first token after it in the input and
// inserted before that token's counterpart in the output; the guard's
// normalized token sequences pair them up one to one. A comment that sits
// on its own line in the input goes on its own line, indented to that
// token's column -- breaking the line first if the token is mid-line. A
// block comment with code beside it stays inline, just before the token.
//
// A trailing line comment (code before it on its line) is anchored to the
// token before it instead, and goes back at the end of that token's line;
// code the renderer put after it on that line moves to the next line (see
// insertTrailingComment). If the token sequences don't pair up, output is
// returned unchanged and Format refuses it.
//
// Tokens the guard doesn't compare, because a rule may add them (AS, ASC;
// see normalizeGuardTokens), aren't paired, but a comment next to one
// stays on its side of it (#59): uncomparedBetween counts those between
// the comment and its anchor in the input, and the comment is placed past
// as many of the output's.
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
	outLen := len([]rune(output))
	inUncompared, outUncompared := uncompared(inTokens, in), uncompared(outTokens, out)
	var inserts []commentInsert
	var trailers []trailingComment
	anchor := 0
	for _, c := range inComments {
		ownLine, trailing := commentPlacement(src, c)
		for anchor < len(in) && in[anchor].start < c.start {
			anchor++
		}
		// The output's uncompared tokens between the anchor's neighbours.
		gap := uncomparedBetween(outUncompared, gapStart(out, anchor), gapEnd(out, anchor, outLen))
		if trailing && anchor > 0 {
			// belongs with the code before it on its line, and after the
			// uncompared tokens between that code and the comment
			pos := out[anchor-1].stop + 1
			if j := len(uncomparedBetween(inUncompared, in[anchor-1].stop+1, c.start)); j > 0 && j <= len(gap) {
				pos = gap[j-1].stop + 1
			}
			trailers = append(trailers, trailingComment{after: anchor - 1, pos: pos, text: c.text})
			continue
		}
		// before the anchor, and before the uncompared tokens between the
		// comment and the anchor
		pos := outLen // the end of the output
		if anchor < len(out) {
			pos = out[anchor].start
		}
		if k := len(uncomparedBetween(inUncompared, c.stop+1, gapEnd(in, anchor, len(src)))); k > 0 && k <= len(gap) {
			pos = gap[len(gap)-k].start
		}
		inserts = append(inserts, commentInsert{pos: pos, text: c.text, ownLine: ownLine})
	}

	// Each insertion is applied at a rune position in the output, from the
	// last position back, so earlier positions stay valid. Comments sharing
	// an anchor are inserted together, in input order. At the same position
	// an own-line comment goes first, so a trailing comment then lands
	// before its line break.
	type op struct {
		pos      int
		trailing bool
		apply    func([]rune) []rune
	}
	var ops []op
	for end := len(inserts); end > 0; {
		start := end - 1
		for start > 0 && inserts[start-1].pos == inserts[end-1].pos {
			start--
		}
		group := inserts[start:end]
		pos := group[0].pos
		ops = append(ops, op{pos: pos, apply: func(r []rune) []rune { return insertComments(r, pos, group) }})
		end = start
	}
	for _, tc := range trailers {
		tc := tc
		pos := trailingCommentPos(out, tc.after, tc.pos)
		ops = append(ops, op{pos: pos, trailing: true, apply: func(r []rune) []rune { return insertTrailingComment(r, pos, tc.text) }})
	}
	sort.SliceStable(ops, func(i, j int) bool {
		if ops[i].pos != ops[j].pos {
			return ops[i].pos > ops[j].pos
		}
		return !ops[i].trailing && ops[j].trailing
	})
	result := []rune(output)
	for _, o := range ops {
		result = o.apply(result)
	}
	return string(result)
}

// trailingComment is a line comment that follows code on its line, to be
// put back after its counterpart of the token at index after.
type trailingComment struct {
	after int // index into the normalized output tokens
	pos   int // where it goes: after that token, or after uncompared tokens following it
	text  string
}

// trailingCommentPos returns where a trailing comment after token after
// goes: at pos (just past that token, or past uncompared tokens after it),
// or after any commas directly following, so the comment can never swallow
// a comma (`a, -- note`).
func trailingCommentPos(tokens []guardItem, after, pos int) int {
	for k := after + 1; k < len(tokens) && tokens[k].ttype == parser.SnowflakeLexerCOMMA && tokens[k].start == pos; k++ {
		pos = tokens[k].stop + 1
	}
	return pos
}

// insertTrailingComment puts text at pos, at the end of its line. Anything
// after pos on that line moves to the next line at the same column, so a
// line comment can't comment it out.
func insertTrailingComment(out []rune, pos int, text string) []rune {
	lineStart := pos
	for lineStart > 0 && out[lineStart-1] != '\n' {
		lineStart--
	}
	lineEnd := pos
	for lineEnd < len(out) && out[lineEnd] != '\n' {
		lineEnd++
	}
	restStart := pos
	for restStart < lineEnd && (out[restStart] == ' ' || out[restStart] == '\t') {
		restStart++
	}
	insert := " " + text
	tail := out[lineEnd:]
	if restStart < lineEnd {
		insert += "\n" + strings.Repeat(" ", restStart-lineStart)
		tail = out[restStart:]
	}
	result := make([]rune, 0, len(out)+len(insert))
	result = append(result, out[:pos]...)
	result = append(result, []rune(insert)...)
	return append(result, tail...)
}

type commentInsert struct {
	pos     int // rune offset in the output it goes before; len(output) means the end
	text    string
	ownLine bool
}

// uncompared returns the tokens of raw (a lexForGuard sequence) that the
// guard leaves out of norm, its normalized form, in order.
func uncompared(raw, norm []guardItem) []guardItem {
	kept := make(map[int]bool, len(norm))
	for _, t := range norm {
		kept[t.start] = true
	}
	var out []guardItem
	for _, t := range raw {
		if !kept[t.start] {
			out = append(out, t)
		}
	}
	return out
}

// uncomparedBetween returns the tokens of items that start in [from, to).
func uncomparedBetween(items []guardItem, from, to int) []guardItem {
	var out []guardItem
	for _, t := range items {
		if t.start >= from && t.start < to {
			out = append(out, t)
		}
	}
	return out
}

// gapStart and gapEnd bound the text between normalized tokens anchor-1 and
// anchor: from just past the first (or the start) to the second (or end).
func gapStart(tokens []guardItem, anchor int) int {
	if anchor == 0 {
		return 0
	}
	return tokens[anchor-1].stop + 1
}

func gapEnd(tokens []guardItem, anchor, end int) int {
	if anchor < len(tokens) {
		return tokens[anchor].start
	}
	return end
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

// insertComments inserts the comments in group, which share a position,
// before the token at rune offset p in out (or at the end of out).
func insertComments(out []rune, p int, group []commentInsert) []rune {
	if p >= len(out) {
		body := strings.TrimRight(string(out), " \t\r\n")
		tail := string(out)[len(body):]
		for _, c := range group {
			body += "\n" + c.text
		}
		return []rune(body + tail)
	}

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
