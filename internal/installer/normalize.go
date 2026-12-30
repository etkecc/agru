package installer

import (
	"net/url"
	"strings"
)

// normalizeRepoURL reduces common git URL forms to a comparable host/path key.
func (i *Installer) normalizeRepoURL(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "git+")
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		return i.normalizeSCPRepoURL(raw)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	repoPath := i.cleanRepoPath(parsed.Path)
	if repoPath == "" {
		return ""
	}
	if parsed.Scheme == "file" || parsed.Host == "" {
		if parsed.Scheme != "file" {
			return ""
		}
		return "file:" + repoPath
	}
	return strings.ToLower(parsed.Host) + "/" + repoPath
}

// normalizeSCPRepoURL handles git@host:owner/repo style URLs.
func (i *Installer) normalizeSCPRepoURL(raw string) string {
	_, rest, ok := strings.Cut(raw, "@")
	if !ok {
		return ""
	}
	host, repoPath, ok := strings.Cut(rest, ":")
	if !ok || host == "" || strings.Contains(host, "/") {
		return ""
	}
	repoPath = i.cleanRepoPath(repoPath)
	if repoPath == "" {
		return ""
	}
	return strings.ToLower(host) + "/" + repoPath
}

// cleanRepoPath trims slashes and the optional .git suffix from a repo path.
func (i *Installer) cleanRepoPath(raw string) string {
	repoPath := strings.Trim(raw, "/")
	repoPath = strings.TrimSuffix(repoPath, ".git")
	return strings.TrimSuffix(repoPath, "/")
}
