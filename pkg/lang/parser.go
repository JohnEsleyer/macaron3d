package lang

import (
	"fmt"
	"strconv"
)

type Parser struct {
	tokens []Token
	pos    int
}

func NewParser(tokens []Token) *Parser {
	return &Parser{tokens: tokens}
}

func (p *Parser) cur() Token {
	if len(p.tokens) == 0 {
		return Token{Type: TokEOF}
	}
	if p.pos >= len(p.tokens) {
		return p.tokens[len(p.tokens)-1]
	}
	return p.tokens[p.pos]
}

func (p *Parser) peek(offset int) Token {
	idx := p.pos + offset
	if idx < 0 {
		idx = 0
	}
	if idx >= len(p.tokens) {
		return p.tokens[len(p.tokens)-1]
	}
	return p.tokens[idx]
}

func (p *Parser) advance() Token {
	t := p.cur()
	if p.pos < len(p.tokens)-1 {
		p.pos++
	}
	return t
}

func (p *Parser) expect(tt TokenType, msg string) (Token, error) {
	t := p.cur()
	if t.Type != tt {
		return Token{}, fmt.Errorf("%s: expected %s, got %q", t.Pos(), msg, t.Lit)
	}
	return p.advance(), nil
}

func (p *Parser) Parse() (*Program, error) {
	prog := &Program{}
	for p.cur().Type != TokEOF {
		if p.cur().Type == TokSemi {
			p.advance()
			continue
		}
		st, err := p.parseStmt(false)
		if err != nil {
			return nil, err
		}
		prog.Stmts = append(prog.Stmts, st)
	}
	return prog, nil
}

func (p *Parser) parseBlock(inObj bool) ([]Stmt, error) {
	if _, err := p.expect(TokLBrace, "'{'"); err != nil {
		return nil, err
	}
	var stmts []Stmt
	for p.cur().Type != TokRBrace && p.cur().Type != TokEOF {
		if p.cur().Type == TokSemi || p.cur().Type == TokComma {
			p.advance()
			continue
		}
		st, err := p.parseStmt(inObj)
		if err != nil {
			return nil, err
		}
		stmts = append(stmts, st)
	}
	if _, err := p.expect(TokRBrace, "'}'"); err != nil {
		return nil, err
	}
	return stmts, nil
}

func (p *Parser) parsePropBlock() ([]Prop, error) {
	if _, err := p.expect(TokLBrace, "'{'"); err != nil {
		return nil, err
	}
	var props []Prop
	for p.cur().Type != TokRBrace && p.cur().Type != TokEOF {
		if p.cur().Type == TokSemi || p.cur().Type == TokComma {
			p.advance()
			continue
		}
		id, err := p.expect(TokIdent, "property name")
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokColon, "':' after property name"); err != nil {
			return nil, err
		}
		val, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		props = append(props, Prop{Name: id.Lit, Val: val, Line: id.Line, Col: id.Col})
	}
	if _, err := p.expect(TokRBrace, "'}'"); err != nil {
		return nil, err
	}
	return props, nil
}

