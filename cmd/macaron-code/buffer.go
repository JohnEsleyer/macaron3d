package main

import (
	"os"
	"strings"
	"time"
	"unicode"
)

const (
	tabSpaces    = "    "
	maxUndoSteps = 200
)

// Pos is a zero-based (line, rune column) cursor coordinate.
type Pos struct {
	Line int
	Col  int
}

func posLess(a, b Pos) bool {
	if a.Line != b.Line {
		return a.Line < b.Line
	}
	return a.Col < b.Col
}

type undoState struct {
	lines  []string
	cursor Pos
	anchor Pos
	hasSel bool
}

// Buffer holds editable .mac source lines, selection, and undo/redo history.
// It is intentionally independent of raylib so editing operations are unit-testable.
type Buffer struct {
	Lines        []string
	Cursor       Pos
	Anchor       Pos
	HasSel       bool
	Dirty        bool
	UndoStack    []undoState
	RedoStack    []undoState
	lastUndoKind string
	lastUndoTime time.Time
	version      int
}

func NewBuffer() *Buffer {
	return &Buffer{Lines: []string{""}}
}

func (b *Buffer) Version() int { return b.version }

func (b *Buffer) bump() {
	b.version++
	b.Dirty = true
}

func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s
}

func (b *Buffer) LoadString(src string) {
	norm := normalizeNewlines(src)
	lines := strings.Split(norm, "\n")
	if len(lines) == 0 {
		lines = []string{""}
	}
	b.Lines = lines
	b.Cursor = Pos{}
	b.Anchor = Pos{}
	b.HasSel = false
	b.Dirty = false
	b.UndoStack = nil
	b.RedoStack = nil
	b.lastUndoKind = ""
	b.version++
}

func (b *Buffer) LoadFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	b.LoadString(string(data))
	return nil
}

func (b *Buffer) SaveFile(path string) error {
	if err := os.WriteFile(path, []byte(b.Text()), 0644); err != nil {
		return err
	}
	b.Dirty = false
	return nil
}

func (b *Buffer) Text() string {
	return strings.Join(b.Lines, "\n")
}

func (b *Buffer) LineCount() int {
	if len(b.Lines) == 0 {
		return 1
	}
	return len(b.Lines)
}

func (b *Buffer) lineRunes(line int) []rune {
	if line < 0 || line >= len(b.Lines) {
		return nil
	}
	return []rune(b.Lines[line])
}

func (b *Buffer) lineLen(line int) int {
	return len(b.lineRunes(line))
}

func (b *Buffer) clampPos(p Pos) Pos {
	if len(b.Lines) == 0 {
		b.Lines = []string{""}
	}
	if p.Line < 0 {
		p.Line = 0
	}
	if p.Line >= len(b.Lines) {
		p.Line = len(b.Lines) - 1
	}
	ll := b.lineLen(p.Line)
	if p.Col < 0 {
		p.Col = 0
	}
	if p.Col > ll {
		p.Col = ll
	}
	return p
}

func (b *Buffer) SelectionRange() (start, end Pos, ok bool) {
	if !b.HasSel || b.Cursor == b.Anchor {
		return b.Cursor, b.Cursor, false
	}
	if posLess(b.Cursor, b.Anchor) {
		return b.Cursor, b.Anchor, true
	}
	return b.Anchor, b.Cursor, true
}

func (b *Buffer) ClearSelection() {
	b.HasSel = false
	b.Anchor = b.Cursor
}

func (b *Buffer) SetCursor(p Pos, extendSel bool) {
	p = b.clampPos(p)
	if extendSel {
		if !b.HasSel {
			b.Anchor = b.Cursor
			b.HasSel = true
		}
		b.Cursor = p
		if b.Cursor == b.Anchor {
			b.HasSel = false
		}
	} else {
		b.Cursor = p
		b.Anchor = p
		b.HasSel = false
	}
}

func (b *Buffer) snapshot() undoState {
	cp := make([]string, len(b.Lines))
	copy(cp, b.Lines)
	return undoState{
		lines:  cp,
		cursor: b.Cursor,
		anchor: b.Anchor,
		hasSel: b.HasSel,
	}
}

