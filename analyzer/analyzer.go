package analyzer

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

const (
	diagnosticStartLower = "log message must start with a lowercase letter"
	diagnosticEnglish    = "log message must be in English (Latin letters only)"
	diagnosticChars      = "log message contains disallowed characters"
	diagnosticSensitive  = "log message (or fields) may contain sensitive data"
)

type Settings struct {
	SensitiveWords []string
	AllowRunes     string
}

func defaultSettings() Settings {
	return Settings{
		SensitiveWords: []string{
			"password",
			"passwd",
			"pwd",
			"token",
			"api_key",
			"apikey",
			"secret",
			"access_token",
			"refresh_token",
			"private_key",
		},
		AllowRunes: " '-",
	}
}

func New() *analysis.Analyzer {
	settings := defaultSettings()

	var sensitiveWords string
	var allowRunes string

	an := &analysis.Analyzer{
		Name:     "loglint",
		Doc:      "checks slog/zap log messages against message rules",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Run: func(pass *analysis.Pass) (any, error) {
			cfg := settings
			if sensitiveWords != "" {
				cfg.SensitiveWords = splitCSV(sensitiveWords)
			}
			if allowRunes != "" {
				cfg.AllowRunes = allowRunes
			}
			return run(pass, cfg)
		},
	}

	an.Flags.StringVar(&sensitiveWords, "sensitive-words", "", "comma-separated list of sensitive keywords (case-insensitive)")
	an.Flags.StringVar(&allowRunes, "allow-runes", "", "extra allowed characters (default: space, apostrophe, hyphen)")

	return an
}

func NewFromConfig(conf any) (*analysis.Analyzer, error) {
	an := New()

	if conf == nil {
		return an, nil
	}

	m, ok := conf.(map[string]any)
	if !ok {
		return an, fmt.Errorf("unexpected config type: %T", conf)
	}

	if v, ok := m["sensitive_words"]; ok {
		s, ok := v.(string)
		if !ok {
			return an, fmt.Errorf("sensitive_words must be string, got %T", v)
		}
		_ = an.Flags.Set("sensitive-words", s)
	}

	if v, ok := m["allow_runes"]; ok {
		s, ok := v.(string)
		if !ok {
			return an, fmt.Errorf("allow_runes must be string, got %T", v)
		}
		_ = an.Flags.Set("allow-runes", s)
	}

	return an, nil
}

type logCall struct {
	msgIndex int
	kind     string
	isFormat bool
}

func run(pass *analysis.Pass, cfg Settings) (any, error) {
	ins := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)

	sensitiveRe, err := compileSensitive(cfg.SensitiveWords)
	if err != nil {
		return nil, err
	}
	labelRe, _ := compileSensitiveLabel(cfg.SensitiveWords)

	extraAllowed := make(map[rune]struct{})
	for _, r := range cfg.AllowRunes {
		extraAllowed[r] = struct{}{}
	}

	nodeFilter := []ast.Node{(*ast.CallExpr)(nil)}
	ins.Preorder(nodeFilter, func(n ast.Node) {
		call := n.(*ast.CallExpr)
		info, ok := classifyLogCall(pass.TypesInfo, call)
		if !ok {
			return
		}
		if info.msgIndex < 0 || info.msgIndex >= len(call.Args) {
			return
		}

		msgExpr := call.Args[info.msgIndex]
		msgText, msgLit, msgOk := extractConstString(pass.TypesInfo, msgExpr)
		msgFragments, msgIdents := collectStringFragments(msgExpr)
		isComposed := isComposedStringExpr(msgExpr)

		if msgOk {
			reportRuleStartLower(pass, msgExpr, msgLit, msgText)
			reportRuleEnglish(pass, msgExpr, msgText)
			reportRuleChars(pass, msgExpr, msgText, extraAllowed, info.isFormat)
		}

		var sensitivePos token.Pos
		if (len(msgIdents) > 0 || isComposed) && (hasSensitiveIdent(sensitiveRe, msgIdents) || hasSensitiveLabel(labelRe, msgFragments)) {
			sensitivePos = msgExpr.Pos()
		} else {
			sensitivePos = findSensitiveFieldKey(pass, info, call, sensitiveRe)
		}
		if sensitivePos != token.NoPos {
			pass.Reportf(sensitivePos, diagnosticSensitive)
		}
	})

	return nil, nil
}

