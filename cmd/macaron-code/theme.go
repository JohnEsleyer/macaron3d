package main

import (
	rl "github.com/gen2brain/raylib-go/raylib"

	"macaron/pkg/lang"
)

// theme holds the Macaron Vivid color palette matching editors/vscode-macaron.
type theme struct {
	bg           rl.Color
	barBg        rl.Color
	sidebarBg    rl.Color
	sidebarHover rl.Color
	sidebarAct   rl.Color
	gutterBg     rl.Color
	gutterBorder rl.Color
	lineNum      rl.Color
	lineNumAct   rl.Color
	lineActiveBg rl.Color
	selectionBg  rl.Color
	bracketBg    rl.Color
	bracketBord  rl.Color
	cursor       rl.Color
	text         rl.Color
	textDim      rl.Color
	accent       rl.Color
	accentPink   rl.Color
	okGreen      rl.Color
	warnAmber    rl.Color
	errRed       rl.Color
	errLineBg    rl.Color
	btnBg        rl.Color
	btnHover     rl.Color
	btnBorder    rl.Color
	scrollTrack  rl.Color
	scrollThumb  rl.Color

	// Syntax token colors.
	comment  rl.Color
	str      rl.Color
	escape   rl.Color
	colorLit rl.Color
	control  rl.Color
	keyword  rl.Color
	prim     rl.Color
	meshOp   rl.Color
	builtin  rl.Color
	fn       rl.Color
	prop     rl.Color
	boolLit  rl.Color
	constant rl.Color
	number   rl.Color
	rangeOp  rl.Color
	operator rl.Color
	punct    rl.Color
}

var vividTheme = theme{
	bg:           rl.NewColor(0x12, 0x15, 0x1c, 0xff),
	barBg:        rl.NewColor(0x10, 0x14, 0x1c, 0xff),
	sidebarBg:    rl.NewColor(0x15, 0x19, 0x22, 0xff),
	sidebarHover: rl.NewColor(0x1f, 0x27, 0x36, 0xff),
	sidebarAct:   rl.NewColor(0x28, 0x40, 0x5c, 0xff),
	gutterBg:     rl.NewColor(0x0f, 0x12, 0x18, 0xff),
	gutterBorder: rl.NewColor(0x23, 0x29, 0x36, 0xff),
	lineNum:      rl.NewColor(0x4d, 0x55, 0x66, 0xff),
	lineNumAct:   rl.NewColor(0xff, 0xcc, 0x66, 0xff),
	lineActiveBg: rl.NewColor(0x1a, 0x20, 0x2c, 0xff),
	selectionBg:  rl.NewColor(0x28, 0x40, 0x5c, 0xff),
	bracketBg:    rl.NewColor(0x24, 0x32, 0x47, 0xff),
	bracketBord:  rl.NewColor(0x4b, 0xe8, 0xff, 0xcc),
	cursor:       rl.NewColor(0xff, 0xcc, 0x66, 0xff),
	text:         rl.NewColor(0xe6, 0xed, 0xf3, 0xff),
	textDim:      rl.NewColor(0x8b, 0x98, 0xa8, 0xff),
	accent:       rl.NewColor(0x4b, 0xe8, 0xff, 0xff),
	accentPink:   rl.NewColor(0xff, 0x8f, 0xab, 0xff),
	okGreen:      rl.NewColor(0x3f, 0xe0, 0x7a, 0xff),
	warnAmber:    rl.NewColor(0xff, 0xb8, 0x6c, 0xff),
	errRed:       rl.NewColor(0xff, 0x55, 0x55, 0xff),
	errLineBg:    rl.NewColor(0x38, 0x16, 0x1c, 0xff),
	btnBg:        rl.NewColor(0x1b, 0x22, 0x30, 0xff),
	btnHover:     rl.NewColor(0x26, 0x31, 0x45, 0xff),
	btnBorder:    rl.NewColor(0x32, 0x3d, 0x52, 0xff),
	scrollTrack:  rl.NewColor(0x12, 0x15, 0x1c, 0xff),
	scrollThumb:  rl.NewColor(0x35, 0x40, 0x54, 0xd0),

	comment:  rl.NewColor(0x6a, 0x73, 0x7d, 0xff),
	str:      rl.NewColor(0xa6, 0xe2, 0x2e, 0xff),
	escape:   rl.NewColor(0xf1, 0xfa, 0x8c, 0xff),
	colorLit: rl.NewColor(0xff, 0xdf, 0x6b, 0xff),
	control:  rl.NewColor(0xff, 0x79, 0xc6, 0xff),
	keyword:  rl.NewColor(0xff, 0x79, 0xc6, 0xff),
	prim:     rl.NewColor(0x4b, 0xe8, 0xff, 0xff),
	meshOp:   rl.NewColor(0xff, 0xb8, 0x6c, 0xff),
	builtin:  rl.NewColor(0x8b, 0xe9, 0xfd, 0xff),
	fn:       rl.NewColor(0xf1, 0xfa, 0x8c, 0xff),
	prop:     rl.NewColor(0x7a, 0xa2, 0xf7, 0xff),
	boolLit:  rl.NewColor(0xbd, 0x93, 0xf9, 0xff),
	constant: rl.NewColor(0xff, 0x55, 0x55, 0xff),
	number:   rl.NewColor(0xbd, 0x93, 0xf9, 0xff),
	rangeOp:  rl.NewColor(0xff, 0x79, 0xc6, 0xff),
	operator: rl.NewColor(0xff, 0x92, 0xdf, 0xff),
	punct:    rl.NewColor(0x8b, 0x98, 0xa8, 0xff),
}

func (th theme) tokenColor(kind lang.HighlightKind) rl.Color {
	switch kind {
	case lang.HLComment:
		return th.comment
	case lang.HLString:
		return th.str
	case lang.HLEscape:
		return th.escape
	case lang.HLColor:
		return th.colorLit
	case lang.HLControl:
		return th.control
	case lang.HLKeyword:
		return th.keyword
	case lang.HLPrimitive:
		return th.prim
	case lang.HLMeshOp:
		return th.meshOp
	case lang.HLBuiltin:
		return th.builtin
	case lang.HLFunction:
		return th.fn
	case lang.HLProperty:
		return th.prop
	case lang.HLBool:
		return th.boolLit
	case lang.HLConstant:
		return th.constant
	case lang.HLNumber:
		return th.number
	case lang.HLRange:
		return th.rangeOp
	case lang.HLOperator:
		return th.operator
	case lang.HLPunct:
		return th.punct
	default:
		return th.text
	}
}
