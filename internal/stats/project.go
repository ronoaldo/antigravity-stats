package stats

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ProjectNone is the Filter.Projects value selecting sessions without a workspace.
const ProjectNone = "none"

// ProjectResolver maps raw workspace paths to stable project keys. Symlinked
// paths collapse into the same key, and optional aliases merge renamed or
// moved folders under a single user-chosen project name.
type ProjectResolver struct {
	aliases  map[string]string // resolved path -> alias name
	resolved map[string]string // raw path -> resolved path (cache)
	rawCount map[string]map[string]int
}

// NewProjectResolver builds a resolver from an optional aliases file:
// a JSON object mapping a project name to the list of folders it comprises.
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
	for name, paths := range cfg {
		name = strings.TrimSpace(name)
		if name == "" || strings.EqualFold(name, ProjectNone) || strings.HasPrefix(name, "/") {
			continue
		}
		for _, p := range paths {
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
		key := r.resolve(w)
		if name, ok := r.aliases[key]; ok {
			key = name
		}
		if r.rawCount[key] == nil {
			r.rawCount[key] = make(map[string]int)
		}
		r.rawCount[key][filepath.Clean(w)]++
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
	}
	return keys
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
