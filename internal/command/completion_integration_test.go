package command_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompletionInShells(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping shell integration test")
	}
	directory := filepath.Join(t.TempDir(), "bin with spaces")
	if err := os.Mkdir(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(directory, "cress")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", executable, "../../cmd/cress") // #nosec G204 -- build the checked-in command into the test directory
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build cress: %v\n%s", err, output)
	}
	tests := []struct {
		shell  string
		args   []string
		script string
	}{
		{"bash", []string{"--noprofile", "--norc", "-c"}, `
source /dev/stdin <<< "$(cress completion bash)"
COMP_WORDS=(cress site in); COMP_CWORD=2; _cress_completion
printf '%s\n' "${COMPREPLY[@]}"
COMP_WORDS=(cress site init --title "A B" --t); COMP_CWORD=5; _cress_completion
printf '%s\n' "${COMPREPLY[@]}"
`},
		{"zsh", []string{"-f", "-c"}, `
compdef() { :; }
_describe() { print -rl -- "${options[@]}"; }
_files() { :; }
source =(cress completion zsh)
words=(cress site in); CURRENT=3; _cress_completion
words=(cress site init --title "A B" --t); CURRENT=6; _cress_completion
`},
		{"fish", []string{"--no-config", "-c"}, `
cress completion fish | source
complete -C "cress site in"
complete -C 'cress site init --title "A B" --t'
`},
	}
	for _, test := range tests {
		t.Run(test.shell, func(t *testing.T) {
			shell, err := exec.LookPath(test.shell)
			if err != nil {
				t.Skipf("%s is not installed", test.shell)
			}
			cmd := exec.CommandContext(t.Context(), shell, append(test.args, test.script)...) // #nosec G204 -- run fixed completion tests using the selected shell
			cmd.Dir = t.TempDir()
			cmd.Env = append(os.Environ(), "PATH="+directory+string(os.PathListSeparator)+os.Getenv("PATH"))
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%s completion: %v\n%s", test.shell, err, output)
			}
			for _, want := range []string{"init", "--title", "--theme"} {
				if !strings.Contains(string(output), want) {
					t.Errorf("%s completion missing %q:\n%s", test.shell, want, output)
				}
			}
		})
	}
}
