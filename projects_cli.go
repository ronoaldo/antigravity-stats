package main

import (
	"flag"
	"fmt"
	"io"
	"sort"
	"strings"

	"antigravity-stats/internal/stats"
)

func runProjectsCLI(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printProjectsUsage(stderr)
		return 2
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list", "ls":
		return runProjectsList(rest, stdout, stderr)
	case "add":
		return runProjectsAdd(rest, stdout, stderr)
	case "remove", "rm":
		return runProjectsRemove(rest, stdout, stderr)
	case "test":
		return runProjectsTest(rest, stdout, stderr)
	case "-h", "--help", "help":
		printProjectsUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "subcomando desconhecido: %q\n\n", sub)
		printProjectsUsage(stderr)
		return 2
	}
}

func printProjectsUsage(w io.Writer) {
	fmt.Fprintln(w, "Uso: antigravity-stats projects <subcomando> [opções]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Subcomandos:")
	fmt.Fprintln(w, "  list   [-projects <arquivo>]                                Lista projetos configurados")
	fmt.Fprintln(w, "  add    [-projects <arquivo>] [-regex] [-dry-run] <nome> <padrão...>  Adiciona caminhos ou regexes (re:...)")
	fmt.Fprintln(w, "  remove [-projects <arquivo>] <nome> [padrão...]             Remove padrões ou o projeto inteiro")
	fmt.Fprintln(w, "  test   [-regex] <padrão...>                                 Testa quais workspaces das sessões casam")
}

func resolveProjectsFile(flagVal string) (string, error) {
	if flagVal != "" {
		return flagVal, nil
	}
	return stats.DefaultProjectsPath()
}

func addDataSourceFlags(fs *flag.FlagSet, cfg *stats.Config) {
	defaults := stats.DefaultConfig()
	fs.StringVar(&cfg.AntigravityDir, "antigravity-dir", defaults.AntigravityDir, "diretório de dados do Antigravity")
	fs.StringVar(&cfg.CLIDir, "cli-dir", defaults.CLIDir, "diretório de dados do Antigravity CLI")
	fs.StringVar(&cfg.SDKDir, "sdk-dir", defaults.SDKDir, "diretório de dados do Antigravity SDK")
}

// parseFlagsAnywhere parses flags even when they appear after positional arguments
// (e.g., `projects add datalab -regex "agy_ping_.*"`).
func parseFlagsAnywhere(fs *flag.FlagSet, args []string) error {
	valueFlags := make(map[string]bool)
	fs.VisitAll(func(f *flag.Flag) {
		type bf interface {
			IsBoolFlag() bool
		}
		if b, ok := f.Value.(bf); ok && b.IsBoolFlag() {
			return
		}
		valueFlags[f.Name] = true
	})

	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i:]...)
			break
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if !strings.Contains(name, "=") && valueFlags[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	return fs.Parse(append(flags, pos...))
}

