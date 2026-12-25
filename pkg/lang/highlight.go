package lang

// HighlightKind classifies a lexical span for syntax highlighting in editors.
type HighlightKind int

const (
	HLPlain HighlightKind = iota
	HLComment
	HLString
	HLEscape
	HLColor
	HLControl
	HLKeyword
	HLPrimitive
	HLMeshOp
	HLBuiltin
	HLFunction
	HLProperty
	HLBool
	HLConstant
	HLNumber
	HLRange
	HLOperator
	HLPunct
)

// HighlightSpan marks rune range [Start, End) within a single line of .mac source.
type HighlightSpan struct {
	Start    int
	End      int
	Kind     HighlightKind
	Color    [4]float32
	HasColor bool
}

var hlPrimitives = map[string]bool{
	"cube":     true,
	"box":      true,
	"plane":    true,
	"quad":     true,
	"sphere":   true,
	"cylinder": true,
	"cone":     true,
	"torus":    true,
	"circle":   true,
	"poly":     true,
}

var hlMeshOps = map[string]bool{
	"extrude":           true,
	"inset":             true,
	"subdivide":         true,
	"loopcut":           true,
	"delete_face":       true,
	"delete_edge":       true,
	"dissolve_edge":     true,
	"mirror":            true,
	"solidify":          true,
	"smooth":            true,
	"flat":              true,
	"uv_box":            true,
	"uv_planar":         true,
	"uv_pack":           true,
	"uv_swatch":         true,
	"weld":              true,
	"triangulate":       true,
	"translate":         true,
	"rotate_mesh":       true,
	"scale_mesh":        true,
	"skin":              true,
	"attach":            true,
	"weight":            true,
	"smooth_weights":    true,
	"prune_weights":     true,
	"normalize_weights": true,
	"mirror_bones":      true,
}

var hlBuiltins = map[string]bool{
	"sin":   true,
	"cos":   true,
	"tan":   true,
	"abs":   true,
	"sqrt":  true,
	"floor": true,
	"ceil":  true,
	"round": true,
	"rad":   true,
	"deg":   true,
	"pow":   true,
	"min":   true,
	"max":   true,
	"clamp": true,
	"lerp":  true,
	"rgb":   true,
	"rgba":  true,
	"vec2":  true,
	"vec3":  true,
}

var hlConstants = map[string]bool{
	"PI":  true,
	"TAU": true,
	"X":   true,
	"Y":   true,
	"Z":   true,
}

// HighlightLines highlights every line in sequence, propagating /* ... */ block comments.
func HighlightLines(lines []string) [][]HighlightSpan {
	out := make([][]HighlightSpan, len(lines))
	inBlock := false
	for i, line := range lines {
		out[i], inBlock = HighlightLine(line, inBlock)
	}
	return out
}