func (b *Buffer) restore(st undoState) {
	cp := make([]string, len(st.lines))
	copy(cp, st.lines)
	if len(cp) == 0 {
		cp = []string{""}
	}
	b.Lines = cp
	b.Cursor = b.clampPos(st.cursor)
	b.Anchor = b.clampPos(st.anchor)
	b.HasSel = st.hasSel
	b.version++
	b.Dirty = true
}

// PushUndo saves an undo snapshot, coalescing rapid consecutive edits of the same kind.
func (b *Buffer) PushUndo(kind string) {
	now := time.Now()
	if kind != "other" && kind == b.lastUndoKind && now.Sub(b.lastUndoTime) < 600*time.Millisecond && len(b.UndoStack) > 0 {
		b.lastUndoTime = now
		b.RedoStack = nil
		return
	}
	b.UndoStack = append(b.UndoStack, b.snapshot())
	if len(b.UndoStack) > maxUndoSteps {
		b.UndoStack = b.UndoStack[len(b.UndoStack)-maxUndoSteps:]
	}
	b.RedoStack = nil
	b.lastUndoKind = kind
	b.lastUndoTime = now
}

func (b *Buffer) Undo() bool {
	if len(b.UndoStack) == 0 {
		return false
	}
	b.RedoStack = append(b.RedoStack, b.snapshot())
	st := b.UndoStack[len(b.UndoStack)-1]
	b.UndoStack = b.UndoStack[:len(b.UndoStack)-1]
	b.lastUndoKind = ""
	b.restore(st)
	return true
}

func (b *Buffer) Redo() bool {
	if len(b.RedoStack) == 0 {
		return false
	}
	b.UndoStack = append(b.UndoStack, b.snapshot())
	st := b.RedoStack[len(b.RedoStack)-1]
	b.RedoStack = b.RedoStack[:len(b.RedoStack)-1]
	b.lastUndoKind = ""
	b.restore(st)
	return true
}

func (b *Buffer) SelectedText() string {
	s, e, ok := b.SelectionRange()
	if !ok {
		return ""
	}
	if s.Line == e.Line {
		r := b.lineRunes(s.Line)
		return string(r[s.Col:e.Col])
	}
	var out strings.Builder
	sr := b.lineRunes(s.Line)
	out.WriteString(string(sr[s.Col:]))
	for l := s.Line + 1; l < e.Line; l++ {
		out.WriteByte('\n')
		out.WriteString(b.Lines[l])
	}
	out.WriteByte('\n')
	er := b.lineRunes(e.Line)
	out.WriteString(string(er[:e.Col]))
	return out.String()
}

func (b *Buffer) deleteSelectionRaw() bool {
	s, e, ok := b.SelectionRange()
	if !ok {
		return false
	}
	if s.Line == e.Line {
		r := b.lineRunes(s.Line)
		newLine := make([]rune, 0, len(r)-(e.Col-s.Col))
		newLine = append(newLine, r[:s.Col]...)
		newLine = append(newLine, r[e.Col:]...)
		b.Lines[s.Line] = string(newLine)
	} else {
		sr := b.lineRunes(s.Line)
		er := b.lineRunes(e.Line)
		merged := string(sr[:s.Col]) + string(er[e.Col:])
		newLines := make([]string, 0, len(b.Lines)-(e.Line-s.Line))
		newLines = append(newLines, b.Lines[:s.Line]...)
		newLines = append(newLines, merged)
		newLines = append(newLines, b.Lines[e.Line+1:]...)
		b.Lines = newLines
	}
	b.Cursor = s
	b.Anchor = s
	b.HasSel = false
	return true
}

func (b *Buffer) DeleteSelection() bool {
	if !b.HasSel {
		return false
	}
	b.PushUndo("delete")
	if b.deleteSelectionRaw() {
		b.bump()
		return true
	}
	return false
}

