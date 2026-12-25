package lang

import "fmt"

// TokenType identifies a lexical token in a .mac scene file.
type TokenType int

const (
	TokEOF TokenType = iota
	TokIdent
	TokNumber
	TokString
	TokColor // #rgb, #rrggbb or #rrggbbaa

	// Keywords
	TokScene
	TokCamera
	TokMat
	TokObj
	TokChild
	TokGroup
	TokImport
	TokComponent
	TokSlot
	TokReplace
	TokRig
	TokBone
	TokAnim
	TokKey
	TokPose
	TokIK
	TokLet
	TokFn
	TokFor
	TokIn
	TokIf
	TokElse
	TokReturn
	TokTrue
	TokFalse

	// Operators and delimiters
	TokAssign // =
	TokEq     // ==
	TokNeq    // !=
	TokLt     // <
	TokLte    // <=
	TokGt     // >
	TokGte    // >=
	TokAnd    // &&
	TokOr     // ||
	TokNot    // !
	TokPlus   // +
	TokMinus  // -
	TokStar   // *
	TokSlash  // /
	TokMod    // %
	TokDotDot // ..
	TokDot    // .
	TokComma  // ,
	TokColon  // :
	TokSemi   // ;
	TokLParen // (
	TokRParen // )
	TokLBrace // {
	TokRBrace // }
	TokLBrack // [
	TokRBrack // ]
)

var keywords = map[string]TokenType{
	"scene":     TokScene,
	"camera":    TokCamera,
	"mat":       TokMat,
	"obj":       TokObj,
	"child":     TokChild,
	"group":     TokGroup,
	"import":    TokImport,
	"component": TokComponent,
	"slot":      TokSlot,
	"replace":   TokReplace,
	"rig":       TokRig,
	"bone":      TokBone,
	"anim":      TokAnim,
	"key":       TokKey,
	"pose":      TokPose,
	"ik":        TokIK,
	"let":       TokLet,
	"fn":        TokFn,
	"for":       TokFor,
	"in":        TokIn,
	"if":        TokIf,
	"else":      TokElse,
	"return":    TokReturn,
	"true":      TokTrue,
	"false":     TokFalse,
}

func (t TokenType) String() string {
	switch t {
	case TokEOF:
		return "end of file"
	case TokIdent:
		return "identifier"
	case TokNumber:
		return "number"
	case TokString:
		return "string"
	case TokColor:
		return "color"
	case TokAssign:
		return "'='"
	case TokEq:
		return "'=='"
	case TokNeq:
		return "'!='"
	case TokLt:
		return "'<'"
	case TokLte:
		return "'<='"
	case TokGt:
		return "'>'"
	case TokGte:
		return "'>='"
	case TokAnd:
		return "'&&'"
	case TokOr:
		return "'||'"
	case TokNot:
		return "'!'"
	case TokPlus:
		return "'+'"
	case TokMinus:
		return "'-'"
	case TokStar:
		return "'*'"
	case TokSlash:
		return "'/'"
	case TokMod:
		return "'%'"
	case TokDotDot:
		return "'..'"
	case TokDot:
		return "'.'"
	case TokComma:
		return "','"
	case TokColon:
		return "':'"
	case TokSemi:
		return "';'"
	case TokLParen:
		return "'('"
	case TokRParen:
		return "')'"
	case TokLBrace:
		return "'{'"
	case TokRBrace:
		return "'}'"
	case TokLBrack:
		return "'['"
	case TokRBrack:
		return "']'"
	default:
		for lit, tt := range keywords {
			if tt == t {
				return "'" + lit + "'"
			}
		}
		return "token"
	}
}

type Token struct {
	Type TokenType
	Lit  string
	Line int
	Col  int
}

func (t Token) Pos() string {
	return fmt.Sprintf("%d:%d", t.Line, t.Col)
}

// IsNameLike reports whether the token can serve as a property key or named argument before ':'.
func (t TokenType) IsNameLike() bool {
	if t == TokIdent {
		return true
	}
	switch t {
	case TokScene, TokCamera, TokMat, TokObj, TokChild, TokGroup,
		TokImport, TokComponent, TokSlot, TokReplace,
		TokRig, TokBone, TokAnim, TokKey, TokPose, TokIK:
		return true
	}
	return false
}

