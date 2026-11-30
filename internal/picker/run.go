package picker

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
}

// Run shows m until the user chooses a row or cancels, and returns the
// index of the chosen row, in the order given to New, with ok true; or ok
// false when the user cancelled with Esc or Ctrl-C, or an interrupt
// signal arrived. Every RowUpdate received on updates is applied as it
// arrives; updates may be nil, and Run does not wait for it to be closed.
// Cancelling ctx stops the picker with ctx's error.
func Run(ctx context.Context, opts Options, m Model, updates <-chan RowUpdate) (index int, ok bool, err error) {
	popts := []tea.ProgramOption{
		tea.WithContext(ctx),
		tea.WithInput(opts.In),
		tea.WithOutput(opts.Out),
		tea.WithEnvironment(opts.Environ),
	}
	// A terminal reports its own size, which replaces this one; an output
	// that is not a terminal draws nothing without one.
	w, h := opts.Width, opts.Height
	if w <= 0 || h <= 0 {
		w, h = defaultWidth, defaultHeight
	}
	popts = append(popts, tea.WithWindowSize(w, h))
	m.resize(w, h)
	p := tea.NewProgram(m, popts...)

	stop := make(chan struct{})
	defer close(stop)
	if updates != nil {
		go func() {
			for {
				select {
				case <-stop:
					return
				case u, more := <-updates:
					if !more {
						return
					}
					p.Send(u)
				}
			}
		}()
	}

	final, err := p.Run()
	switch {
	case errors.Is(err, tea.ErrInterrupted):
		return -1, false, nil
	case err != nil:
		if ctx.Err() != nil {
			return -1, false, ctx.Err()
		}
		return -1, false, err
	}
	index, ok = final.(Model).Chosen()
	return index, ok, nil
}
