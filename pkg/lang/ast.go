package lang

// Program is a parsed .mac scene.
type Program struct {
	Stmts []Stmt
}

type Stmt interface{ stmtNode() }
type Expr interface{ exprNode() }

type Prop struct {
	Name string
	Val  Expr
	Line int
	Col  int
}

type SceneStmt struct {
	Name  string
	Props []Prop
	Line  int
	Col   int
}

type CameraStmt struct {
	Props []Prop
	Line  int
	Col   int
}

type MatStmt struct {
	Name  string
	Props []Prop
	Line  int
	Col   int
}

// ObjStmt declares an object or a transform-only group. A group can contain
// child objects; children inherit the group's transform at render/export time.
type ObjStmt struct {
	Name     Expr
	MeshExpr Expr // nil for an empty container or group
	IsGroup  bool
	Body     []Stmt
	Line     int
	Col      int
}

type PropStmt struct{ Prop Prop }

type LetStmt struct {
	Name string
	Val  Expr
	Line int
	Col  int
}

type AssignStmt struct {
	Name string
	Val  Expr
	Line int
	Col  int
}

type ImportStmt struct {
	Path  string
	Alias string // optional module namespace alias
	Line  int
	Col   int
}

type ComponentStmt struct {
	Name          string
	Params        []string
	ParamDefaults []Expr
	Body          []Stmt
	Line          int
	Col           int
}

type SlotStmt struct {
	Name Expr
	Body []Stmt
	Line int
	Col  int
}

type ReplaceStmt struct {
	Target Expr
	Val    Expr // nil for inline body replacement or clearing a slot
	Body   []Stmt
	Line   int
	Col    int
}

type FnStmt struct {
	Name          string
	Params        []string
	ParamDefaults []Expr
	Body          []Stmt
	Line          int
	Col           int
}

type ReturnStmt struct {
	Val  Expr
	Line int
	Col  int
}

type ForStmt struct {
	Var      string
	Iterable Expr
	Body     []Stmt
	Line     int
	Col      int
}

type IfStmt struct {
	Cond Expr
	Then []Stmt
	Else []Stmt
	Line int
	Col  int
}

type ExprStmt struct{ Expr Expr }

type RigStmt struct {
	Name Expr
	Body []Stmt
	Line int
	Col  int
}

type BoneStmt struct {
	Name Expr
	Body []Stmt
	Line int
	Col  int
}

type AnimStmt struct {
	Name Expr
	Body []Stmt
	Line int
	Col  int
}

type KeyStmt struct {
	Time Expr
	Body []Stmt
	Line int
	Col  int
}

type PoseStmt struct {
	Bone Expr
	Body []Stmt
	Line int
	Col  int
}

type IKStmt struct {
	Bone Expr
	Body []Stmt
	Line int
	Col  int
}

func (SceneStmt) stmtNode()     {}
func (CameraStmt) stmtNode()    {}
func (MatStmt) stmtNode()       {}
func (ObjStmt) stmtNode()       {}
func (ImportStmt) stmtNode()    {}
func (ComponentStmt) stmtNode() {}
func (SlotStmt) stmtNode()      {}
func (ReplaceStmt) stmtNode()   {}
func (PropStmt) stmtNode()      {}
func (LetStmt) stmtNode()       {}
func (AssignStmt) stmtNode()    {}
func (FnStmt) stmtNode()        {}
func (ReturnStmt) stmtNode()    {}
func (ForStmt) stmtNode()       {}
func (IfStmt) stmtNode()        {}
func (ExprStmt) stmtNode()      {}
func (RigStmt) stmtNode()       {}
func (BoneStmt) stmtNode()      {}
func (AnimStmt) stmtNode()      {}
func (KeyStmt) stmtNode()       {}
func (PoseStmt) stmtNode()      {}
func (IKStmt) stmtNode()        {}

type NumberLit struct {
	Val  float64
	Line int
	Col  int
}

type StringLit struct {
	Val  string
	Line int
	Col  int
}

type BoolLit struct {
	Val  bool
	Line int
	Col  int
}

type ColorLit struct {
	RGBA [4]float32
	Line int
	Col  int
}

type ListLit struct {
	Elems []Expr
	Line  int
	Col   int
}

type RangeExpr struct {
	Start Expr
	End   Expr
	Line  int
	Col   int
}

type IdentExpr struct {
	Name string
	Line int
	Col  int
}

type UnaryExpr struct {
	Op   string
	Val  Expr
	Line int
	Col  int
}

type BinaryExpr struct {
	Op    string
	Left  Expr
	Right Expr
	Line  int
	Col   int
}

type CallArg struct {
	Name string // empty for positional arguments
	Val  Expr
	Line int
	Col  int
}

type CallExpr struct {
	Callee Expr
	Args   []CallArg
	Line   int
	Col    int
}

type IndexExpr struct {
	Target Expr
	Index  Expr
	Line   int
	Col    int
}

type MemberExpr struct {
	Target Expr
	Field  string
	Line   int
	Col    int
}

func (NumberLit) exprNode()  {}
func (StringLit) exprNode()  {}
func (BoolLit) exprNode()    {}
func (ColorLit) exprNode()   {}
func (ListLit) exprNode()    {}
func (RangeExpr) exprNode()  {}
func (IdentExpr) exprNode()  {}
func (UnaryExpr) exprNode()  {}
func (BinaryExpr) exprNode() {}
func (CallExpr) exprNode()   {}
func (IndexExpr) exprNode()  {}
func (MemberExpr) exprNode() {}