type Lexer struct {
	src  []rune
	pos  int
	line int
	col  int
}

func NewLexer(input string) *Lexer {
	return &Lexer{src: []rune(input), line: 1, col: 1}
}

func (l *Lexer) peek(offset int) rune {
	idx := l.pos + offset
	if idx < 0 || idx >= len(l.src) {
		return 0
	}
	return l.src[idx]
}

func (l *Lexer) advance() rune {
	if l.pos >= len(l.src) {
		return 0
	}
	ch := l.src[l.pos]
	l.pos++
	if ch == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
	return ch
}

func (l *Lexer) skipWSAndComments() error {
	for l.pos < len(l.src) {
		ch := l.peek(0)
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			l.advance()
			continue
		}
		if ch == '/' && l.peek(1) == '/' {
			for l.pos < len(l.src) && l.peek(0) != '\n' {
				l.advance()
			}
			continue
		}
		if ch == '/' && l.peek(1) == '*' {
			startLine, startCol := l.line, l.col
			l.advance()
			l.advance()
			closed := false
			for l.pos < len(l.src) {
				if l.peek(0) == '*' && l.peek(1) == '/' {
					l.advance()
					l.advance()
					closed = true
					break
				}
				l.advance()
			}
			if !closed {
				return fmt.Errorf("%d:%d: unterminated block comment", startLine, startCol)
			}
			continue
		}
		break
	}
	return nil
}

func isIdentStart(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_'
}

func isIdentCont(r rune) bool {
	return isIdentStart(r) || (r >= '0' && r <= '9')
}

func isHex(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
}