func (p *Parser) parseStmt(inObj bool) (Stmt, error) {
	t := p.cur()
	// Contextual property keys: inside a block, any name-like token followed
	// by ':' is a property (e.g. `rig:`, `bone:`, `key:`), even when the same
	// word is also a statement keyword.
	if inObj && t.Type.IsNameLike() && p.peek(1).Type == TokColon {
		id := p.advance()
		p.advance()
		val, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		return PropStmt{Prop: Prop{Name: id.Lit, Val: val, Line: id.Line, Col: id.Col}}, nil
	}
	switch t.Type {
	case TokScene:
		p.advance()
		nameTok, err := p.expect(TokString, "scene name string")
		if err != nil {
			return nil, err
		}
		props, err := p.parsePropBlock()
		if err != nil {
			return nil, err
		}
		return SceneStmt{Name: nameTok.Lit, Props: props, Line: t.Line, Col: t.Col}, nil

	case TokCamera:
		p.advance()
		props, err := p.parsePropBlock()
		if err != nil {
			return nil, err
		}
		return CameraStmt{Props: props, Line: t.Line, Col: t.Col}, nil

	case TokMat:
		p.advance()
		nameTok, err := p.expect(TokIdent, "material name")
		if err != nil {
			return nil, err
		}
		props, err := p.parsePropBlock()
		if err != nil {
			return nil, err
		}
		return MatStmt{Name: nameTok.Lit, Props: props, Line: t.Line, Col: t.Col}, nil

	case TokObj, TokChild, TokGroup:
		isGroup := t.Type == TokGroup
		p.advance()
		nameExpr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		var meshExpr Expr
		if !isGroup && p.cur().Type == TokAssign {
			p.advance()
			meshExpr, err = p.parseExpr()
			if err != nil {
				return nil, err
			}
		}
		var body []Stmt
		if p.cur().Type == TokLBrace {
			body, err = p.parseBlock(true)
			if err != nil {
				return nil, err
			}
		} else if !isGroup && meshExpr == nil {
			return nil, fmt.Errorf("%s:%d:%d: obj %q needs a mesh initializer or a body", t.Pos(), t.Line, t.Col, t.Lit)
		}
		return ObjStmt{Name: nameExpr, MeshExpr: meshExpr, IsGroup: isGroup, Body: body, Line: t.Line, Col: t.Col}, nil

	case TokImport:
		p.advance()
		pathTok, err := p.expect(TokString, "import file path string")
		if err != nil {
			return nil, err
		}
		alias := ""
		if p.cur().Type == TokIdent && p.cur().Lit == "as" {
			p.advance()
			aliasTok, err := p.expect(TokIdent, "module alias identifier")
			if err != nil {
				return nil, err
			}
			alias = aliasTok.Lit
		}
		return ImportStmt{Path: pathTok.Lit, Alias: alias, Line: t.Line, Col: t.Col}, nil

	case TokComponent:
		p.advance()
		id, err := p.expect(TokIdent, "component name")
		if err != nil {
			return nil, err
		}
		params, defaults, err := p.parseParamList()
		if err != nil {
			return nil, err
		}
		body, err := p.parseBlock(true)
		if err != nil {
			return nil, err
		}
		return ComponentStmt{Name: id.Lit, Params: params, ParamDefaults: defaults, Body: body, Line: t.Line, Col: t.Col}, nil

	case TokSlot:
		p.advance()
		nameExpr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		var body []Stmt
		if p.cur().Type == TokLBrace {
			body, err = p.parseBlock(true)
			if err != nil {
				return nil, err
			}
		}
		return SlotStmt{Name: nameExpr, Body: body, Line: t.Line, Col: t.Col}, nil

	case TokReplace:
		p.advance()
		targetExpr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		var valExpr Expr
		if p.cur().Type == TokAssign {
			p.advance()
			valExpr, err = p.parseExpr()
			if err != nil {
				return nil, err
			}
		}
		var body []Stmt
		if p.cur().Type == TokLBrace {
			body, err = p.parseBlock(true)
			if err != nil {
				return nil, err
			}
		}
		return ReplaceStmt{Target: targetExpr, Val: valExpr, Body: body, Line: t.Line, Col: t.Col}, nil

	case TokRig:
		p.advance()
		nameExpr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		body, err := p.parseBlock(true)
		if err != nil {
			return nil, err
		}
		return RigStmt{Name: nameExpr, Body: body, Line: t.Line, Col: t.Col}, nil

	case TokBone:
		p.advance()
		nameExpr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		body, err := p.parseBlock(true)
		if err != nil {
			return nil, err
		}
		return BoneStmt{Name: nameExpr, Body: body, Line: t.Line, Col: t.Col}, nil

	case TokAnim:
		p.advance()
		nameExpr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		body, err := p.parseBlock(true)
		if err != nil {
			return nil, err
		}
		return AnimStmt{Name: nameExpr, Body: body, Line: t.Line, Col: t.Col}, nil

	case TokKey:
		p.advance()
		timeExpr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		body, err := p.parseBlock(true)
		if err != nil {
			return nil, err
		}
		return KeyStmt{Time: timeExpr, Body: body, Line: t.Line, Col: t.Col}, nil

	case TokPose:
		p.advance()
		boneExpr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		body, err := p.parseBlock(true)
		if err != nil {
			return nil, err
		}
		return PoseStmt{Bone: boneExpr, Body: body, Line: t.Line, Col: t.Col}, nil

	case TokIK:
		p.advance()
		boneExpr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		body, err := p.parseBlock(true)
		if err != nil {
			return nil, err
		}
		return IKStmt{Bone: boneExpr, Body: body, Line: t.Line, Col: t.Col}, nil

	case TokLet:
		p.advance()
		id, err := p.expect(TokIdent, "variable name")
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokAssign, "'=' after variable name"); err != nil {
			return nil, err
		}
		val, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		return LetStmt{Name: id.Lit, Val: val, Line: t.Line, Col: t.Col}, nil

	case TokFn:
		p.advance()
		id, err := p.expect(TokIdent, "function name")
		if err != nil {
			return nil, err
		}
		params, defaults, err := p.parseParamList()
		if err != nil {
			return nil, err
		}
		body, err := p.parseBlock(inObj)
		if err != nil {
			return nil, err
		}
		return FnStmt{Name: id.Lit, Params: params, ParamDefaults: defaults, Body: body, Line: t.Line, Col: t.Col}, nil

	case TokReturn:
		p.advance()
		var val Expr
		if p.cur().Type != TokRBrace && p.cur().Type != TokSemi && p.cur().Type != TokEOF {
			var err error
			val, err = p.parseExpr()
			if err != nil {
				return nil, err
			}
		}
		return ReturnStmt{Val: val, Line: t.Line, Col: t.Col}, nil

	case TokFor:
		p.advance()
		varTok, err := p.expect(TokIdent, "loop variable")
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokIn, "'in'"); err != nil {
			return nil, err
		}
		iter, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		body, err := p.parseBlock(inObj)
		if err != nil {
			return nil, err
		}
		return ForStmt{Var: varTok.Lit, Iterable: iter, Body: body, Line: t.Line, Col: t.Col}, nil

	case TokIf:
		p.advance()
		cond, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		thenBody, err := p.parseBlock(inObj)
		if err != nil {
			return nil, err
		}
		var elseBody []Stmt
		if p.cur().Type == TokElse {
			p.advance()
			if p.cur().Type == TokIf {
				sub, err := p.parseStmt(inObj)
				if err != nil {
					return nil, err
				}
				elseBody = []Stmt{sub}
			} else {
				elseBody, err = p.parseBlock(inObj)
				if err != nil {
					return nil, err
				}
			}
		}
		return IfStmt{Cond: cond, Then: thenBody, Else: elseBody, Line: t.Line, Col: t.Col}, nil

	default:
		if inObj && t.Type.IsNameLike() && p.peek(1).Type == TokColon {
			id := p.advance()
			p.advance()
			val, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			return PropStmt{Prop: Prop{Name: id.Lit, Val: val, Line: id.Line, Col: id.Col}}, nil
		}
		if t.Type == TokIdent && p.peek(1).Type == TokAssign {
			id := p.advance()
			p.advance()
			val, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			return AssignStmt{Name: id.Lit, Val: val, Line: id.Line, Col: id.Col}, nil
		}
	}

	expr, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	return ExprStmt{Expr: expr}, nil
}