func classifyLogCall(info *types.Info, call *ast.CallExpr) (logCall, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return logCall{}, false
	}

	obj, ok := info.Uses[sel.Sel]
	if !ok {
		return logCall{}, false
	}
	fn, ok := obj.(*types.Func)
	if !ok || fn.Pkg() == nil {
		return logCall{}, false
	}

	pkgPath := fn.Pkg().Path()
	name := fn.Name()

	if pkgPath == "log/slog" {
		switch name {
		case "Debug", "Info", "Warn", "Error":
			return logCall{msgIndex: 0, kind: "slog"}, true
		case "Log":
			return logCall{msgIndex: 2, kind: "slog"}, true
		}
	}

	if pkgPath == "go.uber.org/zap" {
		switch name {
		case "Debug", "Info", "Warn", "Error", "DPanic", "Panic", "Fatal":
			return logCall{msgIndex: 0, kind: "zap"}, true
		case "Debugf", "Infof", "Warnf", "Errorf", "DPanicf", "Panicf", "Fatalf":
			return logCall{msgIndex: 0, kind: "zap", isFormat: true}, true
		case "Debugw", "Infow", "Warnw", "Errorw", "DPanicw", "Panicw", "Fatalw":
			return logCall{msgIndex: 0, kind: "zap"}, true
		}
	}

	return logCall{}, false
}

func extractConstString(info *types.Info, expr ast.Expr) (string, *ast.BasicLit, bool) {
	if lit, ok := expr.(*ast.BasicLit); ok && lit.Kind == token.STRING {
		s, err := strconv.Unquote(lit.Value)
		if err != nil {
			return "", nil, false
		}
		return s, lit, true
	}

	if tv, ok := info.Types[expr]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
		return constant.StringVal(tv.Value), nil, true
	}

	return "", nil, false
}

func collectStringFragments(expr ast.Expr) (fragments []string, idents []string) {
	switch e := expr.(type) {
	case *ast.BasicLit:
		if e.Kind == token.STRING {
			if s, err := strconv.Unquote(e.Value); err == nil {
				fragments = append(fragments, s)
			}
		}
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			lf, li := collectStringFragments(e.X)
			rf, ri := collectStringFragments(e.Y)
			fragments = append(fragments, lf...)
			fragments = append(fragments, rf...)
			idents = append(idents, li...)
			idents = append(idents, ri...)
		}
	case *ast.Ident:
		idents = append(idents, e.Name)
	case *ast.SelectorExpr:
		idents = append(idents, e.Sel.Name)
	}

	return fragments, idents
}

func reportRuleStartLower(pass *analysis.Pass, pos ast.Expr, lit *ast.BasicLit, msg string) {
	trimmed := strings.TrimLeftFunc(msg, unicode.IsSpace)
	if trimmed == "" {
		return
	}

	var firstLetter rune
	var firstLetterByteIdx int
	for i, r := range trimmed {
		if unicode.IsLetter(r) {
			firstLetter = r
			firstLetterByteIdx = i
			break
		}
	}
	if firstLetter == 0 {
		return
	}
	if !unicode.IsUpper(firstLetter) {
		return
	}

	d := analysis.Diagnostic{Message: diagnosticStartLower, Pos: pos.Pos(), End: pos.End()}
	if lit != nil {
		runeLen := utf8.RuneLen(firstLetter)
		if runeLen <= 0 {
			runeLen = len(string(firstLetter))
		}
		newMsg := trimmed[:firstLetterByteIdx] + string(unicode.ToLower(firstLetter)) + trimmed[firstLetterByteIdx+runeLen:]
		prefixLen := len(msg) - len(trimmed)
		newMsg = msg[:prefixLen] + newMsg

		newLit := quoteLike(lit.Value, newMsg)
		d.SuggestedFixes = []analysis.SuggestedFix{{
			Message: "make first letter lowercase",
			TextEdits: []analysis.TextEdit{{
				Pos:     lit.Pos(),
				End:     lit.End(),
				NewText: []byte(newLit),
			}},
		}}
		d.Pos = lit.Pos()
		d.End = lit.End()
	}
	pass.Report(d)
}

