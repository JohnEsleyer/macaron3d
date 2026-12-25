package lang

import "testing"

func TestHighlightLineTokens(t *testing.T) {
	line := `obj "Base" = box(2, 1.5, 2) { color: #ff8800, smooth(angle: 45) } // ok`
	spans, inBlock := HighlightLine(line, false)
	if inBlock {
		t.Fatal("line should not end inside a block comment")
	}
	runes := []rune(line)
	spanText := func(sp HighlightSpan) string { return string(runes[sp.Start:sp.End]) }

	want := map[string]HighlightKind{
		"obj":     HLKeyword,
		`"Base"`:  HLString,
		"box":     HLPrimitive,
		"color":   HLProperty,
		"#ff8800": HLColor,
		"smooth":  HLMeshOp,
		"angle":   HLProperty,
		"1.5":     HLNumber,
		"// ok":   HLComment,
	}
	got := make(map[string]HighlightKind)
	var colorFound bool
	for _, sp := range spans {
		txt := spanText(sp)
		got[txt] = sp.Kind
		if txt == "#ff8800" && sp.HasColor && sp.Color[0] == 1 && sp.Color[2] == 0 {
			colorFound = true
		}
	}
	for tok, wantKind := range want {
		if got[tok] != wantKind {
			t.Errorf("token %q: got kind %v, want %v", tok, got[tok], wantKind)
		}
	}
	if !colorFound {
		t.Errorf("expected parsed RGBA color for #ff8800")
	}
}

func TestHighlightMultilineBlockComment(t *testing.T) {
	lines := []string{
		"let a = 1 /* start",
		"still inside comment",
		"end */ let b = 2",
	}
	all := HighlightLines(lines)
	if len(all) != 3 {
		t.Fatalf("expected 3 highlighted lines, got %d", len(all))
	}
	if got := all[1][0].Kind; got != HLComment {
		t.Fatalf("line 2 should be block comment, got %v", got)
	}
	last := all[2][len(all[2])-1]
	if last.Kind != HLNumber {
		t.Fatalf("token after closing block comment should be HLNumber, got %v", last.Kind)
	}
}

func TestHighlightRangeAndIncompleteInput(t *testing.T) {
	spans, _ := HighlightLine("for i in 0..8 { let s = \"unterminated\\n", false)
	var hasRange, hasEsc bool
	for _, sp := range spans {
		if sp.Kind == HLRange {
			hasRange = true
		}
		if sp.Kind == HLEscape {
			hasEsc = true
		}
	}
	if !hasRange {
		t.Error("expected HLRange for '..'")
	}
	if !hasEsc {
		t.Error("expected HLEscape for '\\n' inside unterminated string")
	}

	// Contextual keyword used as property key.
	pSpans, _ := HighlightLine("rig: HeroRig", false)
	if len(pSpans) == 0 || pSpans[0].Kind != HLProperty {
		t.Errorf("expected 'rig' before ':' to be HLProperty, got %+v", pSpans)
	}
}
