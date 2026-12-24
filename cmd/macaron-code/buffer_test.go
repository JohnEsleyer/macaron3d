package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBufferEditAndUndoRedo(t *testing.T) {
	b := NewBuffer()
	b.LoadString("scene \"Demo\" {\n}")
	b.SetCursor(Pos{Line: 0, Col: 14}, false)
	b.InsertNewline()
	if len(b.Lines) != 3 {
		t.Fatalf("expected 3 lines after splitting brace block, got %d: %q", len(b.Lines), b.Lines)
	}
	if b.Lines[1] != "    " || b.Cursor != (Pos{Line: 1, Col: 4}) {
		t.Fatalf("unexpected auto-indent: line=%q cursor=%+v", b.Lines[1], b.Cursor)
	}
	if !b.Dirty {
		t.Fatal("buffer should be dirty after edit")
	}

	b.InsertText("grid: true")
	if b.Lines[1] != "    grid: true" {
		t.Fatalf("unexpected line content: %q", b.Lines[1])
	}
	if !b.Undo() {
		t.Fatal("expected undo to succeed")
	}
	if b.Lines[1] != "    " {
		t.Fatalf("expected undo to revert text, got %q", b.Lines[1])
	}
	if !b.Redo() {
		t.Fatal("expected redo to succeed")
	}
	if b.Lines[1] != "    grid: true" {
		t.Fatalf("expected redo to restore text, got %q", b.Lines[1])
	}
}

func TestBufferPairsCommentAndIndent(t *testing.T) {
	b := NewBuffer()
	b.LoadString("cube(1)")
	b.SelectAll()
	b.InsertChar('{')
	if b.Text() != "{cube(1)}" {
		t.Fatalf("expected wrap selection with braces, got %q", b.Text())
	}

	b.LoadString("let x = 1\nlet y = 2")
	b.SelectAll()
	b.ToggleLineComment()
	if b.Text() != "// let x = 1\n// let y = 2" {
		t.Fatalf("comment toggle failed: %q", b.Text())
	}
	b.ToggleLineComment()
	if b.Text() != "let x = 1\nlet y = 2" {
		t.Fatalf("uncomment toggle failed: %q", b.Text())
	}

	b.SelectAll()
	b.IndentSelection()
	if b.Lines[0] != "    let x = 1" || b.Lines[1] != "    let y = 2" {
		t.Fatalf("indent selection failed: %q", b.Lines)
	}
	b.UnindentSelection()
	if b.Lines[0] != "let x = 1" || b.Lines[1] != "let y = 2" {
		t.Fatalf("unindent selection failed: %q", b.Lines)
	}
}

func TestBufferBracketMatchAndSaveLoad(t *testing.T) {
	b := NewBuffer()
	b.LoadString("obj \"A\" = box(1, 2, 3) {\n    at: [0, 1, 0]\n}")
	p1, p2, ok := b.MatchBracket(Pos{Line: 0, Col: 24})
	if !ok || p1 != (Pos{0, 23}) || p2 != (Pos{2, 0}) {
		t.Fatalf("brace match failed: ok=%v p1=%+v p2=%+v", ok, p1, p2)
	}

	p := filepath.Join(t.TempDir(), "test.mac")
	if err := b.SaveFile(p); err != nil {
		t.Fatalf("SaveFile failed: %v", err)
	}
	if b.Dirty {
		t.Fatal("dirty flag should clear after save")
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != b.Text() {
		t.Fatalf("saved file mismatch")
	}
}