func (b *Buffer) insertTextRaw(text string) {
	b.deleteSelectionRaw()
	norm := normalizeNewlines(text)
	parts := strings.Split(norm, "\n")
	cur := b.clampPos(b.Cursor)
	r := b.lineRunes(cur.Line)
	prefix := string(r[:cur.Col])
	suffix := string(r[cur.Col:])

	if len(parts) == 1 {
		b.Lines[cur.Line] = prefix + parts[0] + suffix
		b.Cursor = Pos{Line: cur.Line, Col: cur.Col + len([]rune(parts[0]))}
	} else {
		newLines := make([]string, 0, len(b.Lines)+len(parts)-1)
		newLines = append(newLines, b.Lines[:cur.Line]...)
		newLines = append(newLines, prefix+parts[0])
		for i := 1; i < len(parts)-1; i++ {
			newLines = append(newLines, parts[i])
		}
		lastLine := parts[len(parts)-1] + suffix
		newLines = append(newLines, lastLine)
		newLines = append(newLines, b.Lines[cur.Line+1:]...)
		b.Lines = newLines
		b.Cursor = Pos{
			Line: cur.Line + len(parts) - 1,
			Col:  len([]rune(parts[len(parts)-1])),
		}
	}
	b.Anchor = b.Cursor
	b.HasSel = false
}

func (b *Buffer) InsertText(text string) {
	if text == "" {
		return
	}
	b.PushUndo("other")
	b.insertTextRaw(text)
	b.bump()
}

func matchingClose(open rune) (rune, bool) {
	switch open {
	case '{':
		return '}', true
	case '[':
		return ']', true
	case '(':
		return ')', true
	case '"':
		return '"', true
	default:
		return 0, false
	}
}

func isCloseDelim(r rune) bool {
	return r == '}' || r == ']' || r == ')' || r == '"'
}

// InsertChar inserts a typed rune with auto-closing and selection-wrapping pairs.
func (b *Buffer) InsertChar(r rune) {
	if closeR, isOpen := matchingClose(r); isOpen {
		if b.HasSel {
			sel := b.SelectedText()
			b.PushUndo("other")
			b.deleteSelectionRaw()
			start := b.Cursor
			b.insertTextRaw(string(r) + sel + string(closeR))
			b.Anchor = Pos{Line: start.Line, Col: start.Col + 1}
			b.Cursor = Pos{Line: b.Cursor.Line, Col: b.Cursor.Col - 1}
			b.HasSel = true
			b.bump()
			return
		}
		lineR := b.lineRunes(b.Cursor.Line)
		var prevR, nextR rune
		if b.Cursor.Col > 0 && b.Cursor.Col-1 < len(lineR) {
			prevR = lineR[b.Cursor.Col-1]
		}
		if b.Cursor.Col < len(lineR) {
			nextR = lineR[b.Cursor.Col]
		}
		// Typing closing quote over an existing closing quote steps past it.
		if r == '"' && nextR == '"' {
			b.SetCursor(Pos{Line: b.Cursor.Line, Col: b.Cursor.Col + 1}, false)
			return
		}
		// Only auto-pair quotes when not directly after an identifier char or backslash.
		if r == '"' && (prevR == '\\' || isWordRune(prevR)) {
			b.PushUndo("type")
			b.insertTextRaw(`"`)
			b.bump()
			return
		}
		b.PushUndo("type")
		b.insertTextRaw(string(r) + string(closeR))
		b.Cursor.Col--
		b.Anchor = b.Cursor
		b.bump()
		return
	}

	if isCloseDelim(r) && !b.HasSel {
		lineR := b.lineRunes(b.Cursor.Line)
		if b.Cursor.Col < len(lineR) && lineR[b.Cursor.Col] == r {
			b.SetCursor(Pos{Line: b.Cursor.Line, Col: b.Cursor.Col + 1}, false)
			return
		}
	}

	b.PushUndo("type")
	b.insertTextRaw(string(r))
	b.bump()
}

func leadingSpaces(line string) string {
	var out strings.Builder
	for _, r := range line {
		if r == ' ' || r == '\t' {
			out.WriteRune(r)
		} else {
			break
		}
	}
	return out.String()
}

