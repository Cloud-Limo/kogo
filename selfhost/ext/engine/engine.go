// Package engine is the Go of engine.kg, the checker's own extension,
// written by hand as Kogo's spec/13-bindings.md (13.1) says. Each
// function answers what Go's engine says of a text, as check/call.go
// asks it.
package engine

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

func RegexError(pattern string) *string {
	if _, err := regexp.Compile(pattern); err != nil {
		why := strings.TrimPrefix(err.Error(), "error parsing regexp: ")
		return &why
	}
	return nil
}

func Rfc3339Error(text string) *string {
	_, err := time.Parse(time.RFC3339, text)
	if err == nil {
		return nil
	}
	why := err.Error()
	var pe *time.ParseError
	if errors.As(err, &pe) {
		why = cmp.Or(strings.TrimPrefix(pe.Message, ": "), fmt.Sprintf("cannot read %q where it expects %q", pe.ValueElem, pe.LayoutElem))
	}
	return &why
}
