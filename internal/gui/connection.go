package gui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// serviceMessage is the local connection guidance shared by all four views.
// An empty title means no notice. An empty action means no manual retry.
type serviceMessage struct {
	title, hint, action string
	starting            bool
}

// serviceMessage uses only the client's public classification. A cached startup
// report can outlive its pipe, so it never authorizes a restart (INV-11).
func (a *App) serviceMessage() serviceMessage {
	d, status := a.snap.Daemon, a.connection
	if d.Connected {
		return serviceMessage{}
	}
	if status.State == "" && d.StartupState != "" && d.StartupState != syncd.StartupNormal {
		status.State = syncd.ConnectionWithoutState
	}
	var m serviceMessage
	switch status.State {
	case "", syncd.ConnectionStarting:
		m.title, m.hint, m.starting = L.DaemonDisconnected(), L.DaemonConnectingHint(), true
	case syncd.ConnectionNotRunning:
		m.title, m.hint = L.ServiceNotRunning(), L.ServiceNotRunningHint()
	case syncd.ConnectionPermission:
		m.title, m.hint = L.ServicePermission(), L.ServicePermissionHint()
	case syncd.ConnectionMissing:
		m.title, m.hint = L.ServiceMissing(), L.ServiceMissingHint()
	case syncd.ConnectionRefused:
		m.title, m.hint = L.ServiceRefused(), L.ServiceRefusedHint()
	case syncd.ConnectionBusy:
		m.title, m.hint = L.ServiceBusy(), L.ServiceBusyHint()
	case syncd.ConnectionExited:
		m.title, m.hint = L.ServiceExited(), L.ServiceExitedHint()
	case syncd.ConnectionStopped:
		m.title, m.hint = L.ServiceStopped(), L.ServiceStoppedHint()
	case syncd.ConnectionWithoutState:
		m.title, m.hint = L.StateUnavailableTitle(), startupWord(d.StartupState)
	default:
		m.title, m.hint = L.ServiceFailed(), L.ServiceFailedHint()
	}
	if a.retryFailed {
		m.hint += " " + L.ServiceRetryFailed()
	}
	if status.Retryable {
		switch {
		case status.State == syncd.ConnectionWithoutState:
			m.action = L.ActionRestartService()
		case stateKnown(a.snap), status.State == syncd.ConnectionBusy, status.State == syncd.ConnectionRefused:
			m.action = L.ActionReconnect()
		default:
			m.action = L.ActionRetryStartup()
		}
	}
	return m
}

// retryConnection queues one manual attempt across all views. Recheck the
// offer on the worker so an old Reconnect cannot become a diagnostic restart.
// Only a new snapshot can restore the pages or re-enable sync commands.
func (a *App) retryConnection() {
	status := a.connection
	if !status.Retryable || a.snap.Daemon.Connected || a.busy["connection"] {
		return
	}
	a.retryFailed = false
	a.do("connection", func() error {
		if a.client.ConnectionStatus() != status {
			return nil
		}
		return a.client.RetryConnection()
	}, func(err error) {
		a.retryFailed = err != nil && a.connection.State == status.State && !a.snap.Daemon.Connected
	})
}

// retryButton follows the same pending command on the page and over its scrim.
func (a *App) retryButton(key, label string) {
	if label != "" {
		primary(key, label, icRefresh).Disabled(follow(a, func() bool { return a.busy["connection"] })).OnClick(a.act(a.retryConnection))
	}
}

// diagnosticsButton opens the local report even before the first bootstrap.
func (a *App) diagnosticsButton(key string) {
	button(key, L.PageDiagnostics(), icLog).OnClick(a.act(func() { a.openSettings(spDiagnostics) }))
}

// statusView stands for unavailable lists and setup steps that need a live
// service. Only a connection still starting shows a spinner (INV-15).
func (a *App) statusView() {
	p := pal()
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(24)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(520), s.Gap(14), s.Padding(24), s.Radius(radiusCard), s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border)).Role(ui.RoleStatus).Children(func() {
			show(a, a.serviceMessage, func(m serviceMessage) {
				ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
					if m.starting {
						ui.Spinner().Style(s.Width(20), s.Height(20))
					} else {
						roundTile(icWarn, 36, p.warnBg, p.warn, s.Color{})
					}
					ui.Text(m.title).Style(s.FontSize(fontSection), s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.Wrap(true))
				})
				ui.Text(m.hint).Style(s.Wrap(true), s.FontSize(13))
				muted(L.StateUnavailableBody(), 13).Style(s.Wrap(true))
				ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
					a.retryButton("st-retry", m.action)
					a.diagnosticsButton("st-diag")
					button("st-settings", L.NavSettings(), icGear).OnClick(a.act(func() { a.openSettings(spGeneral) }))
				})
			})
		})
	})
}