func (l *Lexer) Tokenize() ([]Token, error) {
	var tokens []Token
	for {
		if err := l.skipWSAndComments(); err != nil {
			return nil, err
		}
		line, col := l.line, l.col
		ch := l.peek(0)
		if ch == 0 {
			tokens = append(tokens, Token{Type: TokEOF, Line: line, Col: col})
			return tokens, nil
		}

		if ch == '"' {
			l.advance()
			var out []rune
			for {
				c := l.peek(0)
				if c == 0 {
					return nil, fmt.Errorf("%d:%d: unterminated string literal", line, col)
				}
				if c == '"' {
					l.advance()
					break
				}
				if c == '\\' {
					l.advance()
					esc := l.advance()
					switch esc {
					case 'n':
						out = append(out, '\n')
					case 't':
						out = append(out, '\t')
					case '"':
						out = append(out, '"')
					case '\\':
						out = append(out, '\\')
					default:
						out = append(out, esc)
					}
					continue
				}
				out = append(out, l.advance())
			}
			tokens = append(tokens, Token{Type: TokString, Lit: string(out), Line: line, Col: col})
			continue
		}

		if ch == '#' {
			l.advance()
			var hex []rune
			for isHex(l.peek(0)) {
				hex = append(hex, l.advance())
			}
			if len(hex) != 3 && len(hex) != 6 && len(hex) != 8 {
				return nil, fmt.Errorf("%d:%d: invalid hex color #%s (use #RGB, #RRGGBB or #RRGGBBAA)", line, col, string(hex))
			}
			tokens = append(tokens, Token{Type: TokColor, Lit: "#" + string(hex), Line: line, Col: col})
			continue
		}

		if ch >= '0' && ch <= '9' {
			var num []rune
			for l.peek(0) >= '0' && l.peek(0) <= '9' {
				num = append(num, l.advance())
			}
			if l.peek(0) == '.' && l.peek(1) >= '0' && l.peek(1) <= '9' {
				num = append(num, l.advance())
				for l.peek(0) >= '0' && l.peek(0) <= '9' {
					num = append(num, l.advance())
				}
			}
			tokens = append(tokens, Token{Type: TokNumber, Lit: string(num), Line: line, Col: col})
			continue
		}

		if isIdentStart(ch) {
			var id []rune
			for isIdentCont(l.peek(0)) {
				id = append(id, l.advance())
			}
			s := string(id)
			tt := TokIdent
			if kw, ok := keywords[s]; ok {
				tt = kw
			}
			tokens = append(tokens, Token{Type: tt, Lit: s, Line: line, Col: col})
			continue
		}

		l.advance()
		switch ch {
		case '=':
			if l.peek(0) == '=' {
				l.advance()
				tokens = append(tokens, Token{Type: TokEq, Lit: "==", Line: line, Col: col})
			} else {
				tokens = append(tokens, Token{Type: TokAssign, Lit: "=", Line: line, Col: col})
			}
		case '!':
			if l.peek(0) == '=' {
				l.advance()
				tokens = append(tokens, Token{Type: TokNeq, Lit: "!=", Line: line, Col: col})
			} else {
				tokens = append(tokens, Token{Type: TokNot, Lit: "!", Line: line, Col: col})
			}
		case '<':
			if l.peek(0) == '=' {
				l.advance()
				tokens = append(tokens, Token{Type: TokLte, Lit: "<=", Line: line, Col: col})
			} else {
				tokens = append(tokens, Token{Type: TokLt, Lit: "<", Line: line, Col: col})
			}
		case '>':
			if l.peek(0) == '=' {
				l.advance()
				tokens = append(tokens, Token{Type: TokGte, Lit: ">=", Line: line, Col: col})
			} else {
				tokens = append(tokens, Token{Type: TokGt, Lit: ">", Line: line, Col: col})
			}
		case '&':
			if l.peek(0) == '&' {
				l.advance()
				tokens = append(tokens, Token{Type: TokAnd, Lit: "&&", Line: line, Col: col})
			} else {
				return nil, fmt.Errorf("%d:%d: unexpected '&' (use '&&')", line, col)
			}
		case '|':
			if l.peek(0) == '|' {
				l.advance()
				tokens = append(tokens, Token{Type: TokOr, Lit: "||", Line: line, Col: col})
			} else {
				return nil, fmt.Errorf("%d:%d: unexpected '|' (use '||')", line, col)
			}
		case '.':
			if l.peek(0) == '.' {
				l.advance()
				tokens = append(tokens, Token{Type: TokDotDot, Lit: "..", Line: line, Col: col})
			} else {
				tokens = append(tokens, Token{Type: TokDot, Lit: ".", Line: line, Col: col})
			}
		case '+':
			tokens = append(tokens, Token{Type: TokPlus, Lit: "+", Line: line, Col: col})
		case '-':
			tokens = append(tokens, Token{Type: TokMinus, Lit: "-", Line: line, Col: col})
		case '*':
			tokens = append(tokens, Token{Type: TokStar, Lit: "*", Line: line, Col: col})
		case '/':
			tokens = append(tokens, Token{Type: TokSlash, Lit: "/", Line: line, Col: col})
		case '%':
			tokens = append(tokens, Token{Type: TokMod, Lit: "%", Line: line, Col: col})
		case ',':
			tokens = append(tokens, Token{Type: TokComma, Lit: ",", Line: line, Col: col})
		case ':':
			tokens = append(tokens, Token{Type: TokColon, Lit: ":", Line: line, Col: col})
		case ';':
			tokens = append(tokens, Token{Type: TokSemi, Lit: ";", Line: line, Col: col})
		case '(':
			tokens = append(tokens, Token{Type: TokLParen, Lit: "(", Line: line, Col: col})
		case ')':
			tokens = append(tokens, Token{Type: TokRParen, Lit: ")", Line: line, Col: col})
		case '{':
			tokens = append(tokens, Token{Type: TokLBrace, Lit: "{", Line: line, Col: col})
		case '}':
			tokens = append(tokens, Token{Type: TokRBrace, Lit: "}", Line: line, Col: col})
		case '[':
			tokens = append(tokens, Token{Type: TokLBrack, Lit: "[", Line: line, Col: col})
		case ']':
			tokens = append(tokens, Token{Type: TokRBrack, Lit: "]", Line: line, Col: col})
		default:
			return nil, fmt.Errorf("%d:%d: unexpected character %q", line, col, ch)
		}
	}
}