// InsertNewline splits the line at the cursor with auto-indentation for `{ ... }`.
func (b *Buffer) InsertNewline() {
	b.PushUndo("other")
	b.deleteSelectionRaw()
	cur := b.clampPos(b.Cursor)
	r := b.lineRunes(cur.Line)
	prefix := string(r[:cur.Col])
	suffix := string(r[cur.Col:])
	indent := leadingSpaces(b.Lines[cur.Line])

	trimPrev := strings.TrimRight(prefix, " \t")
	trimNext := strings.TrimLeft(suffix, " \t")
	opensBlock := strings.HasSuffix(trimPrev, "{")
	closesBlock := strings.HasPrefix(trimNext, "}")

	newLines := make([]string, 0, len(b.Lines)+2)
	newLines = append(newLines, b.Lines[:cur.Line]...)
	if opensBlock && closesBlock {
		inner := indent + tabSpaces
		newLines = append(newLines, prefix, inner, indent+trimNext)
		newLines = append(newLines, b.Lines[cur.Line+1:]...)
		b.Lines = newLines
		b.Cursor = Pos{Line: cur.Line + 1, Col: len([]rune(inner))}
	} else if opensBlock {
		inner := indent + tabSpaces
		newLines = append(newLines, prefix, inner+suffix)
		newLines = append(newLines, b.Lines[cur.Line+1:]...)
		b.Lines = newLines
		b.Cursor = Pos{Line: cur.Line + 1, Col: len([]rune(inner))}
	} else {
		newLines = append(newLines, prefix, indent+suffix)
		newLines = append(newLines, b.Lines[cur.Line+1:]...)
		b.Lines = newLines
		b.Cursor = Pos{Line: cur.Line + 1, Col: len([]rune(indent))}
	}
	b.Anchor = b.Cursor
	b.HasSel = false
	b.bump()
}

func (b *Buffer) Backspace() {
	if b.HasSel {
		b.DeleteSelection()
		return
	}
	cur := b.clampPos(b.Cursor)
	if cur.Line == 0 && cur.Col == 0 {
		return
	}
	b.PushUndo("delete")
	if cur.Col == 0 {
		prevLen := b.lineLen(cur.Line - 1)
		b.Lines[cur.Line-1] += b.Lines[cur.Line]
		b.Lines = append(b.Lines[:cur.Line], b.Lines[cur.Line+1:]...)
		b.Cursor = Pos{Line: cur.Line - 1, Col: prevLen}
	} else {
		r := b.lineRunes(cur.Line)
		// Delete matching empty pair together ({}, [], (), "").
		if cur.Col < len(r) {
			if closeR, ok := matchingClose(r[cur.Col-1]); ok && r[cur.Col] == closeR {
				next := make([]rune, 0, len(r)-2)
				next = append(next, r[:cur.Col-1]...)
				next = append(next, r[cur.Col+1:]...)
				b.Lines[cur.Line] = string(next)
				b.Cursor = Pos{Line: cur.Line, Col: cur.Col - 1}
				b.Anchor = b.Cursor
				b.bump()
				return
			}
		}
		next := make([]rune, 0, len(r)-1)
		next = append(next, r[:cur.Col-1]...)
		next = append(next, r[cur.Col:]...)
		b.Lines[cur.Line] = string(next)
		b.Cursor = Pos{Line: cur.Line, Col: cur.Col - 1}
	}
	b.Anchor = b.Cursor
	b.bump()
}

func (b *Buffer) Delete() {
	if b.HasSel {
		b.DeleteSelection()
		return
	}
	cur := b.clampPos(b.Cursor)
	r := b.lineRunes(cur.Line)
	if cur.Col >= len(r) {
		if cur.Line >= len(b.Lines)-1 {
			return
		}
		b.PushUndo("delete")
		b.Lines[cur.Line] += b.Lines[cur.Line+1]
		b.Lines = append(b.Lines[:cur.Line+1], b.Lines[cur.Line+2:]...)
	} else {
		b.PushUndo("delete")
		next := make([]rune, 0, len(r)-1)
		next = append(next, r[:cur.Col]...)
		next = append(next, r[cur.Col+1:]...)
		b.Lines[cur.Line] = string(next)
	}
	b.Anchor = b.Cursor
	b.bump()
}

