package git

import (
	"fmt"
	"math"
	"sort"
	"strconv"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/types"
)

const (
	commitNormal     = 0
	commitReverse    = 1
	commitHighlight  = 2
	commitMerge      = 3
	commitCherryPick = 4
)

// GitDirection is the graph layout direction.
type GitDirection string

const (
	dirLR GitDirection = "LR"
	dirTB GitDirection = "TB"
	dirBT GitDirection = "BT"
)

// GitCommit represents a single commit node in the graph.
type GitCommit struct {
	ID         string
	Message    string
	Seq        int
	Type       int
	Tags       []string
	Parents    []string
	Branch     string
	CustomType int
	HasCustom  bool
	CustomID   bool
}

// Model is a parsed git graph.
//
// It corresponds to GitModel in upstream Pele.
type Model struct {
	Title         string
	HasTitle      bool
	AccTitle      string
	HasAccTitle   bool
	AccDescr      string
	HasAccDescr   bool
	Direction     GitDirection
	Commits       *core.Map[string, *GitCommit]
	Branches      *core.Map[string, *string]
	Lanes         []string
	CurrentBranch string
	Head          *GitCommit
	Warnings      []string
}

var (
	reLeadWS = jsstr.Regexp(`^\s+`)
	reNLWS   = jsstr.Regexp(`\n\s+`)
)

func semanticFail(message string) {
	perr.Throw(perr.Of("gitGraph", perr.New(message, core.ErrSemantic)))
}

func typeCode(name string) int {
	switch name {
	case "REVERSE":
		return commitReverse
	case "HIGHLIGHT":
		return commitHighlight
	default:
		return commitNormal
	}
}

