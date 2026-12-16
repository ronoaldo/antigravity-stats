package stats

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// ProjectNone is the Filter.Projects value selecting sessions without a workspace.
const ProjectNone = "none"

// RegexPrefix marks a pattern in projects.json as a Go regular expression.
const RegexPrefix = "re:"

type regexRule struct {
	name string
	re   *regexp.Regexp
}

// ProjectResolver maps raw workspace paths to stable project keys. Symlinked
// paths collapse into the same key, and optional aliases merge renamed or
// moved folders (or "re:<pattern>" regexes) under a single user-chosen project name.
type ProjectResolver struct {
	aliases  map[string]string // resolved path -> alias name
	regexes  []regexRule       // ordered regex rules
	resolved map[string]string // raw path -> resolved path (cache)
	rawCount map[string]map[string]int
}

// DefaultProjectsPath returns the default per-user projects.json path.
func DefaultProjectsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "antigravity-stats", "projects.json"), nil
}

// LoadProjectsConfig reads a projects.json file. Missing files return an empty map.
func LoadProjectsConfig(path string) (map[string][]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string][]string{}, nil
		}
		return nil, err
	}
	if strings.TrimSpace(string(raw)) == "" {
		return map[string][]string{}, nil
	}
	var cfg map[string][]string
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	if cfg == nil {
		cfg = map[string][]string{}
	}
	return cfg, nil
}

// SaveProjectsConfig writes a projects.json file, creating parent directories if needed.
func SaveProjectsConfig(path string, cfg map[string][]string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

// ValidateProjectName reports whether name is a valid user-defined project alias.
func ValidateProjectName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("nome do projeto não pode ser vazio")
	}
	if strings.EqualFold(name, ProjectNone) {
		return fmt.Errorf("nome do projeto %q é reservado", ProjectNone)
	}
	if strings.HasPrefix(name, "/") {
		return fmt.Errorf("nome do projeto %q não pode começar com '/'", name)
	}
	return nil
}

// CompileProjectPattern validates a project pattern (literal path or "re:<regex>").
func CompileProjectPattern(pattern string) (*regexp.Regexp, error) {
	if !strings.HasPrefix(pattern, RegexPrefix) {
		return nil, nil
	}
	expr := strings.TrimPrefix(pattern, RegexPrefix)
	if expr == "" {
		return nil, fmt.Errorf("expressão regular vazia após %q", RegexPrefix)
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return nil, fmt.Errorf("expressão regular inválida %q: %w", expr, err)
	}
	return re, nil
}

// NewProjectResolver builds a resolver from an optional aliases file:
// a JSON object mapping a project name to the list of folders or "re:<regex>" patterns it comprises.
func NewProjectResolver(aliasesPath string) (*ProjectResolver, error) {
	r := &ProjectResolver{
		aliases:  make(map[string]string),
		resolved: make(map[string]string),
		rawCount: make(map[string]map[string]int),
	}
	aliasesPath = strings.TrimSpace(aliasesPath)
	if aliasesPath == "" {
		return r, nil
	}
	raw, err := os.ReadFile(aliasesPath)
	if err != nil {
		return r, err
	}
	var cfg map[string][]string
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return r, err
	}
	names := make([]string, 0, len(cfg))
	for name := range cfg {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, rawName := range names {
		name := strings.TrimSpace(rawName)
		if ValidateProjectName(name) != nil {
			continue
		}
		for _, p := range cfg[rawName] {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			if re, err := CompileProjectPattern(p); err != nil {
				return r, fmt.Errorf("projeto %q: %w", name, err)
			} else if re != nil {
				r.regexes = append(r.regexes, regexRule{name: name, re: re})
				continue
			}
			r.aliases[r.resolve(p)] = name
		}
	}
	return r, nil
}

// resolve follows symlinks of the deepest existing ancestor, so folders that
// were since renamed or deleted still normalize through symlinked parents.
func (r *ProjectResolver) resolve(p string) string {
	if v, ok := r.resolved[p]; ok {
		return v
	}
	clean := filepath.Clean(p)
	out := clean
	rest := ""
	for cur := clean; ; cur = filepath.Dir(cur) {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			out = filepath.Join(real, rest)
			break
		}
		if parent := filepath.Dir(cur); parent == cur {
			break
		}
		rest = filepath.Join(filepath.Base(cur), rest)
	}
	r.resolved[p] = out
	return out
}