func (p *Parser) parseParamList() ([]string, []Expr, error) {
	if _, err := p.expect(TokLParen, "'('"); err != nil {
		return nil, nil, err
	}
	var params []string
	var defaults []Expr
	for p.cur().Type != TokRParen && p.cur().Type != TokEOF {
		paramTok, err := p.expect(TokIdent, "parameter name")
		if err != nil {
			return nil, nil, err
		}
		var def Expr
		if p.cur().Type == TokAssign {
			p.advance()
			def, err = p.parseExpr()
			if err != nil {
				return nil, nil, err
			}
		}
		params = append(params, paramTok.Lit)
		defaults = append(defaults, def)
		if p.cur().Type == TokComma {
			p.advance()
		} else {
			break
		}
	}
	if _, err := p.expect(TokRParen, "')'"); err != nil {
		return nil, nil, err
	}
	return params, defaults, nil
}

func (p *Parser) parseExpr() (Expr, error) { return p.parseRange() }

func (p *Parser) parseRange() (Expr, error) {
	left, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.cur().Type == TokDotDot {
		tok := p.advance()
		right, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		return RangeExpr{Start: left, End: right, Line: tok.Line, Col: tok.Col}, nil
	}
	return left, nil
}

func (p *Parser) parseOr() (Expr, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.cur().Type == TokOr {
		tok := p.advance()
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = BinaryExpr{Op: tok.Lit, Left: left, Right: right, Line: tok.Line, Col: tok.Col}
	}
	return left, nil
}

