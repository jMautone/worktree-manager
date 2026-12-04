package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jMautone/worktree-manager/internal/agent"
	"github.com/jMautone/worktree-manager/internal/config"
	"github.com/jMautone/worktree-manager/internal/launch"
	"github.com/jMautone/worktree-manager/internal/profile"
	"github.com/jMautone/worktree-manager/internal/session"
	"github.com/jMautone/worktree-manager/internal/worktree"
)

// profileSet is what decides the profile of a session without the
// configuration layer: the profiles, default_profile and the agent the
// environment sets, which replaces a profile's.
type profileSet struct {
	ps       map[string]profile.Profile
	def      string
	envAgent string
}

func (a *app) profilesOf(cfg *config.Config) profileSet {
	return profileSet{ps: profile.FromConfig(cfg), def: configString(cfg, "default_profile"), envAgent: a.env.Getenv(config.EnvVar("agent"))}
}

// effective is rec as a document shows it: its agent, the recorded one or
// its profile's, and its profile. Nothing is written with it.
func (s profileSet) effective(rec session.State) session.State {
	p, _ := profile.OfSession(s.ps, rec.Profile, s.def, "")
	rec = rec.Clone()
	rec.Agent = profile.SessionAgent(rec.Agent, p, s.envAgent)
	rec.Profile = profile.Name(p)
	return rec
}

// selectProfile is the profile --profile names, with its usage error.
func (a *app) selectProfile(cfg *config.Config, name string) (*profile.Profile, error) {
	p, err := profile.Select(profile.FromConfig(cfg), name)
	if ue, ok := err.(*profile.UsageError); ok {
		return nil, &Error{Code: ExitUsage, Msg: ue.Msg, Hints: []string{ue.Hint}}
	}
	return &p, nil
}

// withProfile is cfg with the layer of p; cfg itself for none.
func withProfile(cfg *config.Config, p *profile.Profile) (*config.Config, error) {
	if p == nil {
		return cfg, nil
	}
	out, _, err := cfg.WithProfile(p.Name)
	return out, err
}

// sessionProfile is the profile of the session of w, a worktree of the
// repository git runs in at gitDir, and cfg with its layer: the record's
// profile, or default_profile's. The record is read best effort: one that
// cannot be read follows default_profile. Without profiles, nothing is read.
// A cfg that already has a profile's layer is returned as is.
func (a *app) sessionProfile(ctx context.Context, cfg *config.Config, w worktree.Worktree, gitDir string) (*config.Config, *profile.Profile, error) {
	if cfg.Profile != "" {
		p := profile.FromConfig(cfg)[cfg.Profile]
		return cfg, &p, nil
	}
	set := a.profilesOf(cfg)
	if len(set.ps) == 0 || w.Bare {
		return cfg, nil, nil
	}
	recorded := ""
	if st, err := a.stateStore(ctx, gitDir); err == nil {
		ws := []worktree.Worktree{w}
		if a.assignIDs(st, ws) == nil {
			if rec, err := loadState(st, ws[0]); err == nil {
				recorded = rec.Profile
			}
		}
	}
	return a.applySessionProfile(cfg, set, recorded, w.Name)
}

// applySessionProfile is sessionProfile once the record's profile is
// known.
func (a *app) applySessionProfile(cfg *config.Config, set profileSet, recorded, name string) (*config.Config, *profile.Profile, error) {
	p, warning := profile.OfSession(set.ps, recorded, set.def, name)
	if warning != "" {
		a.warn(warning)
	}
	out, err := withProfile(cfg, p)
	return out, p, err
}

// profileAgent is the agent of p that runs, "" for none: WT_AGENT replaces
// it, as in the profile's layer. A name that is not defined fails with
// exit 1, naming the profile's field.
func (a *app) profileAgent(cfg *config.Config, p *profile.Profile) (string, error) {
	name := profile.SessionAgent("", p, a.env.Getenv(config.EnvVar("agent")))
	if name == "" || p == nil || name != p.Agent {
		return name, nil
	}
	agents := agent.FromConfig(cfg)
	if _, ok := agents[name]; ok {
		return name, nil
	}
	return "", &Error{
		Code:  ExitError,
		Msg:   fmt.Sprintf("invalid value for %q in %s: no agent named %q", p.Field("agent"), p.Origin, name),
		Hints: []string{"defined agents: " + strings.Join(cfg.Entries(agent.Table), ", ")},
	}
}

// profileLaunchError is the error of a launcher a profile names that
// cannot open the session: exit 1, naming the profile's field.
func profileLaunchError(field, origin string, ue *launch.UsageError) error {
	return &Error{
		Code:  ExitError,
		Msg:   fmt.Sprintf("invalid value for %q in %s: %s", field, origin, ue.Msg),
		Hints: []string{ue.Hint, "to open nothing of the profile, add --no-launch"},
	}
}

// completeProfiles offers the defined profiles for --profile.
func (a *app) completeProfiles(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	cfg, err := a.loadConfigQuiet("")
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var names []string
	for _, n := range cfg.Entries(profile.Table) {
		if strings.HasPrefix(n, toComplete) {
			names = append(names, n)
		}
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}
