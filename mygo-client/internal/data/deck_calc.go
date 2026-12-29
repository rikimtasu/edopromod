package data

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

func nChooseK(n, k int) float64 {
	if k < 0 || k > n {
		return 0
	}
	if k == 0 || k == n {
		return 1
	}
	return math.Round(math.Exp(logChoose(n, k)))
}

// ==================== 1. Card-Level Boolean & Arithmetic Combo Odds ====================

type comboTokKind int

const (
	ctEOF comboTokKind = iota
	ctIdent
	ctNum
	ctPlus
	ctMinus
	ctLParen
	ctRParen
	ctAnd
	ctOr
	ctNot
	ctGT
	ctGE
	ctLT
	ctLE
	ctEQ
	ctNE
)

type comboTok struct {
	kind comboTokKind
	text string
}

func tokenizeComboExpr(src string) ([]comboTok, error) {
	var out []comboTok
	i := 0
	n := len(src)
	for i < n {
		ch := src[i]
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			i++
			continue
		}
		if ch == '"' || ch == '\'' {
			quote := ch
			i++
			start := i
			for i < n && src[i] != quote {
				i++
			}
			if i >= n {
				return nil, fmt.Errorf("unterminated quoted card name")
			}
			out = append(out, comboTok{kind: ctIdent, text: src[start:i]})
			i++
			continue
		}
		switch ch {
		case '+':
			out = append(out, comboTok{kind: ctPlus, text: "+"})
			i++
			continue
		case '-':
			out = append(out, comboTok{kind: ctMinus, text: "-"})
			i++
			continue
		case '(':
			out = append(out, comboTok{kind: ctLParen, text: "("})
			i++
			continue
		case ')':
			out = append(out, comboTok{kind: ctRParen, text: ")"})
			i++
			continue
		case '&':
			if i+1 < n && src[i+1] == '&' {
				i += 2
			} else {
				i++
			}
			out = append(out, comboTok{kind: ctAnd, text: "&&"})
			continue
		case '|':
			if i+1 < n && src[i+1] == '|' {
				i += 2
			} else {
				i++
			}
			out = append(out, comboTok{kind: ctOr, text: "||"})
			continue
		case '!':
			if i+1 < n && src[i+1] == '=' {
				out = append(out, comboTok{kind: ctNE, text: "!="})
				i += 2
			} else {
				out = append(out, comboTok{kind: ctNot, text: "!"})
				i++
			}
			continue
		case '>':
			if i+1 < n && src[i+1] == '=' {
				out = append(out, comboTok{kind: ctGE, text: ">="})
				i += 2
			} else {
				out = append(out, comboTok{kind: ctGT, text: ">"})
				i++
			}
			continue
		case '<':
			if i+1 < n && src[i+1] == '=' {
				out = append(out, comboTok{kind: ctLE, text: "<="})
				i += 2
			} else {
				out = append(out, comboTok{kind: ctLT, text: "<"})
				i++
			}
			continue
		case '=':
			if i+1 < n && src[i+1] == '=' {
				i += 2
			} else {
				i++
			}
			out = append(out, comboTok{kind: ctEQ, text: "=="})
			continue
		}
		if ch >= '0' && ch <= '9' {
			start := i
			for i < n && src[i] >= '0' && src[i] <= '9' {
				i++
			}
			out = append(out, comboTok{kind: ctNum, text: src[start:i]})
			continue
		}
		// Identifier (supports #passcode, ASCII, CJK, underscores)
		start := i
		for i < n {
			c := src[i]
			if c == ' ' || c == '\t' || c == '\r' || c == '\n' ||
				c == '+' || c == '-' || c == '(' || c == ')' ||
				c == '&' || c == '|' || c == '!' || c == '>' || c == '<' || c == '=' ||
				c == '"' || c == '\'' {
				break
			}
			i++
		}
		word := src[start:i]
		low := strings.ToLower(word)
		switch low {
		case "and":
			out = append(out, comboTok{kind: ctAnd, text: "&&"})
		case "or":
			out = append(out, comboTok{kind: ctOr, text: "||"})
		case "not":
			out = append(out, comboTok{kind: ctNot, text: "!"})
		default:
			out = append(out, comboTok{kind: ctIdent, text: word})
		}
	}
	out = append(out, comboTok{kind: ctEOF})
	return out, nil
}

type comboNodeKind int

const (
	cnOr comboNodeKind = iota
	cnAnd
	cnNot
	cnCmp
)

type comboSumTerm struct {
	sign   int // +1 or -1
	varIdx int // index into parsed variable list (-1 if literal constant)
	lit    int
}

type comboNode struct {
	kind  comboNodeKind
	left  *comboNode
	right *comboNode
	op    comboTokKind
	lhs   []comboSumTerm
	rhs   int
}