func (p *Parser) parseAnd() (Expr, error) {
	left, err := p.parseEquality()
	if err != nil {
		return nil, err
	}
	for p.cur().Type == TokAnd {
		tok := p.advance()
		right, err := p.parseEquality()
		if err != nil {
			return nil, err
		}
		left = BinaryExpr{Op: tok.Lit, Left: left, Right: right, Line: tok.Line, Col: tok.Col}
	}
	return left, nil
}

func (p *Parser) parseEquality() (Expr, error) {
	left, err := p.parseComparison()
	if err != nil {
		return nil, err
	}
	for p.cur().Type == TokEq || p.cur().Type == TokNeq {
		tok := p.advance()
		right, err := p.parseComparison()
		if err != nil {
			return nil, err
		}
		left = BinaryExpr{Op: tok.Lit, Left: left, Right: right, Line: tok.Line, Col: tok.Col}
	}
	return left, nil
}

func (p *Parser) parseComparison() (Expr, error) {
	left, err := p.parseAdd()
	if err != nil {
		return nil, err
	}
	for p.cur().Type == TokLt || p.cur().Type == TokLte || p.cur().Type == TokGt || p.cur().Type == TokGte {
		tok := p.advance()
		right, err := p.parseAdd()
		if err != nil {
			return nil, err
		}
		left = BinaryExpr{Op: tok.Lit, Left: left, Right: right, Line: tok.Line, Col: tok.Col}
	}
	return left, nil
}

func (p *Parser) parseAdd() (Expr, error) {
	left, err := p.parseMul()
	if err != nil {
		return nil, err
	}
	for p.cur().Type == TokPlus || p.cur().Type == TokMinus {
		tok := p.advance()
		right, err := p.parseMul()
		if err != nil {
			return nil, err
		}
		left = BinaryExpr{Op: tok.Lit, Left: left, Right: right, Line: tok.Line, Col: tok.Col}
	}
	return left, nil
}

func (p *Parser) parseMul() (Expr, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.cur().Type == TokStar || p.cur().Type == TokSlash || p.cur().Type == TokMod {
		tok := p.advance()
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = BinaryExpr{Op: tok.Lit, Left: left, Right: right, Line: tok.Line, Col: tok.Col}
	}
	return left, nil
}

func (p *Parser) parseUnary() (Expr, error) {
	if p.cur().Type == TokMinus || p.cur().Type == TokNot {
		tok := p.advance()
		val, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return UnaryExpr{Op: tok.Lit, Val: val, Line: tok.Line, Col: tok.Col}, nil
	}
	return p.parsePostfix()
}

func (p *Parser) parsePostfix() (Expr, error) {
	expr, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	for {
		switch p.cur().Type {
		case TokLParen:
			tok := p.advance()
			args, err := p.parseCallArgs()
			if err != nil {
				return nil, err
			}
			expr = CallExpr{Callee: expr, Args: args, Line: tok.Line, Col: tok.Col}
		case TokLBrack:
			tok := p.advance()
			idx, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(TokRBrack, "']'"); err != nil {
				return nil, err
			}
			expr = IndexExpr{Target: expr, Index: idx, Line: tok.Line, Col: tok.Col}
		case TokDot:
			tok := p.advance()
			id, err := p.expect(TokIdent, "field name after '.'")
			if err != nil {
				return nil, err
			}
			expr = MemberExpr{Target: expr, Field: id.Lit, Line: tok.Line, Col: tok.Col}
		default:
			return expr, nil
		}
	}
}

