package version

import (
	"runtime/debug"
	"testing"
)

func TestResolve(t *testing.T) {
	t.Parallel()

	const fullRevision = "0123456789abcdef0123456789abcdef01234567"

	infoWith := func(version, revision, time string) *debug.BuildInfo {
		info := &debug.BuildInfo{Main: debug.Module{Version: version}}
		if version != "" && version != "(devel)" {
			info.Main.Sum = "h1:test"
		}
		if revision != "" {
			info.Settings = append(info.Settings, debug.BuildSetting{Key: "vcs.revision", Value: revision})
		}
		if time != "" {
			info.Settings = append(info.Settings, debug.BuildSetting{Key: "vcs.time", Value: time})
		}
		if revision != "" || time != "" {
			info.Settings = append(info.Settings,
				debug.BuildSetting{Key: "vcs", Value: "git"},
				debug.BuildSetting{Key: "vcs.modified", Value: "false"},
			)
		}
		return info
	}

	localInfo := func(version, revision, time string) *debug.BuildInfo {
		info := infoWith("", revision, time)
		info.Main.Version = version
		info.Main.Sum = ""
		return info
	}

	defaults := metadata{
		version:   defaultVersion,
		commit:    defaultCommit,
		buildDate: defaultBuildDate,
	}

	tests := []struct {
		name string
		link metadata
		info *debug.BuildInfo
		want metadata
	}{
		{
			name: "link-time values win over build info",
			link: metadata{
				version:   "1.2.3",
				commit:    "abc123",
				buildDate: "2026-01-02T03:04:05Z",
			},
			info: infoWith("v9.9.9", fullRevision, "2026-12-14T10:00:00Z"),
			want: metadata{
				version:   "1.2.3",
				commit:    "abc123",
				buildDate: "2026-01-02T03:04:05Z",
			},
		},
		{
			name: "explicit link-time defaults are preserved",
			link: defaults,
			info: infoWith("v9.9.9", fullRevision, "2026-12-14T10:00:00Z"),
			want: defaults,
		},
		{
			name: "partial link-time override keeps fallbacks",
			link: metadata{commit: "customcommit"},
			info: infoWith("v2.0.0", fullRevision, "2026-12-14T10:00:00Z"),
			want: metadata{
				version:   "2.0.0",
				commit:    "customcommit",
				buildDate: "2026-12-14T10:00:00Z",
			},
		},
		{
			name: "no build info uses development defaults",
			link: metadata{},
			info: nil,
			want: defaults,
		},
		{
			name: "empty build info uses development defaults",
			link: metadata{},
			info: &debug.BuildInfo{},
			want: defaults,
		},
		{
			name: "version from build info strips leading v",
			link: metadata{},
			info: infoWith("v0.1.0", "", ""),
			want: metadata{version: "0.1.0", commit: defaultCommit, buildDate: defaultBuildDate},
		},
		{
			name: "version without leading v is unchanged",
			link: metadata{},
			info: infoWith("0.1.0", "", ""),
			want: metadata{version: "0.1.0", commit: defaultCommit, buildDate: defaultBuildDate},
		},
		{
			name: "devel version is ignored",
			link: metadata{},
			info: infoWith("(devel)", "", ""),
			want: defaults,
		},
		{
			name: "empty build info version is ignored",
			link: metadata{},
			info: infoWith("", "", ""),
			want: defaults,
		},
		{
			name: "bare v version is ignored",
			link: metadata{},
			info: infoWith("v", "", ""),
			want: defaults,
		},
		{
			name: "pseudo-version keeps suffix",
			link: metadata{},
			info: infoWith("v0.0.0-20261214000000-abcdef123456", "", ""),
			want: metadata{
				version:   "0.0.0-20261214000000-abcdef123456",
				commit:    defaultCommit,
				buildDate: defaultBuildDate,
			},
		},
		{
			name: "full vcs metadata is derived",
			link: metadata{},
			info: infoWith("v1.2.3", fullRevision, "2026-12-14T10:00:00Z"),
			want: metadata{
				version:   "1.2.3",
				commit:    "0123456789ab",
				buildDate: "2026-12-14T10:00:00Z",
			},
		},
		{
			name: "devel version with vcs metadata keeps defaults for version only",
			link: metadata{},
			info: infoWith("(devel)", fullRevision, "2026-12-14T10:00:00Z"),
			want: metadata{
				version:   defaultVersion,
				commit:    "0123456789ab",
				buildDate: "2026-12-14T10:00:00Z",
			},
		},
		{
			name: "local vcs build ignores synthesized pseudo-version",
			link: metadata{},
			info: localInfo("v0.0.0-20261214213357-48dff6253dac+dirty", fullRevision, "2026-12-14T10:00:00Z"),
			want: metadata{
				version:   defaultVersion,
				commit:    "0123456789ab",
				buildDate: "2026-12-14T10:00:00Z",
			},
		},
		{
			name: "local vcs build at a tag keeps development version",
			link: metadata{},
			info: localInfo("v0.1.0", fullRevision, "2026-12-14T10:00:00Z"),
			want: metadata{
				version:   defaultVersion,
				commit:    "0123456789ab",
				buildDate: "2026-12-14T10:00:00Z",
			},
		},
		{
			name: "module version without vcs metadata is derived",
			link: metadata{},
			info: &debug.BuildInfo{Main: debug.Module{Version: "v1.2.3", Sum: "h1:test"}},
			want: metadata{
				version:   "1.2.3",
				commit:    defaultCommit,
				buildDate: defaultBuildDate,
			},
		},
		{
			name: "version without module sum and without vcs metadata is derived",
			link: metadata{},
			info: &debug.BuildInfo{Main: debug.Module{Version: "v1.2.3"}},
			want: metadata{
				version:   "1.2.3",
				commit:    defaultCommit,
				buildDate: defaultBuildDate,
			},
		},
		{
			name: "local vcs build with link-time version keeps link-time version",
			link: metadata{version: "9.9.9"},
			info: localInfo("v0.1.0", fullRevision, "2026-12-14T10:00:00Z"),
			want: metadata{
				version:   "9.9.9",
				commit:    "0123456789ab",
				buildDate: "2026-12-14T10:00:00Z",
			},
		},
		{
			name: "short revision is kept",
			link: metadata{},
			info: infoWith("", "abc123", ""),
			want: metadata{version: defaultVersion, commit: "abc123", buildDate: defaultBuildDate},
		},
		{
			name: "twelve-character revision is kept",
			link: metadata{},
			info: infoWith("", "0123456789ab", ""),
			want: metadata{version: defaultVersion, commit: "0123456789ab", buildDate: defaultBuildDate},
		},
		{
			name: "missing vcs revision defaults",
			link: metadata{},
			info: infoWith("", "", "2026-12-14T10:00:00Z"),
			want: metadata{
				version:   defaultVersion,
				commit:    defaultCommit,
				buildDate: "2026-12-14T10:00:00Z",
			},
		},
		{
			name: "missing vcs time defaults",
			link: metadata{},
			info: infoWith("", fullRevision, ""),
			want: metadata{
				version:   defaultVersion,
				commit:    "0123456789ab",
				buildDate: defaultBuildDate,
			},
		},
		{
			name: "empty vcs time defaults",
			link: metadata{},
			info: infoWith("", fullRevision, "   "),
			want: metadata{
				version:   defaultVersion,
				commit:    "0123456789ab",
				buildDate: defaultBuildDate,
			},
		},
		{
			name: "unrelated vcs settings are ignored",
			link: metadata{},
			info: &debug.BuildInfo{
				Main: debug.Module{Version: "v0.2.0", Sum: "h1:test"},
				Settings: []debug.BuildSetting{
					{Key: "vcs.modified", Value: "true"},
					{Key: "vcs", Value: "git"},
				},
			},
			want: metadata{
				version:   "0.2.0",
				commit:    defaultCommit,
				buildDate: defaultBuildDate,
			},
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := resolve(tc.link, tc.info); got != tc.want {
				t.Errorf("resolve() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