// HighlightLine tokenizes a single line for syntax highlighting.
// It never fails on incomplete strings, comments, or unexpected characters.
func HighlightLine(line string, inBlockComment bool) ([]HighlightSpan, bool) {
	runes := []rune(line)
	n := len(runes)
	var spans []HighlightSpan
	i := 0

	nextNonWS := func(pos int) rune {
		for pos < n && (runes[pos] == ' ' || runes[pos] == '\t') {
			pos++
		}
		if pos < n {
			return runes[pos]
		}
		return 0
	}

	if inBlockComment {
		start := 0
		for i < n {
			if runes[i] == '*' && i+1 < n && runes[i+1] == '/' {
				spans = append(spans, HighlightSpan{Start: start, End: i + 2, Kind: HLComment})
				i += 2
				inBlockComment = false
				break
			}
			i++
		}
		if inBlockComment {
			if n > 0 {
				spans = append(spans, HighlightSpan{Start: 0, End: n, Kind: HLComment})
			}
			return spans, true
		}
	}

	for i < n {
		ch := runes[i]

		if ch == ' ' || ch == '\t' || ch == '\r' {
			i++
			continue
		}

		// Line comment.
		if ch == '/' && i+1 < n && runes[i+1] == '/' {
			spans = append(spans, HighlightSpan{Start: i, End: n, Kind: HLComment})
			break
		}

		// Block comment.
		if ch == '/' && i+1 < n && runes[i+1] == '*' {
			start := i
			i += 2
			closed := false
			for i < n {
				if runes[i] == '*' && i+1 < n && runes[i+1] == '/' {
					i += 2
					closed = true
					break
				}
				i++
			}
			spans = append(spans, HighlightSpan{Start: start, End: i, Kind: HLComment})
			if !closed {
				return spans, true
			}
			continue
		}

		// String literal with escape spans.
		if ch == '"' {
			segStart := i
			i++
			for i < n {
				c := runes[i]
				if c == '\\' {
					if i > segStart {
						spans = append(spans, HighlightSpan{Start: segStart, End: i, Kind: HLString})
					}
					escEnd := i + 1
					if escEnd < n {
						escEnd++
					}
					spans = append(spans, HighlightSpan{Start: i, End: escEnd, Kind: HLEscape})
					i = escEnd
					segStart = i
					continue
				}
				if c == '"' {
					i++
					break
				}
				i++
			}
			if i > segStart {
				spans = append(spans, HighlightSpan{Start: segStart, End: i, Kind: HLString})
			}
			continue
		}

		// Hex color literal: #RGB, #RRGGBB, #RRGGBBAA.
		if ch == '#' {
			start := i
			i++
			for i < n && isHex(runes[i]) {
				i++
			}
			hexLen := i - start - 1
			validLen := hexLen == 3 || hexLen == 6 || hexLen == 8
			boundary := i >= n || !isIdentCont(runes[i])
			if validLen && boundary {
				rgba, err := parseHexColor(string(runes[start:i]))
				sp := HighlightSpan{Start: start, End: i, Kind: HLColor}
				if err == nil {
					sp.Color = rgba
					sp.HasColor = true
				}
				spans = append(spans, sp)
			} else {
				spans = append(spans, HighlightSpan{Start: start, End: i, Kind: HLPlain})
			}
			continue
		}

		// Numbers (integer or float; avoid eating '..' range operator).
		if ch >= '0' && ch <= '9' {
			start := i
			for i < n && runes[i] >= '0' && runes[i] <= '9' {
				i++
			}
			if i+1 < n && runes[i] == '.' && runes[i+1] >= '0' && runes[i+1] <= '9' {
				i++
				for i < n && runes[i] >= '0' && runes[i] <= '9' {
					i++
				}
			}
			spans = append(spans, HighlightSpan{Start: start, End: i, Kind: HLNumber})
			continue
		}

		// Identifiers, keywords, properties, functions, primitives, mesh ops, constants.
		if isIdentStart(ch) {
			start := i
			for i < n && isIdentCont(runes[i]) {
				i++
			}
			word := string(runes[start:i])
			after := nextNonWS(i)
			kind := classifyWord(word, after)
			spans = append(spans, HighlightSpan{Start: start, End: i, Kind: kind})
			continue
		}

		// Two-character operators.
		if i+1 < n {
			two := string(runes[i : i+2])
			switch two {
			case "..":
				spans = append(spans, HighlightSpan{Start: i, End: i + 2, Kind: HLRange})
				i += 2
				continue
			case "==", "!=", "<=", ">=", "&&", "||":
				spans = append(spans, HighlightSpan{Start: i, End: i + 2, Kind: HLOperator})
				i += 2
				continue
			}
		}

		// Single-character operators and punctuation.
		switch ch {
		case '+', '-', '*', '/', '%', '=', '<', '>', '!':
			spans = append(spans, HighlightSpan{Start: i, End: i + 1, Kind: HLOperator})
		case '{', '}', '[', ']', '(', ')', ',', ':', ';', '.':
			spans = append(spans, HighlightSpan{Start: i, End: i + 1, Kind: HLPunct})
		default:
			spans = append(spans, HighlightSpan{Start: i, End: i + 1, Kind: HLPlain})
		}
		i++
	}

	return spans, false
}

func classifyWord(word string, after rune) HighlightKind {
	// Contextual property key (e.g. `at:`, `rig:`, `bone:`).
	if after == ':' {
		return HLProperty
	}
	if word == "as" {
		return HLKeyword
	}

	if kw, ok := keywords[word]; ok {
		switch kw {
		case TokFor, TokIn, TokIf, TokElse, TokReturn:
			return HLControl
		case TokTrue, TokFalse:
			return HLBool
		default:
			return HLKeyword
		}
	}

	if after == '(' {
		switch {
		case hlPrimitives[word]:
			return HLPrimitive
		case hlMeshOps[word]:
			return HLMeshOp
		case hlBuiltins[word]:
			return HLBuiltin
		default:
			return HLFunction
		}
	}

	if hlConstants[word] {
		return HLConstant
	}

	return HLPlain
}