// Resolve returns the deduplicated project keys for a session's workspaces.
func (r *ProjectResolver) Resolve(workspaces []string) []string {
	var keys []string
	seen := make(map[string]struct{})
	for _, w := range workspaces {
		if strings.TrimSpace(w) == "" {
			continue
		}
		clean := filepath.Clean(w)
		key := r.resolve(w)
		if name, ok := r.aliases[key]; ok {
			key = name
		} else {
			for _, rule := range r.regexes {
				if rule.re.MatchString(key) || (clean != key && rule.re.MatchString(clean)) {
					key = rule.name
					break
				}
			}
		}
		if r.rawCount[key] == nil {
			r.rawCount[key] = make(map[string]int)
		}
		r.rawCount[key][clean]++
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
	}
	return keys
}

// AddProjectPatterns validates and appends deduplicated patterns (paths or "re:<regex>")
// to project name in cfg, returning the newly added patterns.
func AddProjectPatterns(cfg map[string][]string, name string, patterns []string, asRegex bool) ([]string, error) {
	name = strings.TrimSpace(name)
	if err := ValidateProjectName(name); err != nil {
		return nil, err
	}
	if len(patterns) == 0 {
		return nil, fmt.Errorf("informe ao menos um caminho ou padrão")
	}
	existing := cfg[name]
	var added []string
	for _, raw := range patterns {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if asRegex && !strings.HasPrefix(p, RegexPrefix) {
			p = RegexPrefix + p
		}
		if strings.HasPrefix(p, RegexPrefix) {
			if _, err := CompileProjectPattern(p); err != nil {
				return nil, err
			}
		} else {
			if abs, err := filepath.Abs(p); err == nil {
				p = abs
			} else {
				p = filepath.Clean(p)
			}
		}
		if !slices.Contains(existing, p) {
			existing = append(existing, p)
			added = append(added, p)
		}
	}
	if len(added) == 0 && len(existing) == 0 {
		return nil, fmt.Errorf("nenhum padrão válido informado")
	}
	cfg[name] = existing
	return added, nil
}