func (b *Buffer) DeleteWordBack() {
	if b.HasSel {
		b.DeleteSelection()
		return
	}
	end := b.Cursor
	b.MoveLeft(false, true)
	start := b.Cursor
	if start == end {
		return
	}
	b.Anchor = end
	b.HasSel = true
	b.DeleteSelection()
}

func (b *Buffer) DeleteWordForward() {
	if b.HasSel {
		b.DeleteSelection()
		return
	}
	start := b.Cursor
	b.MoveRight(false, true)
	end := b.Cursor
	if start == end {
		return
	}
	b.Anchor = start
	b.Cursor = end
	b.HasSel = true
	b.DeleteSelection()
}

func (b *Buffer) IndentSelection() {
	s, e, ok := b.SelectionRange()
	if !ok || s.Line == e.Line {
		b.PushUndo("type")
		b.insertTextRaw(tabSpaces)
		b.bump()
		return
	}
	b.PushUndo("other")
	endLine := e.Line
	if e.Col == 0 && endLine > s.Line {
		endLine--
	}
	for l := s.Line; l <= endLine; l++ {
		b.Lines[l] = tabSpaces + b.Lines[l]
	}
	if b.Cursor.Line <= endLine {
		b.Cursor.Col += len(tabSpaces)
	}
	if b.Anchor.Line <= endLine {
		b.Anchor.Col += len(tabSpaces)
	}
	b.bump()
}

func removeIndentPrefix(line string) (string, int) {
	removed := 0
	r := []rune(line)
	for removed < len(tabSpaces) && removed < len(r) && r[removed] == ' ' {
		removed++
	}
	if removed == 0 && len(r) > 0 && r[0] == '\t' {
		return string(r[1:]), 1
	}
	return string(r[removed:]), removed
}

func (b *Buffer) UnindentSelection() {
	s, e, ok := b.SelectionRange()
	startLine, endLine := b.Cursor.Line, b.Cursor.Line
	if ok {
		startLine, endLine = s.Line, e.Line
		if e.Col == 0 && endLine > startLine {
			endLine--
		}
	}
	b.PushUndo("other")
	changed := false
	for l := startLine; l <= endLine; l++ {
		next, rem := removeIndentPrefix(b.Lines[l])
		if rem > 0 {
			b.Lines[l] = next
			changed = true
			if b.Cursor.Line == l {
				b.Cursor.Col -= rem
				if b.Cursor.Col < 0 {
					b.Cursor.Col = 0
				}
			}
			if b.Anchor.Line == l {
				b.Anchor.Col -= rem
				if b.Anchor.Col < 0 {
					b.Anchor.Col = 0
				}
			}
		}
	}
	if changed {
		b.bump()
	}
}

// DuplicateLine duplicates the current line directly below itself.
func (b *Buffer) DuplicateLine() {
	b.PushUndo("other")
	l := b.Cursor.Line
	line := b.Lines[l]
	newLines := make([]string, 0, len(b.Lines)+1)
	newLines = append(newLines, b.Lines[:l+1]...)
	newLines = append(newLines, line)
	newLines = append(newLines, b.Lines[l+1:]...)
	b.Lines = newLines
	b.Cursor.Line++
	b.Anchor = b.Cursor
	b.HasSel = false
	b.bump()
}

