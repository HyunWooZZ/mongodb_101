// Package tutorial runs the commands of the guides' hands-on parts, as a
// learner would type them, and finds those that no longer work.
//
// What it reads in a guide besides the commands:
//
//	"// In shell 1", "// In shell 2"   which of two shells the lines are for
//	"both shells"                      for one after the other
//	"read the error"                   these lines are meant to fail
//	"says nothing"                     these lines print nothing
//	"repeat until it says true"        the line is run again until it does
//	prose with "while it ..."          the block before goes on meanwhile
package tutorial

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Section is one hands-on part: a quest's heading and its command blocks.
type Section struct {
	Title  string
	Blocks []Block
}

// Block is a fenced block of commands.
type Block struct {
	Lang string // bash or javascript
	Body string
	// Background: the next block is for another terminal, while this one
	// goes on.
	Background bool
}

// Step is a group of lines for one shell of a javascript block.
type Step struct {
	Shell int // 1 or 2
	Code  string
	// Fails: the guide says that there is an error to read.
	Fails bool
	// Silent: the guide says that there is nothing to see.
	Silent bool
	// Repeat: until it says true.
	Repeat bool
}

var (
	fence    = regexp.MustCompile("(?s)```(\\w+)\n(.*?)```")
	inShell  = regexp.MustCompile(`(?i)^//.*\bshell ([12])\b`)
	inBoth   = regexp.MustCompile(`(?i)^//.*\bboth shells\b`)
	anError  = regexp.MustCompile(`(?i)read the error`)
	silent   = regexp.MustCompile(`(?i)says nothing`)
	repeated = regexp.MustCompile(`(?i)repeat until it says true`)
	whileIt  = regexp.MustCompile(`(?i)\bwhile it\b`)
	opens    = regexp.MustCompile(`^mongosh "([^"]+)"$`)
)

// Parse returns the parts of a guide that have commands.
func Parse(guide string) ([]Section, error) {
	_, quests, ok := strings.Cut(guide, "\n## Quests\n")
	if !ok {
		return nil, nil
	}
	quests, _, _ = strings.Cut(quests, "\n## ")
	var out []Section
	for _, part := range strings.Split(quests, "\n### ")[1:] {
		title, body, _ := strings.Cut(part, "\n")
		s := Section{Title: title}
		at := fence.FindAllStringSubmatchIndex(body, -1)
		for i, m := range at {
			b := Block{Lang: body[m[2]:m[3]], Body: body[m[4]:m[5]]}
			if b.Lang != "bash" && b.Lang != "javascript" {
				return nil, fmt.Errorf("%s: a block of %q cannot be run", title, b.Lang)
			}
			if i+1 < len(at) {
				b.Background = whileIt.MatchString(body[m[1]:at[i+1][0]])
			}
			s.Blocks = append(s.Blocks, b)
		}
		if len(s.Blocks) > 0 {
			out = append(out, s)
		}
	}
	return out, nil
}

// Opens returns the commands of a bash block, and the address of the shell
// that its last line opens, if it does.
func (b Block) Opens() (commands, uri string) {
	body := strings.TrimRight(b.Body, "\n")
	i := strings.LastIndex(body, "\n")
	if m := opens.FindStringSubmatch(body[i+1:]); m != nil {
		return body[:i+1], m[1]
	}
	return b.Body, ""
}

// Steps splits a javascript block at its empty lines and wherever another
// shell begins.
func (b Block) Steps() []Step {
	var out []Step
	shells := []int{1}
	var lines []string
	flush := func() {
		code := strings.Join(lines, "\n")
		lines = nil
		// Comments alone are nothing to run.
		if !slices.ContainsFunc(strings.Split(code, "\n"), func(l string) bool {
			l = strings.TrimSpace(l)
			return l != "" && !strings.HasPrefix(l, "//")
		}) {
			return
		}
		for _, s := range shells {
			out = append(out, Step{Shell: s, Code: code, Fails: anError.MatchString(code), Silent: silent.MatchString(code)})
		}
	}
	for _, line := range strings.Split(b.Body, "\n") {
		next := shells
		switch m := inShell.FindStringSubmatch(line); {
		case m != nil:
			next = []int{int(m[1][0] - '0')}
		case inBoth.MatchString(line):
			next = []int{1, 2}
		case strings.TrimSpace(line) == "":
			flush()
			continue
		}
		if repeated.MatchString(line) {
			flush()
			out = append(out, Step{Shell: shells[0], Code: line, Repeat: true})
			continue
		}
		if fmt.Sprint(next) != fmt.Sprint(shells) {
			flush()
			shells = next
		}
		lines = append(lines, line)
	}
	flush()
	return out
}
