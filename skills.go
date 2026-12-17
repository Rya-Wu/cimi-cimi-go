package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Skills are filesystem instruction packs (SKILL.md), matching cmh's
// dsh-skill-filesystem roots: project .dsh/.agents, then user ~/.cmh and
// ~/.agents. A higher-precedence root shadows the same skill id.

const skillBodyLimit = 64 * 1024

type Skill struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Body        string `json:"body"`
	Source      string `json:"source"`
	Path        string `json:"path"`
}

// skillRoot is one scanned directory and its settings-page source label.
type skillRoot struct {
	Dir, Source string
}

// agentsHomeOverride is the agents home while dataDirOverride is set.
var agentsHomeOverride string

// agentsHome resolves $DSH_AGENTS_HOME or ~/.agents, like cmh's skill-filesystem.
func agentsHome() string {
	if dataDirOverride != "" {
		return agentsHomeOverride
	}
	if v := strings.TrimSpace(os.Getenv("DSH_AGENTS_HOME")); v != "" {
		return normalizeWS(expandHome(v))
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".agents")
}

// skillRoots lists cmh discovery roots, low precedence first so later entries
// overwrite in discoverSkills. Order matches rank 500→100: user-agents,
// user-dsh, project-agents, project-dsh.
func skillRoots(cmhHome, agentsHome, workspace string) []skillRoot {
	var out []skillRoot
	if agentsHome != "" {
		out = append(out, skillRoot{filepath.Join(agentsHome, "skills"), "用户 · agents"})
	}
	if cmhHome != "" {
		out = append(out, skillRoot{filepath.Join(cmhHome, "skills"), "用户"})
	}
	if workspace != "" {
		out = append(out, skillRoot{filepath.Join(workspace, ".agents", "skills"), "工作区 · agents"})
		out = append(out, skillRoot{filepath.Join(workspace, ".dsh", "skills"), "工作区 · dsh"})
	}
	return out
}

// discoverSkills lists skills from cmh roots; higher-precedence roots win on
// the same id. Missing roots degrade to empty. Under the user cmh skills
// directory, a ".system" child is skipped like cmh.
func discoverSkills(cmhHome, agentsHome, workspace string) []Skill {
	out := map[string]Skill{}
	var order []string // source labels from high precedence to low for display
	seenSrc := map[string]bool{}
	roots := skillRoots(cmhHome, agentsHome, workspace)
	for _, root := range roots {
		if root.Dir == "" {
			continue
		}
		entries, err := os.ReadDir(root.Dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if name == ".system" && root.Source == "用户" {
				continue
			}
			var s Skill
			var err error
			switch {
			case e.IsDir():
				s, err = parseSkillMD(filepath.Join(root.Dir, name), root.Source)
			case strings.HasSuffix(strings.ToLower(name), ".md"):
				s, err = parseSkillFile(filepath.Join(root.Dir, name), root.Source)
			default:
				continue
			}
			if err != nil {
				continue
			}
			out[s.ID] = s
			if !seenSrc[root.Source] {
				seenSrc[root.Source] = true
			}
		}
	}
	// Display: project roots first, then user, each alphabetical by id.
	for i := len(roots) - 1; i >= 0; i-- {
		src := roots[i].Source
		if !seenSrc[src] {
			continue
		}
		order = append(order, src)
		delete(seenSrc, src)
	}
	var skills []Skill
	for _, src := range order {
		var ids []string
		for id, s := range out {
			if s.Source == src {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			skills = append(skills, out[id])
		}
	}
	return skills
}

// parseSkillMD reads one directory bundle <dir>/SKILL.md.
func parseSkillMD(dir, source string) (Skill, error) {
	return parseSkillFile(filepath.Join(dir, "SKILL.md"), source)
}

// parseSkillFile reads a SKILL.md or flat <name>.md: optional --- frontmatter
// with name/description, then the body. name falls back to the file/dir name.
func parseSkillFile(p, source string) (Skill, error) {
	b, err := os.ReadFile(p) //nolint:gosec
	if err != nil {
		return Skill{}, err
	}
	text := string(b)
	if len(text) > skillBodyLimit {
		text = text[:skillBodyLimit] + "\n…[技能正文已截断]"
	}
	name, desc := "", ""
	body := strings.TrimSpace(text)
	if strings.HasPrefix(text, "---") {
		if end := strings.Index(text[3:], "\n---"); end >= 0 {
			fm := text[3 : 3+end]
			body = strings.TrimSpace(text[3+end+4:])
			for _, line := range strings.Split(fm, "\n") {
				k, v, ok := strings.Cut(line, ":")
				if !ok {
					continue
				}
				switch strings.TrimSpace(k) {
				case "name":
					name = strings.TrimSpace(v)
				case "description":
					desc = strings.TrimSpace(v)
				}
			}
		}
	}
	if name == "" {
		base := filepath.Base(p)
		if strings.EqualFold(base, "SKILL.md") {
			name = filepath.Base(filepath.Dir(p))
		} else {
			name = strings.TrimSuffix(base, filepath.Ext(base))
		}
	}
	return Skill{
		ID:          name,
		Name:        name,
		Description: desc,
		Body:        body,
		Source:      source,
		Path:        p,
	}, nil
}
