package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/iuv-ai/iuv-probe"
)

type probeFunc func(context.Context, func(probe.Event)) (*probe.Report, error)

// One loop owns the display. The SDK observer only transfers events; it never
// writes to the terminal or shares mutable state with the renderer.
func runWithProgress(ctx context.Context, run probeFunc, display *terminal) (*probe.Report, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer display.close()
	events := make(chan probe.Event)
	type outcome struct {
		report *probe.Report
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		report, err := run(ctx, func(e probe.Event) {
			switch e.Kind {
			case probe.ProbeStarted, probe.AttemptStarted, probe.CheckFinished:
				events <- e
			}
		})
		done <- outcome{report, err}
	}()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	p := &progress{}
	input := display.input
	var keys keyDecoder
	var displayErr error
	draw := func() {
		if displayErr == nil {
			if err := display.draw(p, time.Now()); err != nil {
				displayErr = fmt.Errorf("write progress: %w", err)
				cancel()
			}
		}
	}
	for {
		select {
		case e := <-events:
			p.update(e)
			if e.Kind == probe.ProbeStarted {
				draw()
			}
		case <-tick.C:
			if !p.started.IsZero() {
				draw()
			}
		case data, ok := <-input:
			if !ok {
				input = nil
				break
			}
			for _, key := range keys.decode(data) {
				if key == keyCancel {
					cancel()
				} else {
					p.navigate(key)
				}
			}
			if !p.started.IsZero() {
				draw()
			}
		case result := <-done:
			// Restore the terminal before probe prints the final report.
			return result.report, errors.Join(result.err, displayErr)
		}
	}
}

type progress struct {
	baseURL, model      string
	protocol            probe.Protocol
	started             time.Time
	total, httpAttempts int
	results             []resultRow
	catalogOrder        map[probe.Check]int
	offset, page, limit int
}

func (p *progress) update(e probe.Event) {
	switch e.Kind {
	case probe.ProbeStarted:
		p.protocol = e.Protocol
		p.catalogOrder = make(map[probe.Check]int)
		for i, check := range probe.AllChecks(e.Protocol) {
			p.catalogOrder[check] = i + 1
		}
		p.baseURL, p.model, p.total, p.started = e.BaseURL, e.Model, e.Total, e.Time
	case probe.AttemptStarted:
		p.httpAttempts++
	case probe.CheckFinished:
		p.results = append(p.results, resultRow{
			Check: e.Check, Status: e.Status, Reason: e.Reason,
			VerificationMethod: e.VerificationMethod, ValidSamples: e.ValidSamples, PlannedSamples: e.PlannedSamples, CleanupStatus: e.CleanupStatus,
		})
		// Concurrent checks can finish in any order. Match the final report's
		// catalog order within each result group as the live report fills in.
		rank := func(id probe.Check) int {
			if n := p.catalogOrder[id]; n > 0 {
				return n
			}
			return len(p.catalogOrder) + 1
		}
		slices.SortStableFunc(p.results, func(a, b resultRow) int { return cmp.Compare(rank(a.Check), rank(b.Check)) })
	}
}

func (p *progress) navigate(key progressKey) {
	switch key {
	case keyUp:
		p.offset--
	case keyDown:
		p.offset++
	case keyHome:
		p.offset = 0
	case keyEnd:
		p.offset = p.limit
	case keyPageUp:
		p.offset -= p.page
	case keyPageDown:
		p.offset += p.page
	}
	p.offset = min(p.limit, max(0, p.offset))
}

func elapsed(d time.Duration) string {
	d = max(0, d)
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}
