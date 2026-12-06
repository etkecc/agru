//go:build e2e

package e2e

import "testing"

// Pins and sources below are copied from the consumers' own requirements.yml files.
const (
	etkeccCleanupPin = "v1.0.0-1" // far behind upstream v2.0.0-2, so -u has something to move
	etkeccCleanupSrc = "git+https://github.com/mother-of-all-self-hosting/ansible-role-cleanup.git"
	etkeccHelpSHA    = "717de2c7fb03f8124abc2beeb34980305f723f33"
	mashActualPin    = "v26.10.0-0" // staged lag: mash keeps pins current, so the bump axis pins this one behind
	mashActualSrc    = "git+https://progressiv.radicle.garden/z2chD7Kt74JwEMafxTooxN7MaeYtK.git"
	mashRuntimeSHA   = "9b4b088c62b528b73a9a7c93d3109b091dd42ec6"
	mdadAuxPin       = "v1.0.0-8" // staged lag: mdad keeps all pins current, so the bump axis pins this one behind
	mdadAuxSrc       = "git+https://github.com/mother-of-all-self-hosting/ansible-role-aux.git"
	mdadDockerPin    = "8.0.1"
	mdadPreserverSHA = "dd6e15246b7a9a2d921e0b3f9cd8a4a917a1bb2f"
)

// installRolesAgru is the agru call both consumers' bin/install-roles.py builds for a missing-roles temp file.
const installRolesAgru = `command = ["agru", "-r", requirements_path, "-p", roles_path, "-no-tui"]`

// mdadInstall is what mdad's bin/install-roles.py hands agru; its temp file stands in as requirements.yml here.
var mdadInstall = []string{"-r", "{{dir}}/requirements.yml", "-p", "roles/galaxy/", "-no-tui"}

// etkecc pulls its own roles through the justfile and runs agru unattended from a schedule.
var etkeccPull = &caller{
	repo:   "etkecc/ansible",
	recipe: "justfile: pull-roles",
	source: "https://github.com/etkecc/ansible/blob/6d1c982aae7bee69aa9f074fa4b15c445c8161c2/justfile#L82-L89",
	argv:   []string{"-p", "roles/galaxy/"},
	drift: []check{{
		url:  "https://raw.githubusercontent.com/etkecc/ansible/HEAD/justfile",
		want: []string{"agru -p roles/galaxy/ ${AGRU_CLEANUP:-}", "@agru -p roles/galaxy/ {{ flags }}"},
	}},
}

// etkecc's hourly workflow is the only unattended agru caller; its installs land in the tracked roles dir.
var etkeccCI = &caller{
	repo:   "etkecc/ansible",
	recipe: "workflow: update.yml, step Update components",
	source: "https://github.com/etkecc/ansible/blob/6d1c982aae7bee69aa9f074fa4b15c445c8161c2/.github/workflows/update.yml#L65-L74",
	argv:   []string{"-u", "-p", "roles/galaxy/"},
	drift: []check{{
		url:  "https://raw.githubusercontent.com/etkecc/ansible/HEAD/.github/workflows/update.yml",
		want: []string{"agru -u -p roles/galaxy/"},
	}},
}

// mash's roles recipe delegates to bin/install-roles.py, which hands agru a temp file and the deprecated -no-tui.
var mashRoles = &caller{
	repo:   "mash-playbook",
	recipe: "justfile: roles -> bin/install-roles.py",
	source: "https://github.com/mother-of-all-self-hosting/mash-playbook/blob/9786f5c1b07fc019260d8566b2bd1544a443ad54/justfile#L32-L34",
	argv:   []string{"-r", "{{dir}}/requirements.yml", "-p", "roles/galaxy/", "-no-tui"},
	drift: []check{
		{
			url:  "https://raw.githubusercontent.com/mother-of-all-self-hosting/mash-playbook/HEAD/justfile",
			want: []string{"--justfile {{ quote(justfile()) }} _install-roles {{ flags }}"},
		},
		{
			url:  "https://raw.githubusercontent.com/mother-of-all-self-hosting/mash-playbook/HEAD/bin/install-roles.py",
			want: []string{installRolesAgru},
		},
	},
}

// mash's update recipe bumps every component file in place with -i=false, then installs through _install-roles.
var mashUpdate = &caller{
	repo:   "mash-playbook",
	recipe: "justfile: update",
	source: "https://github.com/mother-of-all-self-hosting/mash-playbook/blob/9786f5c1b07fc019260d8566b2bd1544a443ad54/justfile#L71-L77",
	argv: []string{
		"-r", "{{dir}}/components/actual/requirements.yml",
		"-r", "{{dir}}/components/playbook_runtime_messages/requirements.yml",
		"-p", "roles/galaxy/", "-no-tui", "-i=false",
	},
	drift: []check{
		{
			url:  "https://raw.githubusercontent.com/mother-of-all-self-hosting/mash-playbook/HEAD/justfile",
			want: []string{`set -- "$@" -r "$requirements_path"`, `agru "$@" -p roles/galaxy/ -no-tui -i=false -u`},
		},
		{
			url:  "https://raw.githubusercontent.com/mother-of-all-self-hosting/mash-playbook/HEAD/bin/install-roles.py",
			want: []string{installRolesAgru},
		},
	},
}

