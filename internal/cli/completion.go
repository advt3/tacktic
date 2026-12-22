package cli

import (
	"fmt"
	"os"

	"github.com/alecthomas/kong"
	"github.com/willabides/kongplete"
)

type completionCmd struct {
	Shell string `arg:"" enum:"bash,zsh,fish" help:"Shell to print the script for: bash, zsh or fish."`
}

func (completionCmd) Help() string {
	return "Prints a script that completes tacktic commands and flags. The script calls tacktic itself, so completions always match the installed version. Enable it for new shells: bash, add `source <(tacktic completion bash)` to ~/.bashrc; zsh, add `source <(tacktic completion zsh)` to ~/.zshrc; fish, run `tacktic completion fish > ~/.config/fish/completions/tacktic.fish`."
}

const (
	bashScript = "complete -C tacktic tacktic\n"
	zshScript  = "autoload -U +X bashcompinit && bashcompinit\ncomplete -o nospace -C tacktic tacktic\n"
	fishScript = `function __complete_tacktic
    set -lx COMP_LINE (commandline -cp)
    test -z (commandline -ct)
    and set COMP_LINE "$COMP_LINE "
    tacktic
end
complete -f -c tacktic -a "(__complete_tacktic)"
`
)

func (c completionCmd) Run(e *env) error {
	scripts := map[string]string{"bash": bashScript, "zsh": zshScript, "fish": fishScript}
	s, ok := scripts[c.Shell]
	if !ok {
		return fmt.Errorf("unknown shell %q", c.Shell)
	}
	fmt.Fprint(e.out, s)
	return nil
}

// complete answers a shell completion request. The scripts above make the shell
// run tacktic with COMP_LINE set; any other run is a normal command.
func complete(k *kong.Kong) {
	if os.Getenv("COMP_LINE") != "" {
		kongplete.Complete(k)
	}
}
