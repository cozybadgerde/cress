package content

import (
	"fmt"
	"slices"
	"strings"
)

const maxListedFileErrors = 20

// FileError is a validation error in one content source.
type FileError struct {
	Source string
	Err    error
}

// FileErrors reports every invalid content source of one build, sorted by
// source path. Its message lists at most maxListedFileErrors entries.
type FileErrors []FileError

func (errs FileErrors) Error() string {
	if len(errs) == 1 {
		return errs[0].Err.Error()
	}
	var message strings.Builder
	fmt.Fprintf(&message, "%d content files have errors", len(errs))
	for _, fileErr := range errs[:min(len(errs), maxListedFileErrors)] {
		message.WriteString("\n" + fileErr.Err.Error())
	}
	if hidden := len(errs) - maxListedFileErrors; hidden > 0 {
		fmt.Fprintf(&message, "\n… and %d more", hidden)
	}
	return message.String()
}

// Unwrap returns the individual errors for errors.Is and errors.As.
func (errs FileErrors) Unwrap() []error {
	unwrapped := make([]error, len(errs))
	for index, fileErr := range errs {
		unwrapped[index] = fileErr.Err
	}
	return unwrapped
}

func (errs FileErrors) sorted() FileErrors {
	slices.SortStableFunc(errs, func(first, second FileError) int {
		return strings.Compare(first.Source, second.Source)
	})
	return errs
}
