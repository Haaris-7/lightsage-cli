package readers

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

const skillFile = "SKILL.md"

var frontmatter = regexp.MustCompile(`^---\r?\n([\s\S]*?)\r?\n---`)

func ReadSkill(dir string) (SkillInfo, error) {
	data, err := os.ReadFile(filepath.Join(dir, skillFile))
	if err != nil {
		return SkillInfo{}, err
	}
	meta := map[string]any{}
	if m := frontmatter.FindStringSubmatch(string(data)); m != nil {
		if yaml.Unmarshal([]byte(m[1]), &meta) != nil || meta == nil {
			meta = map[string]any{}
		}
	}
	name, ok := meta["name"].(string)
	if !ok {
		name = filepath.Base(dir)
	}
	desc, _ := meta["description"].(string)
	return SkillInfo{Path: dir, Name: name, Description: strings.TrimSpace(desc)}, nil
}

func hasSkillFile(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, skillFile))
	return err == nil && !info.IsDir()
}

// FindSkills lists the skills in dir: the folder itself when it holds SKILL.md, otherwise its subfolders that do (two levels down).
func FindSkills(dir string, depth int) ([]SkillInfo, error) {
	if hasSkillFile(dir) {
		s, err := ReadSkill(dir)
		if err != nil {
			return nil, err
		}
		return []SkillInfo{s}, nil
	}
	if depth == 0 {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	var out []SkillInfo
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || e.Name() == "node_modules" {
			continue
		}
		found, err := FindSkills(filepath.Join(dir, e.Name()), depth-1)
		if err != nil {
			return nil, err
		}
		out = append(out, found...)
	}
	return out, nil
}