// ToggleLineComment toggles leading `// ` on the current line or selected lines.
func (b *Buffer) ToggleLineComment() {
	s, e, ok := b.SelectionRange()
	startLine, endLine := b.Cursor.Line, b.Cursor.Line
	if ok {
		startLine, endLine = s.Line, e.Line
		if e.Col == 0 && endLine > startLine {
			endLine--
		}
	}

	allCommented := true
	minIndent := -1
	for l := startLine; l <= endLine; l++ {
		trim := strings.TrimLeft(b.Lines[l], " \t")
		if trim == "" {
			continue
		}
		if !strings.HasPrefix(trim, "//") {
			allCommented = false
		}
		ind := len([]rune(leadingSpaces(b.Lines[l])))
		if minIndent < 0 || ind < minIndent {
			minIndent = ind
		}
	}
	if minIndent < 0 {
		minIndent = 0
	}

	b.PushUndo("other")
	for l := startLine; l <= endLine; l++ {
		r := b.lineRunes(l)
		if allCommented {
			trim := strings.TrimLeft(b.Lines[l], " \t")
			if !strings.HasPrefix(trim, "//") {
				continue
			}
			ind := len([]rune(leadingSpaces(b.Lines[l])))
			drop := 2
			if ind+2 < len(r) && r[ind+2] == ' ' {
				drop = 3
			}
			b.Lines[l] = string(r[:ind]) + string(r[ind+drop:])
			if b.Cursor.Line == l && b.Cursor.Col > ind {
				b.Cursor.Col -= drop
				if b.Cursor.Col < ind {
					b.Cursor.Col = ind
				}
			}
		} else {
			ins := minIndent
			if ins > len(r) {
				ins = len(r)
			}
			b.Lines[l] = string(r[:ins]) + "// " + string(r[ins:])
			if b.Cursor.Line == l && b.Cursor.Col >= ins {
				b.Cursor.Col += 3
			}
		}
	}
	if !ok {
		b.Anchor = b.Cursor
	}
	b.bump()
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

func (b *Buffer) MoveLeft(extendSel, word bool) {
	if !extendSel && b.HasSel && !word {
		s, _, _ := b.SelectionRange()
		b.SetCursor(s, false)
		return
	}
	cur := b.Cursor
	if cur.Col == 0 {
		if cur.Line > 0 {
			cur.Line--
			cur.Col = b.lineLen(cur.Line)
		}
	} else if !word {
		cur.Col--
	} else {
		r := b.lineRunes(cur.Line)
		col := cur.Col
		for col > 0 && !isWordRune(r[col-1]) {
			col--
		}
		for col > 0 && isWordRune(r[col-1]) {
			col--
		}
		cur.Col = col
	}
	b.SetCursor(cur, extendSel)
}

func (b *Buffer) MoveRight(extendSel, word bool) {
	if !extendSel && b.HasSel && !word {
		_, e, _ := b.SelectionRange()
		b.SetCursor(e, false)
		return
	}
	cur := b.Cursor
	r := b.lineRunes(cur.Line)
	if cur.Col >= len(r) {
		if cur.Line < len(b.Lines)-1 {
			cur.Line++
			cur.Col = 0
		}
	} else if !word {
		cur.Col++
	} else {
		col := cur.Col
		for col < len(r) && isWordRune(r[col]) {
			col++
		}
		for col < len(r) && !isWordRune(r[col]) {
			col++
		}
		cur.Col = col
	}
	b.SetCursor(cur, extendSel)
}

func (b *Buffer) MoveUp(extendSel bool) {
	cur := b.Cursor
	if cur.Line > 0 {
		cur.Line--
		ll := b.lineLen(cur.Line)
		if cur.Col > ll {
			cur.Col = ll
		}
	} else {
		cur.Col = 0
	}
	b.SetCursor(cur, extendSel)
}

func (b *Buffer) MoveDown(extendSel bool) {
	cur := b.Cursor
	if cur.Line < len(b.Lines)-1 {
		cur.Line++
		ll := b.lineLen(cur.Line)
		if cur.Col > ll {
			cur.Col = ll
		}
	} else {
		cur.Col = b.lineLen(cur.Line)
	}
	b.SetCursor(cur, extendSel)
}

func (b *Buffer) MoveHome(extendSel, doc bool) {
	if doc {
		b.SetCursor(Pos{0, 0}, extendSel)
		return
	}
	cur := b.Cursor
	ind := len([]rune(leadingSpaces(b.Lines[cur.Line])))
	if cur.Col == ind {
		cur.Col = 0
	} else {
		cur.Col = ind
	}
	b.SetCursor(cur, extendSel)
}

func (b *Buffer) MoveEnd(extendSel, doc bool) {
	if doc {
		last := len(b.Lines) - 1
		b.SetCursor(Pos{last, b.lineLen(last)}, extendSel)
		return
	}
	b.SetCursor(Pos{b.Cursor.Line, b.lineLen(b.Cursor.Line)}, extendSel)
}

func (b *Buffer) MovePage(deltaLines int, extendSel bool) {
	cur := b.Cursor
	cur.Line += deltaLines
	if cur.Line < 0 {
		cur.Line = 0
	}
	if cur.Line >= len(b.Lines) {
		cur.Line = len(b.Lines) - 1
	}
	ll := b.lineLen(cur.Line)
	if cur.Col > ll {
		cur.Col = ll
	}
	b.SetCursor(cur, extendSel)
}

func (b *Buffer) SelectAll() {
	last := len(b.Lines) - 1
	b.Anchor = Pos{0, 0}
	b.Cursor = Pos{last, b.lineLen(last)}
	b.HasSel = b.Cursor != b.Anchor
}

func (b *Buffer) SelectWordAt(p Pos) {
	p = b.clampPos(p)
	r := b.lineRunes(p.Line)
	if len(r) == 0 {
		b.SetCursor(p, false)
		return
	}
	idx := p.Col
	if idx >= len(r) {
		idx = len(r) - 1
	}
	if !isWordRune(r[idx]) && idx > 0 && isWordRune(r[idx-1]) {
		idx--
	}
	if !isWordRune(r[idx]) {
		b.Anchor = Pos{p.Line, idx}
		b.Cursor = Pos{p.Line, idx + 1}
		b.HasSel = true
		return
	}
	s, e := idx, idx+1
	for s > 0 && isWordRune(r[s-1]) {
		s--
	}
	for e < len(r) && isWordRune(r[e]) {
		e++
	}
	b.Anchor = Pos{p.Line, s}
	b.Cursor = Pos{p.Line, e}
	b.HasSel = true
}

// MatchBracket finds the matching {}, [], or () adjacent to the cursor.
func (b *Buffer) MatchBracket(p Pos) (Pos, Pos, bool) {
	p = b.clampPos(p)
	r := b.lineRunes(p.Line)
	candidates := []int{}
	if p.Col > 0 && p.Col-1 < len(r) {
		candidates = append(candidates, p.Col-1)
	}
	if p.Col < len(r) {
		candidates = append(candidates, p.Col)
	}
	for _, col := range candidates {
		ch := r[col]
		var target rune
		dir := 0
		switch ch {
		case '{':
			target, dir = '}', 1
		case '[':
			target, dir = ']', 1
		case '(':
			target, dir = ')', 1
		case '}':
			target, dir = '{', -1
		case ']':
			target, dir = '[', -1
		case ')':
			target, dir = '(', -1
		default:
			continue
		}
		if match, ok := b.scanBracket(Pos{p.Line, col}, ch, target, dir); ok {
			return Pos{p.Line, col}, match, true
		}
	}
	return Pos{}, Pos{}, false
}

func (b *Buffer) scanBracket(start Pos, openCh, closeCh rune, dir int) (Pos, bool) {
	depth := 0
	if dir > 0 {
		for l := start.Line; l < len(b.Lines); l++ {
			r := b.lineRunes(l)
			col := 0
			if l == start.Line {
				col = start.Col
			}
			inStr := false
			for ; col < len(r); col++ {
				c := r[col]
				if inStr {
					if c == '\\' {
						col++
						continue
					}
					if c == '"' {
						inStr = false
					}
					continue
				}
				if c == '"' {
					inStr = true
					continue
				}
				if c == '/' && col+1 < len(r) && r[col+1] == '/' {
					break
				}
				if c == openCh {
					depth++
				} else if c == closeCh {
					depth--
					if depth == 0 {
						return Pos{l, col}, true
					}
				}
			}
		}
		return Pos{}, false
	}
	for l := start.Line; l >= 0; l-- {
		r := b.lineRunes(l)
		col := len(r) - 1
		if l == start.Line {
			col = start.Col
		}
		for ; col >= 0; col-- {
			c := r[col]
			if c == openCh {
				depth++
			} else if c == closeCh {
				depth--
				if depth == 0 {
					return Pos{l, col}, true
				}
			}
		}
	}
	return Pos{}, false
}
