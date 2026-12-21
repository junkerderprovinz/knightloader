package startupcheck

import (
	"context"
	"os/exec"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/execx"
)

// Tool finds one binary and runs it once for its version.
//
// Three answers and not two. "Not on PATH" and "on PATH and will not run" are
// different problems with different remedies: a yt-dlp whose Python
// environment broke prints a traceback and exits non-zero, and CodeNotFound
// for that sends somebody to install what is already installed. The third is
// CodeAppearedLate, a binary that runs now and was not there when this instance started, so
// nothing is routed to it and nothing says so.
//
// Always under a deadline. ytdlp.Backend.Available runs
// exec.Command(...).Run() with no context at all, which is a latent hang: a
// `yt-dlp` that is a wrapper script waiting on something takes app.New down
// with it.
func Tool(ctx context.Context, t ToolTarget, timeout time.Duration) Check {
	c := Check{ID: t.ID}

	bad := VerdictFail
	if t.Optional {
		bad = VerdictWarn
	}

	path, err := exec.LookPath(strings.TrimSpace(t.Bin))
	if err != nil {
		c.Verdict = bad
		c.Code = CodeNotFound
		c.Subject = t.Bin
		c.Err = clamp(err.Error())
		return c
	}
	c.Subject = path

	if ctx.Err() != nil {
		c.Verdict = VerdictWarn
		c.Code = CodeTimeout
		return c
	}
	if timeout <= 0 {
		timeout = DefaultToolTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Both streams, because some builds print their version to stderr. execx kills the whole tree at the deadline and stops
	// waiting for output a child left open, so a wrapper script whose child
	// hangs cannot hold the pass, and shutdown with it.
	out, runErr := execx.Run(runCtx, path, t.Args, nil)
	line := firstLine(out)

	if runCtx.Err() != nil {
		// Checked before runErr and without asking which of the two
		// deadlines did it. A killed process comes back as "signal: killed"
		// or "exit status 1" depending on the platform, and CodeNotRunnable
		// would tell somebody their working ffmpeg is broken when it was
		// only not given time to answer.
		c.Verdict = bad
		c.Code = CodeTimeout
		c.Err = clamp(line)
		return c
	}
	if runErr != nil {
		c.Verdict = bad
		c.Code = CodeNotRunnable
		// The tool's own first line, which for a broken Python install is the
		// headline of the traceback and the only part worth quoting. The exec
		// error ("exit status 1") says nothing at all on its own, so it is the
		// fallback and not the first choice.
		if line == "" {
			line = runErr.Error()
		}
		c.Err = clamp(line)
		return c
	}

	// The first line only, clamped. `ffmpeg -version` answers with several
	// hundred bytes including the whole configure line, and unclamped it goes
	// into the container log, fills a fifth of the ring and rides in every
	// downloaded bundle.
	c.Detail = clamp(line)
	c.Verdict = VerdictOK

	if t.Registered != nil && !*t.Registered {
		// It runs, and the routing table does not have it: it was installed,
		// fixed or mounted after this instance started. Everything looks right
		// from a shell and nothing is being handed to it, which is precisely
		// the state nobody would ever think to check for.
		c.Verdict = VerdictWarn
		c.Code = CodeAppearedLate
	}
	return c
}