// mdad's roles recipe delegates to bin/install-roles.py, which passes a temp file.
var mdadRoles = &caller{
	repo:   "matrix-docker-ansible-deploy",
	recipe: "justfile: roles -> bin/install-roles.py",
	source: "https://github.com/spantaleev/matrix-docker-ansible-deploy/blob/ab50d85ee8cc8f52b6cd625b5934e8b62efaf8dd/justfile#L27-L29",
	argv:   mdadInstall,
	drift: []check{
		{
			url:  "https://raw.githubusercontent.com/spantaleev/matrix-docker-ansible-deploy/HEAD/justfile",
			want: []string{"--justfile {{ quote(justfile()) }} _install-roles {{ flags }}"},
		},
		{
			url:  "https://raw.githubusercontent.com/spantaleev/matrix-docker-ansible-deploy/HEAD/bin/install-roles.py",
			want: []string{installRolesAgru},
		},
	},
}

// mdad's update recipe bumps the default requirements.yml in place with -i=false, then installs through _install-roles.
var mdadUpdate = &caller{
	repo:   "matrix-docker-ansible-deploy",
	recipe: "justfile: update",
	source: "https://github.com/spantaleev/matrix-docker-ansible-deploy/blob/ab50d85ee8cc8f52b6cd625b5934e8b62efaf8dd/justfile#L46-L49",
	argv:   []string{"-p", "roles/galaxy/", "-no-tui", "-i=false"},
	drift: []check{
		{
			url:  "https://raw.githubusercontent.com/spantaleev/matrix-docker-ansible-deploy/HEAD/justfile",
			want: []string{"agru -p roles/galaxy/ -no-tui -i=false -u"},
		},
		{
			url:  "https://raw.githubusercontent.com/spantaleev/matrix-docker-ansible-deploy/HEAD/bin/install-roles.py",
			want: []string{installRolesAgru},
		},
	},
}

// etkeccPinned is etkecc's requirements.yml shape: list form, an include of the mdad submodule, tag and main pins.
const etkeccPinned = `---

- include: upstream/requirements.yml
- src: git+https://github.com/mother-of-all-self-hosting/ansible-role-cleanup.git
  version: v1.0.0-1
  name: cleanup
- src: git+https://github.com/mother-of-all-self-hosting/ansible-role-fail2ban.git
  version: v1.0.0-3
  name: fail2ban
- src: git+https://github.com/mother-of-all-self-hosting/ansible-role-swap.git
  version: main
  name: swap
`

// etkeccUpstream stands in for etkecc's upstream/ submodule: mdad's shapes, sha pin and .git-less src included.
const etkeccUpstream = `---

- src: git+https://github.com/devture/com.devture.ansible.role.playbook_help.git
  version: 717de2c7fb03f8124abc2beeb34980305f723f33
  name: playbook_help
- src: git+https://github.com/geerlingguy/ansible-role-docker
  version: 8.0.1
  name: docker
`

// mashPinned is the temp requirements file install-roles.py hands agru: a Radicle tag pin and a tagless sha pin.
const mashPinned = `---

- src: git+https://progressiv.radicle.garden/z2chD7Kt74JwEMafxTooxN7MaeYtK.git
  version: v26.10.0-0
  name: actual
  activation_prefix: actual_
- src: git+https://github.com/devture/com.devture.ansible.role.playbook_runtime_messages.git
  version: 9b4b088c62b528b73a9a7c93d3109b091dd42ec6
  name: playbook_runtime_messages
  activation_prefix: ""
`

// mashActual is mash's components/actual/requirements.yml: the Radicle tag pin the update axis moves.
const mashActual = `---

- src: git+https://progressiv.radicle.garden/z2chD7Kt74JwEMafxTooxN7MaeYtK.git
  version: v26.10.0-0
  name: actual
  activation_prefix: actual_
`

// mashRuntime is mash's components/playbook_runtime_messages/requirements.yml: the sha pin update must leave alone.
const mashRuntime = `---

- src: git+https://github.com/devture/com.devture.ansible.role.playbook_runtime_messages.git
  version: 9b4b088c62b528b73a9a7c93d3109b091dd42ec6
  name: playbook_runtime_messages
  activation_prefix: ""
`

// mdadPinned is mdad's requirements.yml shape: a lagging tag pin, a .git-less src, a sha pin on a tagless repo.
const mdadPinned = `---

- src: git+https://github.com/mother-of-all-self-hosting/ansible-role-aux.git
  version: v1.0.0-8
  name: auxiliary
- src: git+https://github.com/geerlingguy/ansible-role-docker
  version: 8.0.1
  name: docker
- src: git+https://github.com/devture/com.devture.ansible.role.playbook_state_preserver.git
  version: dd6e15246b7a9a2d921e0b3f9cd8a4a917a1bb2f
  name: playbook_state_preserver
`