func (n *comboNode) eval(counts []int) bool {
	if n == nil {
		return false
	}
	switch n.kind {
	case cnOr:
		return n.left.eval(counts) || n.right.eval(counts)
	case cnAnd:
		return n.left.eval(counts) && n.right.eval(counts)
	case cnNot:
		return !n.left.eval(counts)
	case cnCmp:
		sum := 0
		for _, t := range n.lhs {
			if t.varIdx >= 0 {
				sum += t.sign * counts[t.varIdx]
			} else {
				sum += t.sign * t.lit
			}
		}
		switch n.op {
		case ctGT:
			return sum > n.rhs
		case ctGE:
			return sum >= n.rhs
		case ctLT:
			return sum < n.rhs
		case ctLE:
			return sum <= n.rhs
		case ctEQ:
			return sum == n.rhs
		case ctNE:
			return sum != n.rhs
		}
	}
	return false
}

type comboParser struct {
	toks    []comboTok
	pos     int
	vars    []string
	varMap  map[string]int
}

func (p *comboParser) peek() comboTok {
	if p.pos >= len(p.toks) {
		return comboTok{kind: ctEOF}
	}
	return p.toks[p.pos]
}

func (p *comboParser) next() comboTok {
	t := p.peek()
	if p.pos < len(p.toks) {
		p.pos++
	}
	return t
}

func (p *comboParser) internVar(name string) int {
	key := strings.ToLower(strings.TrimSpace(name))
	if idx, ok := p.varMap[key]; ok {
		return idx
	}
	idx := len(p.vars)
	p.vars = append(p.vars, strings.TrimSpace(name))
	p.varMap[key] = idx
	return idx
}

func (p *comboParser) parseOr() (*comboNode, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == ctOr {
		p.next()
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = &comboNode{kind: cnOr, left: left, right: right}
	}
	return left, nil
}

func (p *comboParser) parseAnd() (*comboNode, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == ctAnd {
		p.next()
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = &comboNode{kind: cnAnd, left: left, right: right}
	}
	return left, nil
}

func (p *comboParser) parseUnary() (*comboNode, error) {
	if p.peek().kind == ctNot {
		p.next()
		sub, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &comboNode{kind: cnNot, left: sub}, nil
	}
	if p.peek().kind == ctLParen {
		p.next()
		sub, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if p.peek().kind != ctRParen {
			return nil, fmt.Errorf("missing closing ')'")
		}
		p.next()
		return sub, nil
	}
	return p.parseCmp()
}

func (p *comboParser) parseCmp() (*comboNode, error) {
	var terms []comboSumTerm
	sign := 1
	for {
		tok := p.peek()
		if tok.kind == ctIdent {
			p.next()
			terms = append(terms, comboSumTerm{sign: sign, varIdx: p.internVar(tok.text)})
		} else if tok.kind == ctNum {
			p.next()
			v, _ := strconv.Atoi(tok.text)
			terms = append(terms, comboSumTerm{sign: sign, varIdx: -1, lit: v})
		} else {
			return nil, fmt.Errorf("expected card/role name near %q", tok.text)
		}
		if p.peek().kind == ctPlus {
			p.next()
			sign = 1
			continue
		}
		if p.peek().kind == ctMinus {
			p.next()
			sign = -1
			continue
		}
		break
	}
	opTok := p.peek()
	switch opTok.kind {
	case ctGT, ctGE, ctLT, ctLE, ctEQ, ctNE:
		p.next()
		rhsTok := p.next()
		if rhsTok.kind != ctNum {
			return nil, fmt.Errorf("expected integer after %q, got %q", opTok.text, rhsTok.text)
		}
		rhs, err := strconv.Atoi(rhsTok.text)
		if err != nil {
			return nil, err
		}
		return &comboNode{kind: cnCmp, op: opTok.kind, lhs: terms, rhs: rhs}, nil
	default:
		// Shorthand: bare identifier means ">= 1" (e.g. "Starter && !Garnet").
		return &comboNode{kind: cnCmp, op: ctGE, lhs: terms, rhs: 1}, nil
	}
}

func parseComboExpression(expr string) (*comboNode, []string, error) {
	s := strings.TrimSpace(expr)
	if s == "" {
		return nil, nil, fmt.Errorf("enter a combo expression (e.g. Starter >= 1 && Garnet == 0)")
	}
	toks, err := tokenizeComboExpr(s)
	if err != nil {
		return nil, nil, err
	}
	p := &comboParser{toks: toks, varMap: make(map[string]int)}
	root, err := p.parseOr()
	if err != nil {
		return nil, nil, err
	}
	if p.peek().kind != ctEOF {
		return nil, nil, fmt.Errorf("unexpected token %q", p.peek().text)
	}
	return root, p.vars, nil
}

