package skills

import (
	"errors"

	sdkskillscan "github.com/IAPro-Community/IAPro-SDK/skillscan"
)

// errFrontmatter marks a SKILL.md whose frontmatter cannot be read.
var errFrontmatter = errors.New("invalid frontmatter")

// errNoFrontmatter marks a SKILL.md that does not start with a frontmatter block.
var errNoFrontmatter = errors.New("missing frontmatter")

// parseFrontmatter delegates strict YAML-subset frontmatter parsing to
// IAPro-SDK/skillscan while preserving Calango's local error sentinels.
func parseFrontmatter(data []byte) (map[string]string, error) {
	fields, _, err := sdkskillscan.ParseFrontmatterStrict(data)
	if err != nil {
		if errors.Is(err, sdkskillscan.ErrNoFrontmatter) {
			return nil, errNoFrontmatter
		}
		return nil, errFrontmatter
	}
	return fields, nil
}