func reportRuleEnglish(pass *analysis.Pass, pos ast.Expr, msg string) {
	for _, r := range msg {
		if !unicode.IsLetter(r) {
			continue
		}
		if unicode.In(r, unicode.Latin) {
			continue
		}
		pass.Reportf(pos.Pos(), diagnosticEnglish)
		return
	}
}

func reportRuleChars(pass *analysis.Pass, pos ast.Expr, msg string, extraAllowed map[rune]struct{}, allowPercent bool) {
	for _, r := range msg {
		if unicode.IsLetter(r) {
			continue
		}
		if unicode.IsDigit(r) {
			continue
		}
		if unicode.IsSpace(r) {
			continue
		}
		if allowPercent && r == '%' {
			continue
		}
		if _, ok := extraAllowed[r]; ok {
			continue
		}
		pass.Reportf(pos.Pos(), diagnosticChars)
		return
	}
}

func findSensitiveFieldKey(pass *analysis.Pass, info logCall, call *ast.CallExpr, sensitiveRe *regexp.Regexp) token.Pos {
	if sensitiveRe == nil {
		return token.NoPos
	}

	start := info.msgIndex + 1
	if start < 0 {
		start = 0
	}
	for i := start; i < len(call.Args); i++ {
		arg := call.Args[i]

		if s, _, ok := extractConstString(pass.TypesInfo, arg); ok {
			if hasSensitiveInText(sensitiveRe, s) {
				return arg.Pos()
			}
		}

		ce, ok := arg.(*ast.CallExpr)
		if !ok {
			continue
		}
		sel, ok := ce.Fun.(*ast.SelectorExpr)
		if !ok {
			continue
		}
		obj, ok := pass.TypesInfo.Uses[sel.Sel]
		if !ok {
			continue
		}
		fn, ok := obj.(*types.Func)
		if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "go.uber.org/zap" {
			continue
		}
		if len(ce.Args) == 0 {
			continue
		}
		key, _, ok := extractConstString(pass.TypesInfo, ce.Args[0])
		if !ok {
			continue
		}
		if hasSensitiveInText(sensitiveRe, key) {
			return ce.Args[0].Pos()
		}
	}

	return token.NoPos
}

func compileSensitive(words []string) (*regexp.Regexp, error) {
	words = normalizeWords(words)
	if len(words) == 0 {
		return nil, nil
	}

	for i := range words {
		words[i] = regexp.QuoteMeta(words[i])
	}
	pattern := "(?i)(?:" + strings.Join(words, "|") + ")"
	return regexp.Compile(pattern)
}

func compileSensitiveLabel(words []string) (*regexp.Regexp, error) {
	words = normalizeWords(words)
	if len(words) == 0 {
		return nil, nil
	}
	for i := range words {
		words[i] = regexp.QuoteMeta(words[i])
	}
	pattern := "(?i)(?:" + strings.Join(words, "|") + ")\\s*[:=]"
	return regexp.Compile(pattern)
}

func hasSensitiveIdent(re *regexp.Regexp, idents []string) bool {
	if re == nil {
		return false
	}
	for _, id := range idents {
		if id == "" {
			continue
		}
		if re.FindStringIndex(id) != nil {
			return true
		}
	}
	return false
}

func hasSensitiveLabel(re *regexp.Regexp, fragments []string) bool {
	if re == nil {
		return false
	}
	for _, f := range fragments {
		if f == "" {
			continue
		}
		if re.FindStringIndex(f) != nil {
			return true
		}
	}
	return false
}

func isComposedStringExpr(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.BinaryExpr:
		return e.Op == token.ADD
	case *ast.CallExpr:
		return true
	default:
		return false
	}
}

func normalizeWords(words []string) []string {
	out := make([]string, 0, len(words))
	for _, w := range words {
		w = strings.TrimSpace(w)
		if w == "" {
			continue
		}
		out = append(out, w)
	}
	return out
}

func hasSensitiveInText(re *regexp.Regexp, s string) bool {
	if re == nil {
		return false
	}
	return re.FindStringIndex(s) != nil
}

func splitCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func quoteLike(originalLiteral, newValue string) string {
	if strings.HasPrefix(originalLiteral, "`") {
		if strings.ContainsRune(newValue, '`') {
			return strconv.Quote(newValue)
		}
		return "`" + newValue + "`"
	}
	return strconv.Quote(newValue)
}