func foldCardToken(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// DeckCardSlot identifies one unique Main Deck card with its shorthand alias (c1, c2, ...).
type DeckCardSlot struct {
	Alias  string
	CardID uint32
	Name   string
	Copies int
	Role   CardRole
}

// ListDeckCardSlots returns unique Main Deck cards sorted by copies desc then name asc,
// assigning compact aliases c1..cN for quick combo expressions.
func ListDeckCardSlots(d *Deck, db *CardDB, overrides map[uint32]CardRole) []DeckCardSlot {
	if d == nil || len(d.Main) == 0 {
		return nil
	}
	counts := make(map[uint32]int, len(d.Main))
	for _, cid := range d.Main {
		counts[cid]++
	}
	slots := make([]DeckCardSlot, 0, len(counts))
	for cid, cnt := range counts {
		var card *Card
		name := fmt.Sprintf("#%d", cid)
		if db != nil {
			card = db.Cards[cid]
			if card != nil && card.Name != "" {
				name = card.Name
			}
		}
		role, ok := overrides[cid]
		if !ok {
			role = InferDefaultCardRole(card, db)
		}
		slots = append(slots, DeckCardSlot{
			CardID: cid,
			Name:   name,
			Copies: cnt,
			Role:   role,
		})
	}
	sort.Slice(slots, func(i, j int) bool {
		if slots[i].Copies != slots[j].Copies {
			return slots[i].Copies > slots[j].Copies
		}
		if slots[i].Name != slots[j].Name {
			return slots[i].Name < slots[j].Name
		}
		return slots[i].CardID < slots[j].CardID
	})
	for i := range slots {
		slots[i].Alias = fmt.Sprintf("c%d", i+1)
	}
	return slots
}

// ComboVarMatch describes how a variable token in a combo expression resolved against the deck.
type ComboVarMatch struct {
	Token   string
	Label   string
	Copies  int
	CardIDs []uint32
}

// ComboExprResult holds exact (or Monte Carlo fallback) probability results for a custom combo expression.
type ComboExprResult struct {
	Expression   string
	DeckSize     int
	FirstProb    float64 // Opening 5 cards
	SecondProb   float64 // Opening 6 cards
	Exact        bool
	Trials       int
	Variables    []ComboVarMatch
	MatchedCards map[uint32]bool
}

func resolveComboVar(token string, slots []DeckCardSlot, db *CardDB) (ComboVarMatch, error) {
	raw := strings.TrimSpace(token)
	low := strings.ToLower(raw)
	folded := foldCardToken(raw)

	// 1. Role aliases (Starter, Extender, Handtrap, Breaker, Garnet, Other)
	roleAlias := map[string]CardRole{
		"starter":      RoleStarter,
		"starters":     RoleStarter,
		"extender":     RoleExtender,
		"extenders":    RoleExtender,
		"handtrap":     RoleHandtrap,
		"handtraps":    RoleHandtrap,
		"ht":           RoleHandtrap,
		"breaker":      RoleBoardbreaker,
		"breakers":     RoleBoardbreaker,
		"boardbreaker": RoleBoardbreaker,
		"garnet":       RoleGarnet,
		"garnets":      RoleGarnet,
		"brick":        RoleGarnet,
		"bricks":       RoleGarnet,
		"other":        RoleNone,
		"flex":         RoleNone,
	}
	if role, ok := roleAlias[folded]; ok {
		var ids []uint32
		total := 0
		for _, sl := range slots {
			if sl.Role == role {
				ids = append(ids, sl.CardID)
				total += sl.Copies
			}
		}
		return ComboVarMatch{Token: raw, Label: CardRoleLabel(role), Copies: total, CardIDs: ids}, nil
	}

	// 2. Slot alias c1..cN
	for _, sl := range slots {
		if strings.EqualFold(sl.Alias, raw) {
			return ComboVarMatch{Token: raw, Label: sl.Name, Copies: sl.Copies, CardIDs: []uint32{sl.CardID}}, nil
		}
	}

	// 3. Explicit passcode (#12345678 or 12345678)
	numStr := strings.TrimPrefix(raw, "#")
	if cid64, err := strconv.ParseUint(numStr, 10, 32); err == nil && cid64 > 0 {
		cid := uint32(cid64)
		for _, sl := range slots {
			if sl.CardID == cid {
				return ComboVarMatch{Token: raw, Label: sl.Name, Copies: sl.Copies, CardIDs: []uint32{sl.CardID}}, nil
			}
		}
		return ComboVarMatch{Token: raw, Label: fmt.Sprintf("#%d", cid), Copies: 0}, nil
	}

	// 4. Exact or substring match against deck card names (folded, also checks NameEN / NameJA / NameZH)
	var exactMatches, subMatches []DeckCardSlot
	for _, sl := range slots {
		candidates := []string{sl.Name}
		if db != nil {
			if c := db.Cards[sl.CardID]; c != nil {
				if c.NameEN != "" {
					candidates = append(candidates, c.NameEN)
				}
				if c.NameJA != "" {
					candidates = append(candidates, c.NameJA)
				}
				if c.NameZH != "" {
					candidates = append(candidates, c.NameZH)
				}
			}
		}
		matchedExact := false
		matchedSub := false
		for _, cand := range candidates {
			fc := foldCardToken(cand)
			if fc == "" {
				continue
			}
			if fc == folded || strings.ToLower(strings.TrimSpace(cand)) == low {
				matchedExact = true
				break
			}
			if folded != "" && strings.Contains(fc, folded) {
				matchedSub = true
			}
		}
		if matchedExact {
			exactMatches = append(exactMatches, sl)
		} else if matchedSub {
			subMatches = append(subMatches, sl)
		}
	}
	chosen := exactMatches
	if len(chosen) == 0 {
		chosen = subMatches
	}
	if len(chosen) == 0 {
		return ComboVarMatch{}, fmt.Errorf("unknown card or role %q (use Starter, Extender, c1..cN, or card name)", raw)
	}
	ids := make([]uint32, 0, len(chosen))
	names := make([]string, 0, len(chosen))
	total := 0
	for _, sl := range chosen {
		ids = append(ids, sl.CardID)
		names = append(names, sl.Name)
		total += sl.Copies
	}
	lbl := names[0]
	if len(names) > 1 {
		lbl = fmt.Sprintf("%s (+%d)", names[0], len(names)-1)
	}
	return ComboVarMatch{Token: raw, Label: lbl, Copies: total, CardIDs: ids}, nil
}

// EvalComboExpr evaluates a boolean/arithmetic combo expression on a deck for Going 1st (5) and Going 2nd (6).
// Uses exact multivariate hypergeometric enumeration when tractable, automatically falling back to Monte Carlo.
func EvalComboExpr(d *Deck, db *CardDB, overrides map[uint32]CardRole, expr string) (*ComboExprResult, error) {
	if d == nil || len(d.Main) == 0 {
		return nil, fmt.Errorf("main deck is empty")
	}
	root, varNames, err := parseComboExpression(expr)
	if err != nil {
		return nil, err
	}
	slots := ListDeckCardSlots(d, db, overrides)
	resolved := make([]ComboVarMatch, len(varNames))
	matchedCards := make(map[uint32]bool)
	cardVarMask := make(map[uint32]uint64, len(slots))

	if len(varNames) > 64 {
		return nil, fmt.Errorf("expression references too many distinct variables (max 64)")
	}
	for vi, vName := range varNames {
		m, rErr := resolveComboVar(vName, slots, db)
		if rErr != nil {
			return nil, rErr
		}
		resolved[vi] = m
		for _, cid := range m.CardIDs {
			matchedCards[cid] = true
			cardVarMask[cid] |= uint64(1) << uint(vi)
		}
	}

	// Collapse deck into disjoint variable-membership buckets (typically 2..8 buckets).
	type deckBucket struct {
		mask   uint64
		copies int
	}
	maskCounts := make(map[uint64]int)
	for _, cid := range d.Main {
		maskCounts[cardVarMask[cid]]++
	}
	buckets := make([]deckBucket, 0, len(maskCounts))
	for mask, cnt := range maskCounts {
		buckets = append(buckets, deckBucket{mask: mask, copies: cnt})
	}
	sort.Slice(buckets, func(i, j int) bool { return buckets[i].mask < buckets[j].mask })

	N := len(d.Main)
	evalDraw := func(draw int) (prob float64, exact bool, trials int) {
		if draw <= 0 {
			return 0, true, 0
		}
		if draw > N {
			draw = N
		}
		totalWays := nChooseK(N, draw)
		if totalWays <= 0 {
			return 0, true, 0
		}

		// Try exact multinomial hypergeometric DFS with node cap (fast & exact for <= 250k states).
		const exactNodeBudget = 250000
		nodes := 0
		exceeded := false
		varCounts := make([]int, len(varNames))
		var goodWays float64

		// Suffix sum of remaining copies for pruning impossible branches.
		suf := make([]int, len(buckets)+1)
		for i := len(buckets) - 1; i >= 0; i-- {
			suf[i] = suf[i+1] + buckets[i].copies
		}

		var dfs func(idx, rem int, ways float64)
		dfs = func(idx, rem int, ways float64) {
			if exceeded {
				return
			}
			nodes++
			if nodes > exactNodeBudget {
				exceeded = true
				return
			}
			if idx == len(buckets)-1 {
				b := buckets[idx]
				if rem < 0 || rem > b.copies {
					return
				}
				w := ways * nChooseK(b.copies, rem)
				if b.mask != 0 && rem > 0 {
					for vi := 0; vi < len(varNames); vi++ {
						if b.mask&(uint64(1)<<uint(vi)) != 0 {
							varCounts[vi] += rem
						}
					}
				}
				if root.eval(varCounts) {
					goodWays += w
				}
				if b.mask != 0 && rem > 0 {
					for vi := 0; vi < len(varNames); vi++ {
						if b.mask&(uint64(1)<<uint(vi)) != 0 {
							varCounts[vi] -= rem
						}
					}
				}
				return
			}
			b := buckets[idx]
			minTake := rem - suf[idx+1]
			if minTake < 0 {
				minTake = 0
			}
			maxTake := b.copies
			if maxTake > rem {
				maxTake = rem
			}
			for take := minTake; take <= maxTake; take++ {
				if b.mask != 0 && take > 0 {
					for vi := 0; vi < len(varNames); vi++ {
						if b.mask&(uint64(1)<<uint(vi)) != 0 {
							varCounts[vi] += take
						}
					}
				}
				dfs(idx+1, rem-take, ways*nChooseK(b.copies, take))
				if b.mask != 0 && take > 0 {
					for vi := 0; vi < len(varNames); vi++ {
						if b.mask&(uint64(1)<<uint(vi)) != 0 {
							varCounts[vi] -= take
						}
					}
				}
				if exceeded {
					return
				}
			}
		}

		dfs(0, draw, 1.0)
		if !exceeded {
			p := goodWays / totalWays
			if p < 0 {
				p = 0
			} else if p > 1 {
				p = 1
			}
			return p, true, 0
		}

		// Monte Carlo fallback (100k trials, deterministic seed for reproducible UI numbers)
		const mcTrials = 100000
		rng := rand.New(rand.NewPCG(0x59474f4255494c44, uint64(N*31+draw)))
		deckMasks := make([]uint64, N)
		for i, cid := range d.Main {
			deckMasks[i] = cardVarMask[cid]
		}
		scratch := make([]uint64, N)
		hits := 0
		for t := 0; t < mcTrials; t++ {
			copy(scratch, deckMasks)
			for vi := range varCounts {
				varCounts[vi] = 0
			}
			for k := 0; k < draw; k++ {
				j := k + rng.IntN(N-k)
				scratch[k], scratch[j] = scratch[j], scratch[k]
				m := scratch[k]
				if m != 0 {
					for vi := 0; vi < len(varNames); vi++ {
						if m&(uint64(1)<<uint(vi)) != 0 {
							varCounts[vi]++
						}
					}
				}
			}
			if root.eval(varCounts) {
				hits++
			}
		}
		return float64(hits) / float64(mcTrials), false, mcTrials
	}

	p5, ex5, tr5 := evalDraw(5)
	p6, ex6, tr6 := evalDraw(6)
	trials := tr5
	if tr6 > trials {
		trials = tr6
	}
	return &ComboExprResult{
		Expression:   strings.TrimSpace(expr),
		DeckSize:     N,
		FirstProb:    p5,
		SecondProb:   p6,
		Exact:        ex5 && ex6,
		Trials:       trials,
		Variables:    resolved,
		MatchedCards: matchedCards,
	}, nil
}

// ==================== 2. Target-Consistency Ratio Optimizer ====================

// RatioChange describes adding or cutting copies of one card in a RatioPlan.
type RatioChange struct {
	CardID uint32
	Name   string
	Delta  int // +1, +2, -1, -2
	From   int
	To     int
}

// RatioPlan is one concrete copy-ratio adjustment suggested by OptimizeDeckRatios.
type RatioPlan struct {
	Strategy    string // "keep", "expand", "trim"
	Changes     []RatioChange
	NewDeckSize int
	NewProb     float64
	DeltaProb   float64
	ReachTarget bool
	IsBest      bool
}

// RatioOptimizeReport groups suggested copy adjustments into Keep / Expand / Trim strategies.
type RatioOptimizeReport struct {
	Expression  string
	DrawCount   int
	CurrentRate float64
	TargetRate  float64
	Reached     bool
	KeepPlans   []RatioPlan
	ExpandPlans []RatioPlan
	TrimPlans   []RatioPlan
}

// OptimizeDeckRatios searches copy-count tweaks (0..3, respecting banlist limits and 40..60 deck bounds)
// to raise a deck's opening probability for expr toward targetRate (0..1).
func OptimizeDeckRatios(d *Deck, db *CardDB, bl *Banlist, overrides map[uint32]CardRole, expr string, drawCount int, targetRate float64) (*RatioOptimizeReport, error) {
	if d == nil || len(d.Main) == 0 {
		return nil, fmt.Errorf("main deck is empty")
	}
	if drawCount != 6 {
		drawCount = 5
	}
	if targetRate <= 0 {
		targetRate = 0.85
	}
	if targetRate > 0.999 {
		targetRate = 0.999
	}

	baseRes, err := EvalComboExpr(d, db, overrides, expr)
	if err != nil {
		return nil, err
	}
	curProb := baseRes.FirstProb
	if drawCount == 6 {
		curProb = baseRes.SecondProb
	}

	rep := &RatioOptimizeReport{
		Expression:  baseRes.Expression,
		DrawCount:   drawCount,
		CurrentRate: curProb,
		TargetRate:  targetRate,
		Reached:     curProb >= targetRate,
	}

	slots := ListDeckCardSlots(d, db, overrides)
	maxLegal := func(cid uint32) int {
		if db == nil || bl == nil {
			return 3
		}
		if c := db.Cards[cid]; c != nil {
			return bl.LimitOf(c)
		}
		return 3
	}

	// Separate addable key cards (referenced by expression & < maxLegal) and cuttable non-key cards.
	var addable []DeckCardSlot
	var cuttable []DeckCardSlot
	for _, sl := range slots {
		lim := maxLegal(sl.CardID)
		if baseRes.MatchedCards[sl.CardID] {
			if sl.Copies < lim {
				addable = append(addable, sl)
			}
		} else if sl.Copies > 0 {
			cuttable = append(cuttable, sl)
		}
	}
	// Sort cuttable: prefer cutting garnets/other first, then highest-copy fillers.
	sort.Slice(cuttable, func(i, j int) bool {
		prio := func(r CardRole) int {
			switch r {
			case RoleNone:
				return 0
			case RoleBoardbreaker:
				return 1
			case RoleHandtrap:
				return 2
			case RoleExtender:
				return 3
			default:
				return 4
			}
		}
		pi, pj := prio(cuttable[i].Role), prio(cuttable[j].Role)
		if pi != pj {
			return pi < pj
		}
		return cuttable[i].Copies > cuttable[j].Copies
	})

	// Limit candidate pool so optimization completes in < 15ms even on 60-card decks.
	if len(addable) > 8 {
		addable = addable[:8]
	}
	if len(cuttable) > 8 {
		cuttable = cuttable[:8]
	}

	evalPlan := func(strategy string, changes []RatioChange) (RatioPlan, bool) {
		cand := ApplyRatioPlan(d, RatioPlan{Changes: changes})
		if len(cand.Main) < 40 || len(cand.Main) > 60 {
			return RatioPlan{}, false
		}
		res, eErr := EvalComboExpr(cand, db, overrides, expr)
		if eErr != nil {
			return RatioPlan{}, false
		}
		np := res.FirstProb
		if drawCount == 6 {
			np = res.SecondProb
		}
		if np <= curProb+0.0005 {
			return RatioPlan{}, false
		}
		return RatioPlan{
			Strategy:    strategy,
			Changes:     changes,
			NewDeckSize: len(cand.Main),
			NewProb:     np,
			DeltaProb:   np - curProb,
			ReachTarget: np >= targetRate,
		}, true
	}

	// Strategy 1: Keep Deck Size (+1/-1 and +2/-2 swaps)
	for _, add := range addable {
		addRoom := maxLegal(add.CardID) - add.Copies
		for _, cut := range cuttable {
			if cut.CardID == add.CardID {
				continue
			}
			for step := 1; step <= 2 && step <= addRoom && step <= cut.Copies; step++ {
				if pl, ok := evalPlan("keep", []RatioChange{
					{CardID: add.CardID, Name: add.Name, Delta: step, From: add.Copies, To: add.Copies + step},
					{CardID: cut.CardID, Name: cut.Name, Delta: -step, From: cut.Copies, To: cut.Copies - step},
				}); ok {
					rep.KeepPlans = append(rep.KeepPlans, pl)
				}
			}
		}
	}

	// Strategy 2: Expand Deck (+1/+2/+3 copies of key cards)
	for _, add := range addable {
		addRoom := maxLegal(add.CardID) - add.Copies
		for step := 1; step <= 2 && step <= addRoom && len(d.Main)+step <= 60; step++ {
			if pl, ok := evalPlan("expand", []RatioChange{
				{CardID: add.CardID, Name: add.Name, Delta: step, From: add.Copies, To: add.Copies + step},
			}); ok {
				rep.ExpandPlans = append(rep.ExpandPlans, pl)
			}
		}
	}
	// Also test adding +1 to two different addable key cards if room permits.
	for i := 0; i < len(addable) && i < 4; i++ {
		for j := i + 1; j < len(addable) && j < 4; j++ {
			if len(d.Main)+2 > 60 {
				continue
			}
			a1, a2 := addable[i], addable[j]
			if pl, ok := evalPlan("expand", []RatioChange{
				{CardID: a1.CardID, Name: a1.Name, Delta: 1, From: a1.Copies, To: a1.Copies + 1},
				{CardID: a2.CardID, Name: a2.Name, Delta: 1, From: a2.Copies, To: a2.Copies + 1},
			}); ok {
				rep.ExpandPlans = append(rep.ExpandPlans, pl)
			}
		}
	}

	// Strategy 3: Trim Deck (cut 1..3 non-key cards while staying >= 40)
	if len(d.Main) > 40 {
		for _, cut := range cuttable {
			for step := 1; step <= 3 && step <= cut.Copies && len(d.Main)-step >= 40; step++ {
				if pl, ok := evalPlan("trim", []RatioChange{
					{CardID: cut.CardID, Name: cut.Name, Delta: -step, From: cut.Copies, To: cut.Copies - step},
				}); ok {
					rep.TrimPlans = append(rep.TrimPlans, pl)
				}
			}
		}
	}

	rankPlans := func(plans []RatioPlan) []RatioPlan {
		if len(plans) == 0 {
			return nil
		}
		totalEdits := func(p RatioPlan) int {
			sum := 0
			for _, c := range p.Changes {
				if c.Delta < 0 {
					sum -= c.Delta
				} else {
					sum += c.Delta
				}
			}
			return sum
		}
		sort.Slice(plans, func(i, j int) bool {
			if plans[i].ReachTarget != plans[j].ReachTarget {
				return plans[i].ReachTarget
			}
			if plans[i].ReachTarget {
				ei, ej := totalEdits(plans[i]), totalEdits(plans[j])
				if ei != ej {
					return ei < ej
				}
			}
			return plans[i].NewProb > plans[j].NewProb
		})
		if len(plans) > 5 {
			plans = plans[:5]
		}
		plans[0].IsBest = true
		return plans
	}

	rep.KeepPlans = rankPlans(rep.KeepPlans)
	rep.ExpandPlans = rankPlans(rep.ExpandPlans)
	rep.TrimPlans = rankPlans(rep.TrimPlans)
	return rep, nil
}

// ApplyRatioPlan returns a cloned Deck with plan's copy-count adjustments applied.
func ApplyRatioPlan(d *Deck, plan RatioPlan) *Deck {
	if d == nil {
		return &Deck{}
	}
	out := &Deck{
		Name:  d.Name,
		Main:  append([]uint32(nil), d.Main...),
		Extra: append([]uint32(nil), d.Extra...),
		Side:  append([]uint32(nil), d.Side...),
	}
	for _, ch := range plan.Changes {
		if ch.Delta > 0 {
			for k := 0; k < ch.Delta; k++ {
				out.Main = append(out.Main, ch.CardID)
			}
		} else if ch.Delta < 0 {
			rem := -ch.Delta
			kept := out.Main[:0]
			for _, id := range out.Main {
				if id == ch.CardID && rem > 0 {
					rem--
					continue
				}
				kept = append(kept, id)
			}
			out.Main = kept
		}
	}
	return out
}

// ==================== 3. Whole-Deck HOPT Duplicate / Brick Rate ====================

// CardDuplicateRow holds exact opening duplicate probabilities for one multi-copy card.
type CardDuplicateRow struct {
	CardID   uint32
	Name     string
	Copies   int
	DupFirst float64 // P(draw >= 2 in 5)
	DupSec   float64 // P(draw >= 2 in 6)
}

// DuplicateBrickReport holds per-card and exact whole-deck any-duplicate brick rates.
type DuplicateBrickReport struct {
	MainCount   int
	AnyDupFirst float64 // Exact P(draw >= 2 of ANY card in 5)
	AnyDupSec   float64 // Exact P(draw >= 2 of ANY card in 6)
	Rows        []CardDuplicateRow
}

// ComputeDuplicateBrickReport computes exact per-card P(draw >= 2) and exact overall
// P(opening at least one duplicate copy of any card) via dynamic programming.
func ComputeDuplicateBrickReport(d *Deck, db *CardDB) *DuplicateBrickReport {
	rep := &DuplicateBrickReport{}
	if d == nil || len(d.Main) == 0 {
		return rep
	}
	N := len(d.Main)
	rep.MainCount = N
	counts := make(map[uint32]int, len(d.Main))
	for _, cid := range d.Main {
		counts[cid]++
	}

	// Exact DP: waysNoDup[k] = ways to draw k cards with <= 1 copy of every unique card.
	exactAnyDup := func(draw int) float64 {
		if draw <= 1 || draw > N {
			return 0
		}
		total := nChooseK(N, draw)
		if total <= 0 {
			return 0
		}
		dp := make([]float64, draw+1)
		dp[0] = 1
		for _, c := range counts {
			fc := float64(c)
			for k := draw; k >= 1; k-- {
				dp[k] += dp[k-1] * fc
			}
		}
		p := 1.0 - (dp[draw] / total)
		if p < 0 {
			return 0
		}
		if p > 1 {
			return 1
		}
		return p
	}

	rep.AnyDupFirst = exactAnyDup(5)
	rep.AnyDupSec = exactAnyDup(6)

	for cid, cnt := range counts {
		if cnt < 2 {
			continue
		}
		name := fmt.Sprintf("#%d", cid)
		if db != nil {
			if c := db.Cards[cid]; c != nil && c.Name != "" {
				name = c.Name
			}
		}
		rep.Rows = append(rep.Rows, CardDuplicateRow{
			CardID:   cid,
			Name:     name,
			Copies:   cnt,
			DupFirst: HypergeomAtLeast(N, cnt, 5, 2),
			DupSec:   HypergeomAtLeast(N, cnt, 6, 2),
		})
	}
	sort.Slice(rep.Rows, func(i, j int) bool {
		if rep.Rows[i].Copies != rep.Rows[j].Copies {
			return rep.Rows[i].Copies > rep.Rows[j].Copies
		}
		return rep.Rows[i].Name < rep.Rows[j].Name
	})
	return rep
}

// ==================== 4. Opponent Handtrap Interruption Risk Estimator ====================

// OpponentHandtrapSpec defines one opponent handtrap and the chokepoint category it hits.
type OpponentHandtrapSpec struct {
	ID       string
	Name     string
	Category string // "search", "monster", "summon", "summon5", "multi_add"
	Count    int
}

// DefaultOpponentHandtraps returns a competitive modern OCG/TCG opponent handtrap baseline.
func DefaultOpponentHandtraps() []OpponentHandtrapSpec {
	return []OpponentHandtrapSpec{
		{ID: "ash", Name: "Ash Blossom", Category: "search", Count: 3},
		{ID: "imperm", Name: "Infinite Impermanence", Category: "monster", Count: 3},
		{ID: "veiler", Name: "Effect Veiler", Category: "monster", Count: 2},
		{ID: "maxxc", Name: "Maxx \"C\" / Fuwalos", Category: "summon", Count: 3},
		{ID: "nibiru", Name: "Nibiru", Category: "summon5", Count: 1},
		{ID: "droll", Name: "Droll & Lock Bird", Category: "multi_add", Count: 2},
	}
}

// InterruptionDetailRow holds the draw odds for one active opponent handtrap.
type InterruptionDetailRow struct {
	ID       string
	Name     string
	Category string
	Count    int
	OpenProb float64
}

// InterruptionRiskReport summarizes opponent interruption odds against active deck chokepoints.
type InterruptionRiskReport struct {
	OppDeckSize      int
	OppHandSize      int
	ActiveCopies     int
	InterruptProb    float64 // P(opponent opens >= 1 live handtrap)
	MultiInterrupt   float64 // P(opponent opens >= 2 live handtraps)
	CleanPlayProb    float64 // 1 - InterruptProb
	RiskLevel        string  // "low", "medium", "high"
	Details          []InterruptionDetailRow
}

// ComputeInterruptionRisk calculates exact hypergeometric odds that an opponent opens
// live handtraps matching your deck's enabled chokepoints.
func ComputeInterruptionRisk(oppDeckSize, oppHandSize int, traps []OpponentHandtrapSpec, activeCategories map[string]bool) *InterruptionRiskReport {
	if oppDeckSize < 20 {
		oppDeckSize = 40
	}
	if oppHandSize < 1 {
		oppHandSize = 5
	}
	if oppHandSize > oppDeckSize {
		oppHandSize = oppDeckSize
	}
	rep := &InterruptionRiskReport{
		OppDeckSize: oppDeckSize,
		OppHandSize: oppHandSize,
	}
	totalCopies := 0
	for _, ht := range traps {
		if ht.Count <= 0 {
			continue
		}
		if len(activeCategories) > 0 && !activeCategories[ht.Category] {
			continue
		}
		cnt := ht.Count
		if cnt > oppDeckSize {
			cnt = oppDeckSize
		}
		totalCopies += cnt
		rep.Details = append(rep.Details, InterruptionDetailRow{
			ID:       ht.ID,
			Name:     ht.Name,
			Category: ht.Category,
			Count:    cnt,
			OpenProb: HypergeomAtLeast(oppDeckSize, cnt, oppHandSize, 1),
		})
	}
	if totalCopies > oppDeckSize {
		totalCopies = oppDeckSize
	}
	rep.ActiveCopies = totalCopies
	rep.InterruptProb = HypergeomAtLeast(oppDeckSize, totalCopies, oppHandSize, 1)
	rep.MultiInterrupt = HypergeomAtLeast(oppDeckSize, totalCopies, oppHandSize, 2)
	rep.CleanPlayProb = math.Max(0, 1.0-rep.InterruptProb)
	switch {
	case rep.InterruptProb >= 0.70:
		rep.RiskLevel = "high"
	case rep.InterruptProb >= 0.45:
		rep.RiskLevel = "medium"
	default:
		rep.RiskLevel = "low"
	}
	return rep
}
