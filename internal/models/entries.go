package models

import (
	"io/fs"
	"path"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

var forcedVersions = map[string]bool{
	"main":   true,
	"master": true,
}

var roleNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// IsValidRoleName reports whether name is safe to use as a single path component under the roles dir.
func IsValidRoleName(name string) bool {
	return roleNamePattern.MatchString(name)
}

// GalaxyInstallInfo is meta/.galaxy_install_info struct
type GalaxyInstallInfo struct {
	InstallDate   string `yaml:"install_date"`
	InstallCommit string `yaml:"install_commit,omitempty"` // commit hash, agru's own field to help with versions like main, master
	Version       string `yaml:"version"`
}

// Entry is requirements.yml's entry structure
type Entry struct {
	name             string  `yaml:"-"`
	Src              string  `yaml:"src,omitempty"`
	Version          string  `yaml:"version,omitempty"`
	Name             string  `yaml:"name,omitempty"`
	Include          string  `yaml:"include,omitempty"`
	ActivationPrefix *string `yaml:"activation_prefix,omitempty"`
	unsupported      string  `yaml:"-"` // reason, empty = supported
}

// Unsupported returns the reason this entry is unsupported, empty when supported.
func (e *Entry) Unsupported() string { return e.unsupported }

// SetUnsupported marks this entry as unsupported with the given reason.
func (e *Entry) SetUnsupported(reason string) { e.unsupported = reason }

// GetName returns the entry name from requirements.yml if set, else one generated from the entry's src.
func (e *Entry) GetName() string {
	if e.name != "" {
		return e.name
	}

	if e.Name != "" {
		e.name = e.Name
		return e.name
	}

	e.name = strings.TrimSuffix(path.Base(e.Src), ".git")
	return e.name
}

// GetPath returns path to the entry in filesystem
func (e *Entry) GetPath(rolesPath string) string {
	return path.Join(rolesPath, e.GetName())
}

// GetInstallInfoPath returns path to .galaxy_install_info for that entry
func (e *Entry) GetInstallInfoPath(rolesPath string) string {
	return path.Join(e.GetPath(rolesPath), "meta", ".galaxy_install_info")
}

// installInfoRelPath returns the relative path to .galaxy_install_info within the roles FS
func (e *Entry) installInfoRelPath() string {
	return path.Join(e.GetName(), "meta", ".galaxy_install_info")
}

// GetInstallInfo parses .galaxy_install_info under fsys, treating a missing file as a zero-value success.
func (e *Entry) GetInstallInfo(fsys fs.FS) (GalaxyInstallInfo, error) {
	relPath := e.installInfoRelPath()
	fileb, err := fs.ReadFile(fsys, relPath)
	if err != nil {
		return GalaxyInstallInfo{}, nil //nolint:nilerr // missing file is not an error
	}

	var info GalaxyInstallInfo
	if err := yaml.Unmarshal(fileb, &info); err != nil {
		return GalaxyInstallInfo{}, err
	}
	return info, nil
}

// GenerateInstallInfo generates fresh install info from current state of the entry struct
func (e *Entry) GenerateInstallInfo(commitSHA string) ([]byte, error) {
	info := GalaxyInstallInfo{
		InstallDate:   time.Now().UTC().Format("Mon 02 Jan 2006 03:04:05 PM "), // the trailing space is done by ansible-galaxy
		InstallCommit: commitSHA,
		Version:       e.Version,
	}
	return yaml.Marshal(info)
}

// IsInstalled checks if that entry with that specific version is installed, fsys rooted at the roles directory.
func (e *Entry) IsInstalled(fsys fs.FS) bool {
	if e.Version == "" {
		return false
	}
	_, err := fs.Stat(fsys, e.GetName())
	if err != nil {
		return false
	}

	info, _ := e.GetInstallInfo(fsys) //nolint:errcheck // parse failure → empty version → treat as not installed
	if e.Version != info.Version {
		return false
	}

	if forcedVersions[e.Version] {
		return false
	}
	return true
}
