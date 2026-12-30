package installer

import "testing"

func TestNormalizeRepoURL(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "https",
			raw:  "https://github.com/grafana/grafana-ansible-collection",
			want: "github.com/grafana/grafana-ansible-collection",
		},
		{
			name: "git plus with .git and trailing slash",
			raw:  "git+https://github.com/grafana/grafana-ansible-collection.git/",
			want: "github.com/grafana/grafana-ansible-collection",
		},
		{
			name: "scp",
			raw:  "git@github.com:grafana/grafana-ansible-collection.git",
			want: "github.com/grafana/grafana-ansible-collection",
		},
		{
			name: "ssh",
			raw:  "ssh://git@github.com/grafana/grafana-ansible-collection.git",
			want: "github.com/grafana/grafana-ansible-collection",
		},
		{
			name: "git protocol lowercase host",
			raw:  "git://GitHub.com/grafana/grafana-ansible-collection",
			want: "github.com/grafana/grafana-ansible-collection",
		},
		{
			name: "file",
			raw:  "git+file:///tmp/repo.git/",
			want: "file:tmp/repo",
		},
		{
			name: "different repo",
			raw:  "https://github.com/grafana/other",
			want: "github.com/grafana/other",
		},
		{
			name: "empty",
			raw:  "",
			want: "",
		},
		{
			name: "garbage",
			raw:  "not a url",
			want: "",
		},
	}

	inst := &Installer{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := inst.normalizeRepoURL(tt.raw); got != tt.want {
				t.Errorf("normalizeRepoURL(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}