// RemoveProjectPatterns removes either specific patterns from project name,
// or the entire project entry when patterns is empty.
func RemoveProjectPatterns(cfg map[string][]string, name string, patterns []string) (removed int, projectDeleted bool, err error) {
	name = strings.TrimSpace(name)
	cur, ok := cfg[name]
	if !ok {
		return 0, false, fmt.Errorf("projeto %q não encontrado", name)
	}
	if len(patterns) == 0 {
		delete(cfg, name)
		return len(cur), true, nil
	}
	drop := make(map[string]bool, len(patterns))
	for _, raw := range patterns {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		drop[p] = true
		if !strings.HasPrefix(p, RegexPrefix) {
			if abs, err := filepath.Abs(p); err == nil {
				drop[abs] = true
			}
			drop[filepath.Clean(p)] = true
		}
	}
	kept := make([]string, 0, len(cur))
	for _, p := range cur {
		if drop[p] {
			removed++
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		delete(cfg, name)
		projectDeleted = true
	} else {
		cfg[name] = kept
	}
	return removed, projectDeleted, nil
}

// WorkspaceMatch summarizes a distinct workspace path matched by a pattern test.
type WorkspaceMatch struct {
	Path        string
	Sessions    int
	TotalTokens int64
}

// MatchWorkspaces returns distinct session workspaces matching any of patterns,
// sorted by session count then path.
func MatchWorkspaces(sessions []Session, patterns []string, asRegex bool) ([]WorkspaceMatch, error) {
	var regexes []*regexp.Regexp
	exact := make(map[string]bool)
	r := &ProjectResolver{resolved: make(map[string]string)}
	for _, raw := range patterns {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if asRegex && !strings.HasPrefix(p, RegexPrefix) {
			p = RegexPrefix + p
		}
		if strings.HasPrefix(p, RegexPrefix) {
			re, err := CompileProjectPattern(p)
			if err != nil {
				return nil, err
			}
			regexes = append(regexes, re)
		} else {
			if abs, err := filepath.Abs(p); err == nil {
				p = abs
			}
			exact[r.resolve(p)] = true
		}
	}
	acc := make(map[string]*WorkspaceMatch)
	for _, s := range sessions {
		matchedInSession := make(map[string]bool)
		for _, w := range s.Workspaces {
			clean := filepath.Clean(w)
			resolved := r.resolve(w)
			hit := exact[resolved]
			if !hit {
				for _, re := range regexes {
					if re.MatchString(resolved) || (clean != resolved && re.MatchString(clean)) {
						hit = true
						break
					}
				}
			}
			if !hit || matchedInSession[clean] {
				continue
			}
			matchedInSession[clean] = true
			m, ok := acc[clean]
			if !ok {
				m = &WorkspaceMatch{Path: clean}
				acc[clean] = m
			}
			m.Sessions++
			m.TotalTokens += s.TotalTokens
		}
	}
	out := make([]WorkspaceMatch, 0, len(acc))
	for _, m := range acc {
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Sessions != out[j].Sessions {
			return out[i].Sessions > out[j].Sessions
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}

// DisplayPaths returns, per project key, the raw path most used by sessions
// (ties prefer the shorter one), which is friendlier than a resolved symlink target.
func (r *ProjectResolver) DisplayPaths() map[string]string {
	out := make(map[string]string, len(r.rawCount))
	for key, counts := range r.rawCount {
		best, bestN := "", -1
		for p, n := range counts {
			if n > bestN || (n == bestN && len(p) < len(best)) || (n == bestN && len(p) == len(best) && p < best) {
				best, bestN = p, n
			}
		}
		out[key] = best
	}
	return out
}

// ProjectFacet describes one selectable project with usage in the current view.
type ProjectFacet struct {
	Key         string  `json:"key"`
	Label       string  `json:"label"`
	Path        string  `json:"path,omitempty"`
	Aliased     bool    `json:"aliased,omitempty"`
	Sessions    int     `json:"sessions"`
	TotalTokens int64   `json:"total_tokens"`
	CostUSD     float64 `json:"cost_usd"`
}

// collectProjectFacets summarizes sessions per project, sorted by cost then tokens.
func collectProjectFacets(sessions []Session, paths map[string]string) []ProjectFacet {
	acc := make(map[string]*ProjectFacet)
	for _, s := range sessions {
		keys := s.Projects
		if len(keys) == 0 {
			keys = []string{ProjectNone}
		}
		for _, k := range keys {
			f, ok := acc[k]
			if !ok {
				f = &ProjectFacet{Key: k}
				acc[k] = f
			}
			f.Sessions++
			f.TotalTokens += s.TotalTokens
			f.CostUSD += s.EstimatedCostUSD
		}
	}
	out := make([]ProjectFacet, 0, len(acc))
	baseCount := make(map[string]int)
	for k, f := range acc {
		switch {
		case k == ProjectNone:
		case strings.HasPrefix(k, "/"):
			f.Label = filepath.Base(k)
			f.Path = k
			if p := paths[k]; p != "" {
				f.Path = p
				f.Label = filepath.Base(p)
			}
			baseCount[f.Label]++
		default:
			f.Label = k
			f.Aliased = true
			f.Path = paths[k]
		}
		out = append(out, *f)
	}
	// Disambiguate equal folder names with their parent directory.
	for i := range out {
		if out[i].Aliased || out[i].Key == ProjectNone || baseCount[out[i].Label] < 2 {
			continue
		}
		out[i].Label = filepath.Base(filepath.Dir(out[i].Path)) + "/" + out[i].Label
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Key == ProjectNone || out[j].Key == ProjectNone {
			return out[j].Key == ProjectNone && out[i].Key != ProjectNone
		}
		if out[i].CostUSD != out[j].CostUSD {
			return out[i].CostUSD > out[j].CostUSD
		}
		if out[i].TotalTokens != out[j].TotalTokens {
			return out[i].TotalTokens > out[j].TotalTokens
		}
		return out[i].Label < out[j].Label
	})
	return out
}
