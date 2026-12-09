package dash

import (
	"context"
	"errors"
	"io"

	tea "charm.land/bubbletea/v2"
)

// Options are where Run draws and reads, and what it knows about the
// terminal beforehand.
type Options struct {
	In  io.Reader // the terminal's keys; os.Stdin in production
	Out io.Writer // the terminal; os.Stdout in production
	// Environ is the environment the terminal's capabilities are read from
	// (TERM, COLORTERM).
	Environ []string
	// Width and Height are the size of an output that is not a terminal,
	// 80x24 when zero. A terminal reports its own size.
	Width, Height int
	// Frame, when not nil, gets every frame as it is drawn, without
	// control sequences: what the terminal shows. Tests read it.
	Frame func(string)
}

// Program is a running dashboard, to which the caller sends what it reads
// again.
type Program struct{ p *tea.Program }

// Send delivers a Snapshot or a RowUpdate to the dashboard. It does not
// block once the dashboard has closed.
func (p Program) Send(msg any) { p.p.Send(msg) }

// Run shows m until the user leaves or chooses a session to resume, and
// returns how it closed. start, when not nil, gets the running program
// before the first key is read, to send it what the caller reads again.
// An interrupt signal is Interrupted. An action that runs when the user
// leaves ends before Run returns. Cancelling ctx stops the dashboard with
// ctx's error.
func Run(ctx context.Context, opts Options, m Model, start func(Program)) (Result, error) {
	popts := []tea.ProgramOption{
		tea.WithContext(ctx),
		tea.WithInput(opts.In),
		tea.WithOutput(opts.Out),
		tea.WithEnvironment(opts.Environ),
	}
	w, h := opts.Width, opts.Height
	if w <= 0 || h <= 0 {
		w, h = defaultWidth, defaultHeight
	}
	popts = append(popts, tea.WithWindowSize(w, h))
	m.resize(w, h)
	m.frame = opts.Frame
	p := tea.NewProgram(m, popts...)
	if start != nil {
		start(Program{p})
	}
	final, err := p.Run()
	switch {
	case errors.Is(err, tea.ErrInterrupted):
		return Result{Outcome: Interrupted}, nil
	case err != nil:
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		return Result{}, err
	}
	return final.(Model).Result(), nil
}