func (p *Parser) parseCallArgs() ([]CallArg, error) {
	var args []CallArg
	for p.cur().Type != TokRParen && p.cur().Type != TokEOF {
		t := p.cur()
		name := ""
		if t.Type.IsNameLike() && p.peek(1).Type == TokColon {
			name = t.Lit
			p.advance()
			p.advance()
		}
		val, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		args = append(args, CallArg{Name: name, Val: val, Line: t.Line, Col: t.Col})
		if p.cur().Type == TokComma {
			p.advance()
		} else {
			break
		}
	}
	if _, err := p.expect(TokRParen, "')'"); err != nil {
		return nil, err
	}
	return args, nil
}

func (p *Parser) parsePrimary() (Expr, error) {
	t := p.cur()
	switch t.Type {
	case TokNumber:
		p.advance()
		v, err := strconv.ParseFloat(t.Lit, 64)
		if err != nil {
			return nil, fmt.Errorf("%s: invalid number %q", t.Pos(), t.Lit)
		}
		return NumberLit{Val: v, Line: t.Line, Col: t.Col}, nil

	case TokString:
		p.advance()
		return StringLit{Val: t.Lit, Line: t.Line, Col: t.Col}, nil

	case TokTrue:
		p.advance()
		return BoolLit{Val: true, Line: t.Line, Col: t.Col}, nil

	case TokFalse:
		p.advance()
		return BoolLit{Val: false, Line: t.Line, Col: t.Col}, nil

	case TokColor:
		p.advance()
		rgba, err := parseHexColor(t.Lit)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", t.Pos(), err)
		}
		return ColorLit{RGBA: rgba, Line: t.Line, Col: t.Col}, nil

	case TokIdent:
		p.advance()
		return IdentExpr{Name: t.Lit, Line: t.Line, Col: t.Col}, nil

	case TokLParen:
		p.advance()
		e, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(TokRParen, "')'"); err != nil {
			return nil, err
		}
		return e, nil

	case TokLBrack:
		p.advance()
		var elems []Expr
		for p.cur().Type != TokRBrack && p.cur().Type != TokEOF {
			e, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			elems = append(elems, e)
			if p.cur().Type == TokComma {
				p.advance()
			} else {
				break
			}
		}
		if _, err := p.expect(TokRBrack, "']'"); err != nil {
			return nil, err
		}
		return ListLit{Elems: elems, Line: t.Line, Col: t.Col}, nil

	default:
		return nil, fmt.Errorf("%s: unexpected token %q", t.Pos(), t.Lit)
	}
}

func parseHexColor(s string) ([4]float32, error) {
	h := s[1:]
	hexVal := func(b byte) float32 {
		switch {
		case b >= '0' && b <= '9':
			return float32(b - '0')
		case b >= 'a' && b <= 'f':
			return float32(b-'a') + 10
		default:
			return float32(b-'A') + 10
		}
	}
	byte2 := func(hi, lo byte) float32 {
		return (hexVal(hi)*16 + hexVal(lo)) / 255.0
	}
	switch len(h) {
	case 3:
		return [4]float32{
			(hexVal(h[0]) * 17) / 255.0,
			(hexVal(h[1]) * 17) / 255.0,
			(hexVal(h[2]) * 17) / 255.0,
			1.0,
		}, nil
	case 6:
		return [4]float32{byte2(h[0], h[1]), byte2(h[2], h[3]), byte2(h[4], h[5]), 1.0}, nil
	case 8:
		return [4]float32{byte2(h[0], h[1]), byte2(h[2], h[3]), byte2(h[4], h[5]), byte2(h[6], h[7])}, nil
	default:
		return [4]float32{}, fmt.Errorf("invalid hex color %q", s)
	}
}