func buildGit(ast *gitGraphAst, config core.Config, title string, hasTitle bool) (model *Model, err error) {
	defer func() {
		if r := recover(); r != nil {
			if pe, ok := r.(*core.Error); ok {
				err = pe
				return
			}
			panic(r)
		}
	}()

	gitCfg := types.ConfigRecord(config, "gitGraph")
	mainName := "main"
	if s, ok := types.ConfigString(gitCfg, "mainBranchName"); ok {
		mainName = s
	}
	mainOrder := 0.0
	if n, ok := types.ConfigNumber(gitCfg, "mainBranchOrder"); ok {
		mainOrder = n
	}

	commits := core.NewMap[string, *GitCommit]()
	branches := core.NewMap[string, *string]()
	branches.Set(mainName, nil)
	orders := core.NewMap[string, *float64]()
	orders.Set(mainName, &mainOrder)
	var warnings []string
	var head *GitCommit
	current := mainName
	direction := dirLR
	seq := 0

	// Mermaid appends seven random hex digits to the sequence number. These digits are derived
	// from the sequence number instead, so the same text always gives the same ids.
	nextID := func() string {
		for salt := uint32(seq + 1); ; salt += 0x9e3779b1 {
			h := salt * 0x9e3779b1
			id := fmt.Sprintf("%d-%08x", seq, h)
			// slice first 7 hex digits after '-'
			dash := len(strconv.Itoa(seq)) + 1
			id = id[:dash+7]
			if !commits.Has(id) {
				return id
			}
		}
	}

	add := func(commit *GitCommit) {
		head = commit
		commits.Set(commit.ID, commit)
		idCopy := commit.ID
		branches.Set(current, &idCopy)
	}

	checkout := func(branch string) {
		if !branches.Has(branch) {
			semanticFail(fmt.Sprintf(`Trying to checkout branch which is not yet created. (Help try using "branch %s")`, branch))
		}
		current = branch
		idPtr, _ := branches.Get(branch)
		if idPtr != nil && *idPtr != "" {
			if c, ok := commits.Get(*idPtr); ok {
				head = c
			} else {
				head = nil
			}
		} else {
			head = nil
		}
	}

	if ast.dir != "" {
		direction = ast.dir
	}

	for _, stmt := range ast.statements {
		switch s := stmt.(type) {
		case *commitAst:
			id := s.id
			if id == "" {
				id = nextID()
			}
			typ := commitNormal
			if s.hasType {
				typ = typeCode(s.typ)
			}
			var tags []string
			if len(s.tags) > 0 {
				tags = make([]string, len(s.tags))
				copy(tags, s.tags)
			}
			var parents []string
			if head != nil {
				parents = []string{head.ID}
			}
			c := &GitCommit{
				ID:      id,
				Message: s.message,
				Seq:     seq,
				Type:    typ,
				Tags:    tags,
				Parents: parents,
				Branch:  current,
			}
			seq++
			if commits.Has(c.ID) {
				warnings = append(warnings, fmt.Sprintf("Commit ID %s already exists", c.ID))
			}
			add(c)

		case *branchAst:
			if branches.Has(s.name) {
				semanticFail(fmt.Sprintf(`Trying to create an existing branch. (Help: Either use a new name if you want create a new branch or try using "checkout %s")`, s.name))
			}
			if head != nil {
				idCopy := head.ID
				branches.Set(s.name, &idCopy)
			} else {
				branches.Set(s.name, nil)
			}
			ord := float64(s.order)
			orders.Set(s.name, &ord)
			checkout(s.name)

		case *mergeAst:
			other := s.branch
			customID := s.id
			currentHeadPtr, _ := branches.Get(current)
			otherHeadPtr, otherExists := branches.Get(other)
			var currentCommit, otherCommit *GitCommit
			if currentHeadPtr != nil && *currentHeadPtr != "" {
				currentCommit, _ = commits.Get(*currentHeadPtr)
			}
			if otherHeadPtr != nil && *otherHeadPtr != "" {
				otherCommit, _ = commits.Get(*otherHeadPtr)
			}
			if currentCommit != nil && otherCommit != nil && currentCommit.Branch == other {
				semanticFail(fmt.Sprintf(`Cannot merge branch '%s' into itself.`, other))
			}
			if current == other {
				semanticFail(`Incorrect usage of "merge". Cannot merge a branch to itself`)
			}
			if currentCommit == nil {
				semanticFail(fmt.Sprintf(`Incorrect usage of "merge". Current branch (%s)has no commits`, current))
			}
			if !otherExists {
				semanticFail(fmt.Sprintf(`Incorrect usage of "merge". Branch to be merged (%s) does not exist`, other))
			}
			if otherCommit == nil {
				semanticFail(fmt.Sprintf(`Incorrect usage of "merge". Branch to be merged (%s) has no commits`, other))
			}
			if currentCommit == otherCommit {
				semanticFail(`Incorrect usage of "merge". Both branches have same head`)
			}
			if customID != "" && commits.Has(customID) {
				semanticFail(fmt.Sprintf(`Incorrect usage of "merge". Commit with id:%s already exists, use different custom id`, customID))
			}
			id := customID
			if id == "" {
				id = nextID()
			}
			var parents []string
			if head != nil {
				oh := ""
				if otherHeadPtr != nil {
					oh = *otherHeadPtr
				}
				parents = []string{head.ID, oh}
			}
			var tags []string
			if len(s.tags) > 0 {
				tags = make([]string, len(s.tags))
				copy(tags, s.tags)
			}
			c := &GitCommit{
				ID:       id,
				Message:  fmt.Sprintf("merged branch %s into %s", other, current),
				Seq:      seq,
				Parents:  parents,
				Branch:   current,
				Type:     commitMerge,
				CustomID: customID != "",
				Tags:     tags,
			}
			if s.hasType {
				c.CustomType = typeCode(s.typ)
				c.HasCustom = true
			}
			seq++
			add(c)

		case *checkoutAst:
			checkout(s.branch)

		case *cherryPickingAst:
			var source *GitCommit
			if s.id != "" {
				source, _ = commits.Get(s.id)
			}
			if source == nil {
				semanticFail(`Incorrect usage of "cherryPick". Source commit id should exist and provided`)
			}
			if s.parent != "" {
				found := false
				for _, p := range source.Parents {
					if p == s.parent {
						found = true
						break
					}
				}
				if !found {
					semanticFail(`Invalid operation: The specified parent commit is not an immediate parent of the cherry-picked commit.`)
				}
			}
			if source.Type == commitMerge && s.parent == "" {
				semanticFail(`Incorrect usage of cherry-pick: If the source commit is a merge commit, an immediate parent commit must be specified.`)
			}
			if source.Branch == current {
				semanticFail(`Incorrect usage of "cherryPick". Source commit is already on current branch`)
			}
			currentHeadPtr, _ := branches.Get(current)
			if currentHeadPtr == nil || *currentHeadPtr == "" || !commits.Has(*currentHeadPtr) {
				semanticFail(fmt.Sprintf(`Incorrect usage of "cherry-pick". Current branch (%s)has no commits`, current))
			}
			var parents []string
			if head != nil {
				parents = []string{head.ID, source.ID}
			}
			var tags []string
			if len(s.tags) > 0 {
				for _, t := range s.tags {
					if t != "" {
						tags = append(tags, t)
					}
				}
			} else {
				tag := fmt.Sprintf("cherry-pick:%s", source.ID)
				if source.Type == commitMerge {
					tag += fmt.Sprintf("|parent:%s", s.parent)
				}
				tags = []string{tag}
			}
			c := &GitCommit{
				ID:      nextID(),
				Message: fmt.Sprintf("cherry-picked %s into %s", source.Message, current),
				Seq:     seq,
				Parents: parents,
				Branch:  current,
				Type:    commitCherryPick,
				Tags:    tags,
			}
			seq++
			add(c)
		}
	}

	type laneEntry struct {
		name  string
		order float64
		idx   int
	}
	entries := orders.Entries()
	sorted := make([]laneEntry, len(entries))
	for i, e := range entries {
		ord := 0.0
		if e.Value != nil && !math.IsNaN(*e.Value) {
			ord = *e.Value
		} else {
			f, _ := strconv.ParseFloat(fmt.Sprintf("0.%d", i), 64)
			ord = f
		}
		sorted[i] = laneEntry{name: e.Key, order: ord, idx: i}
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].order < sorted[j].order
	})
	lanes := make([]string, len(sorted))
	for i, e := range sorted {
		lanes[i] = e.name
	}

	finalTitle := ast.title
	finalHasTitle := ast.title != ""
	if !finalHasTitle && hasTitle {
		finalTitle = title
		finalHasTitle = true
	}

	model = &Model{
		Title:         finalTitle,
		HasTitle:      finalHasTitle,
		Direction:     direction,
		Commits:       commits,
		Branches:      branches,
		Lanes:         lanes,
		CurrentBranch: current,
		Head:          head,
		Warnings:      warnings,
	}
	if ast.accTitle != "" {
		model.AccTitle = reLeadWS.ReplaceAllString(ast.accTitle, "")
		model.HasAccTitle = true
	}
	if ast.accDescr != "" {
		model.AccDescr = reNLWS.ReplaceAllString(ast.accDescr, "\n")
		model.HasAccDescr = true
	}
	return model, nil
}
