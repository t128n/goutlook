package browser

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"

	"goutlook/internal/msoutlook/constants"
	"goutlook/internal/msoutlook/utils"
)

const progressOverlayID = "mcp-outlook-login-overlay"

type overlayContent struct {
	message string
	detail  string
}

var overlayContents = map[string]overlayContent{
	"waiting": {
		message: "Waiting for Outlook sign-in",
		detail:  "Complete sign-in if prompted. This window will close when Outlook is ready.",
	},
	"complete": {
		message: "All done!",
		detail:  "This window will close automatically.",
	},
	"error": {
		message: "Something went wrong",
		detail:  "Please try again or check console for details.",
	},
}

type StaleOutlookSession struct{ Message string }
type OutlookLoginTimeout struct{ Message string }

func (e *StaleOutlookSession) Error() string { return e.Message }
func (e *OutlookLoginTimeout) Error() string { return e.Message }

func showLoginProgress(page *Page, phase string, pause bool) {
	content := overlayContents[phase]
	args, _ := json.Marshal(map[string]any{
		"id":       progressOverlayID,
		"message":  content.message,
		"detail":   content.detail,
		"complete": phase == "complete",
		"error":    phase == "error",
	})
	script := `(function({id, message, detail, complete, error}) {
  try {
    const existing = document.getElementById(id);
    if (existing) existing.remove();
    const overlay = document.createElement('div');
    overlay.id = id;
    Object.assign(overlay.style, { position: 'fixed', inset: '16px 16px auto', zIndex: '999999', fontFamily: "'Segoe UI', system-ui, sans-serif" });
    const modal = document.createElement('div');
    Object.assign(modal.style, { background: '#0078d4', color: 'white', borderRadius: '8px', padding: '16px 24px', boxShadow: '0 4px 16px rgba(0,0,0,0.3)' });
    const title = document.createElement('h3');
    title.style.margin = '0 0 6px';
    title.textContent = (error ? '\u2715 ' : complete ? '\u2713 ' : '\u22ef ') + message;
    const desc = document.createElement('p');
    desc.style.margin = '0';
    desc.style.fontSize = '13px';
    desc.textContent = detail;
    modal.appendChild(title);
    modal.appendChild(desc);
    overlay.appendChild(modal);
    document.documentElement.appendChild(overlay);
  } catch (e) {}
})` + fmt.Sprintf("(%s)", string(args))
	_, _ = page.Evaluate(script, false)
	if pause {
		ms := constants.OverlayStepPauseMs
		if phase == "complete" {
			ms = constants.OverlayCompletePauseMs
		}
		page.WaitForTimeout(ms)
	}
}

func IsOutlookURL(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	if parsed.Scheme != "https" {
		return false
	}
	for _, host := range constants.OutlookHosts {
		if parsed.Host == host {
			return true
		}
	}
	return false
}

// EnsureAuthenticated mirrors browser/auth.ts ensureAuthenticated.
func EnsureAuthenticated(
	page *Page,
	context *BrowserContext,
	onProgress func(string),
	showOverlay bool,
	headless bool,
	deadline time.Time,
) error {
	logger := onProgress
	if logger == nil {
		logger = func(message string) { utils.Info("auth", message) }
	}
	logger("Navigating to Outlook Web...")

	stopAt := deadline
	if headless {
		headlessDeadline := time.Now().Add(25 * time.Second)
		if headlessDeadline.Before(stopAt) {
			stopAt = headlessDeadline
		}
	}
	remaining := time.Until(stopAt)
	if remaining > 0 {
		timeout := remaining
		if timeout > 30*time.Second {
			timeout = 30 * time.Second
		}
		if err := page.Navigate(constants.OutlookURL, timeout); err != nil {
			return err
		}
	}
	if headless {
		logger("Waiting for Outlook credentials...")
	} else {
		logger("Complete sign-in in the browser if prompted.")
	}
	for time.Now().Before(stopAt) {
		if IsOutlookURL(page.CurrentURL()) {
			if showOverlay {
				showLoginProgress(page, "waiting", false)
			}
			if SaveAuthenticatedSession(context, !headless) {
				logger("Outlook session state saved.")
				if showOverlay {
					showLoginProgress(page, "complete", true)
				}
				return nil
			}
		}
		page.WaitForTimeout(1000)
	}
	if headless {
		return &StaleOutlookSession{Message: "Silent SSO timed out."}
	}
	return &OutlookLoginTimeout{Message: "Login timed out."}
}

func DefaultLoginDeadline() time.Time {
	return time.Now().Add(time.Duration(constants.LoginTimeoutMs) * time.Millisecond)
}

var _ = errors.New
