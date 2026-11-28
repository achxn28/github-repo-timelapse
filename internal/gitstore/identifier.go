package gitstore

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

var (
	ownerPattern      = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,37}[A-Za-z0-9])?$`)
	repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
)

// Identifier identifies a repository on github.com.
type Identifier struct {
	owner string
	name  string
}

// ParseIdentifier accepts an HTTPS GitHub repository URL or an owner/repository
// identifier. GitHub treats both path components as case-insensitive.
func ParseIdentifier(input string) (Identifier, error) {
	invalid := errors.New("expected a GitHub repository as owner/repository or https://github.com/owner/repository")
	input = strings.TrimSpace(input)
	if strings.ContainsAny(input, "?#%\\") {
		return Identifier{}, invalid
	}

	path := input
	if strings.Contains(input, "://") {
		u, err := url.Parse(input)
		if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") || u.User != nil {
			return Identifier{}, invalid
		}
		path = strings.TrimPrefix(u.Path, "/")
		if strings.HasSuffix(strings.ToLower(path), ".git") {
			path = path[:len(path)-len(".git")]
		}
	}

	owner, name, found := strings.Cut(path, "/")
	if !found || !ownerPattern.MatchString(owner) || !repositoryPattern.MatchString(name) || name == "." || name == ".." {
		return Identifier{}, invalid
	}
	return Identifier{owner: strings.ToLower(owner), name: strings.ToLower(name)}, nil
}

func (id Identifier) String() string {
	return id.owner + "/" + id.name
}

func (id Identifier) cloneURL() string {
	return "https://github.com/" + id.String() + ".git"
}