// TestEtkeccPullRoles runs `just pull-roles`: every pin installs, include expansion included.
func TestEtkeccPullRoles(t *testing.T) {
	p := newProject(t, etkeccPull, map[string]string{
		"requirements.yml":          etkeccPinned,
		"upstream/requirements.yml": etkeccUpstream,
	})
	p.requireOK(p.run())
	p.requireInstalled("cleanup", etkeccCleanupPin)
	p.requireInstalled("fail2ban", "v1.0.0-3")
	p.requireInstalled("swap", "main")
	p.requireInstalled("playbook_help", etkeccHelpSHA)
	p.requireInstalled("docker", mdadDockerPin)
}

// TestEtkeccCIUpdate runs the hourly step: -u moves the lagging pin only, and never touches the include file.
func TestEtkeccCIUpdate(t *testing.T) {
	p := newProject(t, etkeccCI, map[string]string{
		"requirements.yml":          etkeccPinned,
		"upstream/requirements.yml": etkeccUpstream,
	})
	before := p.read("requirements.yml")
	bumped := newestTag(t, etkeccCleanupSrc)
	if bumped == etkeccCleanupPin {
		t.Fatalf("fixture is no longer behind: pin %s at an older tag of %s", etkeccCleanupPin, etkeccCleanupSrc)
	}
	p.requireOK(p.run())
	p.requireTextEqual("requirements.yml", p.read("requirements.yml"), replacePin(before, etkeccCleanupPin, bumped))
	p.requireTextEqual("upstream/requirements.yml", p.read("upstream/requirements.yml"), etkeccUpstream)
	p.requireInstalled("cleanup", bumped)
	p.requireInstalled("swap", "main")
	p.requireInstalled("playbook_help", etkeccHelpSHA)
}

// TestMashJustRoles runs `just roles`: absolute -r, the deprecated -no-tui, and a Radicle-hosted role.
func TestMashJustRoles(t *testing.T) {
	p := newProject(t, mashRoles, map[string]string{"requirements.yml": mashPinned})
	p.requireOK(p.run())
	p.requireInstalled("actual", mashActualPin)
	p.requireInstalled("playbook_runtime_messages", mashRuntimeSHA)
}

// TestMashJustUpdate runs `just update -u`: the Radicle tag pin moves, the tagless sha pin does not.
func TestMashJustUpdate(t *testing.T) {
	const actualPath = "components/actual/requirements.yml"
	const runtimePath = "components/playbook_runtime_messages/requirements.yml"
	p := newProject(t, mashUpdate, map[string]string{
		actualPath:  mashActual,
		runtimePath: mashRuntime,
	})
	before, runtimeBefore := p.read(actualPath), p.read(runtimePath)
	bumped := newestTag(t, mashActualSrc)
	if bumped == mashActualPin {
		t.Fatalf("fixture is no longer behind: pin %s at an older tag of %s", mashActualPin, mashActualSrc)
	}
	p.requireOK(p.run("-u"))
	p.requireTextEqual(actualPath, p.read(actualPath), replacePin(before, mashActualPin, bumped))
	p.requireTextEqual(runtimePath, p.read(runtimePath), runtimeBefore)
	// _install-roles then installs the missing pins; the component files stand in for its temp file.
	p.requireOK(p.runArgs(
		"-r", p.path(actualPath),
		"-r", p.path(runtimePath),
		"-p", "roles/galaxy/", "-no-tui",
	))
	p.requireInstalled("actual", bumped)
	p.requireInstalled("playbook_runtime_messages", mashRuntimeSHA)
}

// TestMdadJustRoles runs `just roles`: absolute -r plus -no-tui.
func TestMdadJustRoles(t *testing.T) {
	p := newProject(t, mdadRoles, map[string]string{"requirements.yml": mdadPinned})
	p.requireOK(p.run())
	p.requireInstalled("auxiliary", mdadAuxPin)
	p.requireInstalled("docker", mdadDockerPin)
	p.requireInstalled("playbook_state_preserver", mdadPreserverSHA)
}

// TestMdadJustUpdate runs `just update -u`: the lagging pin moves, the newest pin and the sha pin do not.
func TestMdadJustUpdate(t *testing.T) {
	p := newProject(t, mdadUpdate, map[string]string{"requirements.yml": mdadPinned})
	before := p.read("requirements.yml")
	bumped := newestTag(t, mdadAuxSrc)
	if bumped == mdadAuxPin {
		t.Fatalf("fixture is no longer behind: pin %s at an older tag of %s", mdadAuxPin, mdadAuxSrc)
	}
	p.requireOK(p.run("-u"))
	p.requireTextEqual("requirements.yml", p.read("requirements.yml"), replacePin(before, mdadAuxPin, bumped))
	// _install-roles then installs the missing pins from the bumped file.
	p.requireOK(p.runArgs(mdadInstall...))
	p.requireInstalled("auxiliary", bumped)
	p.requireInstalled("docker", mdadDockerPin)
	p.requireInstalled("playbook_state_preserver", mdadPreserverSHA)
}