func runProjectsList(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("projects list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	projectsFile := fs.String("projects", "", "arquivo projects.json")
	if err := parseFlagsAnywhere(fs, args); err != nil {
		return 2
	}
	path, err := resolveProjectsFile(*projectsFile)
	if err != nil {
		fmt.Fprintf(stderr, "erro ao resolver projects.json: %v\n", err)
		return 1
	}
	cfg, err := stats.LoadProjectsConfig(path)
	if err != nil {
		fmt.Fprintf(stderr, "erro ao ler %s: %v\n", path, err)
		return 1
	}
	fmt.Fprintf(stdout, "Arquivo: %s\n", path)
	if len(cfg) == 0 {
		fmt.Fprintln(stdout, "(nenhum projeto configurado)")
		return 0
	}
	names := make([]string, 0, len(cfg))
	for k := range cfg {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintf(stdout, "%s:\n", name)
		for _, p := range cfg[name] {
			fmt.Fprintf(stdout, "  - %s\n", p)
		}
	}
	return 0
}

func runProjectsAdd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("projects add", flag.ContinueOnError)
	fs.SetOutput(stderr)
	projectsFile := fs.String("projects", "", "arquivo projects.json")
	var asRegex bool
	fs.BoolVar(&asRegex, "regex", false, "tratar padrões informados como regex (adiciona prefixo re:)")
	fs.BoolVar(&asRegex, "r", false, "atalho para -regex")
	dryRun := fs.Bool("dry-run", false, "apenas mostra quais workspaces casam, sem salvar")
	var dataCfg stats.Config
	addDataSourceFlags(fs, &dataCfg)
	if err := parseFlagsAnywhere(fs, args); err != nil {
		return 2
	}
	pos := fs.Args()
	if len(pos) < 2 {
		fmt.Fprintln(stderr, "uso: antigravity-stats projects add [-projects <arquivo>] [-regex] [-dry-run] <nome> <padrão...>")
		return 2
	}
	name := pos[0]
	patterns := pos[1:]

	if *dryRun {
		ds, err := stats.Load(dataCfg)
		if err != nil {
			fmt.Fprintf(stderr, "erro ao carregar sessões: %v\n", err)
			return 1
		}
		matches, err := stats.MatchWorkspaces(ds.Sessions, patterns, asRegex)
		if err != nil {
			fmt.Fprintf(stderr, "erro no padrão: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Dry-run para projeto %q (%d workspace(s) encontrado(s)):\n", name, len(matches))
		for _, m := range matches {
			fmt.Fprintf(stdout, "  - %s (%d sessões, %d tokens)\n", m.Path, m.Sessions, m.TotalTokens)
		}
		return 0
	}

	path, err := resolveProjectsFile(*projectsFile)
	if err != nil {
		fmt.Fprintf(stderr, "erro ao resolver projects.json: %v\n", err)
		return 1
	}
	cfg, err := stats.LoadProjectsConfig(path)
	if err != nil {
		fmt.Fprintf(stderr, "erro ao ler %s: %v\n", path, err)
		return 1
	}
	added, err := stats.AddProjectPatterns(cfg, name, patterns, asRegex)
	if err != nil {
		fmt.Fprintf(stderr, "erro: %v\n", err)
		return 1
	}
	if err := stats.SaveProjectsConfig(path, cfg); err != nil {
		fmt.Fprintf(stderr, "erro ao salvar %s: %v\n", path, err)
		return 1
	}
	fmt.Fprintf(stdout, "Projeto %q atualizado em %s (%d novo(s) padrão(ões), total %d).\n", name, path, len(added), len(cfg[name]))
	for _, p := range added {
		fmt.Fprintf(stdout, "  + %s\n", p)
	}
	return 0
}

func runProjectsRemove(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("projects remove", flag.ContinueOnError)
	fs.SetOutput(stderr)
	projectsFile := fs.String("projects", "", "arquivo projects.json")
	if err := parseFlagsAnywhere(fs, args); err != nil {
		return 2
	}
	pos := fs.Args()
	if len(pos) < 1 {
		fmt.Fprintln(stderr, "uso: antigravity-stats projects remove [-projects <arquivo>] <nome> [padrão...]")
		return 2
	}
	name := pos[0]
	patterns := pos[1:]

	path, err := resolveProjectsFile(*projectsFile)
	if err != nil {
		fmt.Fprintf(stderr, "erro ao resolver projects.json: %v\n", err)
		return 1
	}
	cfg, err := stats.LoadProjectsConfig(path)
	if err != nil {
		fmt.Fprintf(stderr, "erro ao ler %s: %v\n", path, err)
		return 1
	}
	removed, deleted, err := stats.RemoveProjectPatterns(cfg, name, patterns)
	if err != nil {
		fmt.Fprintf(stderr, "erro: %v\n", err)
		return 1
	}
	if err := stats.SaveProjectsConfig(path, cfg); err != nil {
		fmt.Fprintf(stderr, "erro ao salvar %s: %v\n", path, err)
		return 1
	}
	if deleted {
		fmt.Fprintf(stdout, "Projeto %q removido de %s (%d padrão(ões)).\n", name, path, removed)
	} else {
		fmt.Fprintf(stdout, "Removido(s) %d padrão(ões) de %q em %s (restam %d).\n", removed, name, path, len(cfg[name]))
	}
	return 0
}

func runProjectsTest(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("projects test", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var asRegex bool
	fs.BoolVar(&asRegex, "regex", false, "tratar padrões informados como regex (adiciona prefixo re:)")
	fs.BoolVar(&asRegex, "r", false, "atalho para -regex")
	var dataCfg stats.Config
	addDataSourceFlags(fs, &dataCfg)
	if err := parseFlagsAnywhere(fs, args); err != nil {
		return 2
	}
	patterns := fs.Args()
	if len(patterns) == 0 {
		fmt.Fprintln(stderr, "uso: antigravity-stats projects test [-regex] <padrão...>")
		return 2
	}
	ds, err := stats.Load(dataCfg)
	if err != nil {
		fmt.Fprintf(stderr, "erro ao carregar sessões: %v\n", err)
		return 1
	}
	matches, err := stats.MatchWorkspaces(ds.Sessions, patterns, asRegex)
	if err != nil {
		fmt.Fprintf(stderr, "erro no padrão: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "%d workspace(s) correspondente(s):\n", len(matches))
	for _, m := range matches {
		fmt.Fprintf(stdout, "  - %s (%d sessões, %d tokens)\n", m.Path, m.Sessions, m.TotalTokens)
	}
	return 0
}
