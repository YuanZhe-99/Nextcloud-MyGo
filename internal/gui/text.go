package gui

import (
	"fmt"
	"runtime"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Nextcloud-MyGo/internal/syncd"
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
)

// accountName is how people know an account: user@server.
func accountName(a syncd.Account) string { return a.User + "@" + a.Server }

// ago says how long ago t was, relative to now.
func ago(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return L.AgoJustNow()
	case d < time.Hour:
		return L.AgoMinutes(int(d / time.Minute))
	case d < 24*time.Hour:
		return L.AgoHours(int(d / time.Hour))
	}
	return L.AgoDays(int(d / (24 * time.Hour)))
}

// clock is a time of day for a list, Yesterday, or an older date, all on
// now's clock (the local one for time.Now): SyncD reports times in UTC.
func clock(t, now time.Time) string {
	t = t.In(now.Location())
	day := func(t time.Time) string { return t.Format("2006-01-02") }
	switch day(t) {
	case day(now):
		return t.Format("15:04")
	case day(now.AddDate(0, 0, -1)):
		return L.Yesterday()
	}
	return day(t)
}

// size is a byte count as people read it.
func size(b int64) string {
	const unit = 1000
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	v := float64(b) / float64(div)
	if v >= 100 {
		return fmt.Sprintf("%.0f %cB", v, "kMGTPE"[exp])
	}
	return fmt.Sprintf("%.1f %cB", v, "kMGTPE"[exp])
}

// overall is the whole app's state, for the sidebar, the hero and the
// tray: what needs the user first, then what moves.
type overall int

const (
	overallUpToDate overall = iota
	overallSyncing
	overallPaused
	overallNeedsYou
	overallOffline
	// overallUnknown: SyncD is not connected, or cannot read its own state;
	// nothing is known, so nothing is shown as healthy (INV-15).
	overallUnknown
	// overallFinished: every folder finished its last cycle, in a build
	// whose file sync is not yet verified (fullSync is false): not green.
	overallFinished
	// Individual pauses and partially offline lists never report a global pause or a green check.
	overallLimited
	overallEmpty
	overallQueued
)

// rateDetail formats live transferred bytes and transfer speed for a syncing
// folder, or "" when neither has moved yet. Never invents a total.
func rateDetail(f syncd.Folder) string {
	switch {
	case f.TransferredBytes > 0 && f.BytesPerSecond > 0:
		return size(f.TransferredBytes) + " · " + size(f.BytesPerSecond) + "/s"
	case f.BytesPerSecond > 0:
		return size(f.BytesPerSecond) + "/s"
	case f.TransferredBytes > 0:
		return size(f.TransferredBytes)
	}
	return ""
}

// folderActive tells whether a folder is actively syncing or hydrating.
func folderActive(f syncd.Folder) bool {
	return f.State == syncd.FolderSyncing || f.Hydrating
}

// overallOf never presents stale, unknown or unsupported backend state as
// synchronized (PLAN.md §13.6, §13.7).
func overallOf(s syncd.Snapshot) overall { return overallFor(s, "") }

// overallFor is overallOf for one account's decisions, sign-in and
// folders, or for all of them when accountID is "".
func overallFor(s syncd.Snapshot, accountID string) overall {
	mine := func(id string) bool { return accountID == "" || id == accountID }
	if !s.Daemon.Connected || !s.Daemon.StateAvailable {
		return overallUnknown
	}
	if s.Daemon.AllPaused {
		return overallPaused
	}
	for _, d := range s.Decisions {
		if d.Kind == syncd.DecisionBulkDeletions && mine(d.AccountID) {
			return overallNeedsYou
		}
	}
	for _, acc := range s.Accounts {
		if mine(acc.ID) && needsSignIn(s, acc) {
			return overallNeedsYou
		}
	}
	var syncing, limited, queued, unknown, any bool
	offline := true
	for _, f := range s.Folders {
		if !mine(f.AccountID) {
			continue
		}
		any = true
		switch f.State {
		case syncd.FolderNeedsReview, syncd.FolderWaitingSignIn, syncd.FolderError:
			return overallNeedsYou
		case syncd.FolderSyncing:
			syncing = true
		case syncd.FolderOffline, syncd.FolderPaused:
			limited = true
		case syncd.FolderUpToDate:
			queued = queued || f.Queued
		default:
			unknown = true
		}
		if f.Hydrating {
			syncing = true
		}
		if quotaFull(f) {
			// Finished, but the server refuses its uploads: the user acts.
			return overallNeedsYou
		}
		if f.State != syncd.FolderOffline {
			offline = false
		}
	}
	switch {
	case !any:
		if s.Folders == nil {
			return overallUnknown
		}
		return overallEmpty
	case unknown:
		return overallUnknown
	case syncing:
		return overallSyncing
	case offline:
		return overallOffline
	case limited:
		return overallLimited
	case queued:
		return overallQueued
	case !s.Daemon.Capabilities["fullSync"]:
		return overallFinished
	}
	return overallUpToDate
}

// word and colour of the overall state.
func (o overall) word() string {
	switch o {
	case overallSyncing:
		return L.StateSyncing()
	case overallPaused:
		return L.StatePaused()
	case overallNeedsYou:
		return L.StateNeedsYou()
	case overallOffline:
		return L.StateOffline()
	case overallUnknown:
		return L.StateUnknown()
	case overallFinished:
		return L.StateFinished()
	case overallLimited:
		return L.SyncLimited()
	case overallEmpty:
		return L.NoSyncFolders()
	case overallQueued:
		return L.FolderQueued()
	}
	return L.StateUpToDate()
}

func (o overall) color(p *palette) style.Color {
	switch o {
	case overallSyncing:
		return p.accentText
	case overallPaused, overallOffline, overallUnknown, overallFinished, overallLimited, overallEmpty, overallQueued:
		return p.muted
	case overallNeedsYou:
		return p.warn
	}
	return p.success
}

// stateKnown tells whether the snapshot holds SyncD's actual lists: a
// missing collection is unknown, never an empty account (PLAN.md §13.6).
func stateKnown(s syncd.Snapshot) bool {
	return s.Daemon.StateAvailable && s.Accounts != nil
}

// needsSignIn tells whether an account waits for the user to sign in
// again, as its Auth says (protocol 1.9).
// Notes: a daemon before 1.9 sends no Auth: then signed out, or a folder
// its server refuses.
func needsSignIn(s syncd.Snapshot, acc syncd.Account) bool {
	if acc.Auth != "" {
		return acc.Auth != syncd.AuthSignedIn
	}
	if !acc.SignedIn {
		return true
	}
	for _, f := range s.Folders {
		if f.AccountID == acc.ID && (f.State == syncd.FolderWaitingSignIn || f.ReasonCode == "AUTH_REQUIRED") {
			return true
		}
	}
	return false
}

// authWords is why an account needs signing in again, in words: the
// credential cannot be used on this PC, or the server refused it.
func authWords(acc syncd.Account) (state, body string) {
	if acc.Auth == syncd.AuthNeedsSignIn {
		return L.AccountNeedsSignIn(), L.AttnNeedsSignInBody()
	}
	return L.AccountSignedOut(), L.AttnSignInBody()
}

// quotaFull tells whether the server refused a folder's uploads because
// the account's storage there is full; its cycle still finishes.
func quotaFull(f syncd.Folder) bool { return f.ReasonCode == "REMOTE_QUOTA_EXCEEDED" }

// accountsFull are the accounts with a folder whose uploads the server
// refuses for want of storage, in the snapshot's order.
func accountsFull(s syncd.Snapshot) []syncd.Account {
	var out []syncd.Account
	for _, acc := range s.Accounts {
		if slices.ContainsFunc(s.Folders, func(f syncd.Folder) bool { return f.AccountID == acc.ID && quotaFull(f) }) {
			out = append(out, acc)
		}
	}
	return out
}

// modeShown tells whether a folder's mode is worth saying: on-demand
// files exist (the virtualFiles capability) or the folder uses them.
func modeShown(s syncd.Snapshot, f syncd.Folder) bool {
	return s.Daemon.Capabilities["virtualFiles"] || f.Mode == syncd.FolderOnDemand
}

// modeWord is how a folder keeps its files on this PC: full files (also a
// daemon before 1.8, which knew only those), or an on-demand folder's
// availability (protocol 1.12; on demand while unknown).
func modeWord(f syncd.Folder) string {
	switch {
	case f.Mode != syncd.FolderOnDemand:
		return L.ModeFull()
	case f.Availability == syncd.AvailabilityAlwaysLocal:
		return L.AvailWordAlwaysLocal()
	case f.Availability == syncd.AvailabilityOnlineOnly:
		return L.AvailWordOnlineOnly()
	}
	return L.ModeOnDemand()
}

// conversionLine is what a folder's row says about SyncD's switch of a
// 0.1.0 folder to on-demand files (protocol 1.11), or "".
// Returns: why a pending folder still downloads every file, never its
// code; or, until the user closed it (dismissed holds folder IDs), that a
// converted folder kept its files, with dismissible true.
func conversionLine(f syncd.Folder, dismissed []string) (text string, dismissible bool) {
	switch f.Conversion {
	case syncd.ConversionPending:
		switch f.ConversionReason {
		case "":
			return L.ConversionSoon(), false
		case "UNSUPPORTED_FOLDER_MODE":
			return L.ConversionUnavailable(), false
		case "FOLDER_OWNED":
			return L.ConversionOwned(), false
		}
		return L.ConversionWaiting(), false
	case syncd.ConversionConverted:
		if !slices.Contains(dismissed, f.ID) {
			return L.ConversionDone(), true
		}
	}
	return "", false
}

// kindWord is where an address leads, in words.
func kindWord(k syncd.EndpointKind) string {
	switch k {
	case syncd.KindHome:
		return L.KindHome()
	case syncd.KindVPN:
		return L.KindVPN()
	}
	return L.KindInternet()
}

// quarantined tells whether an address is blocked for its security: its
// certificate, a different server, or an origin never allowed (INV-04).
// Only the user's explicit review (Verify again) lifts it; SyncD's own
// retries never do.
// Notes: a refused sign-in (AUTH_REQUIRED) is not a quarantine, even when
// verification failed: SyncD tries the address again after the
// credential is renewed. Only a SyncD before protocol 1.9, which gives no
// reason, is read from a failed verification alone.
func quarantined(e syncd.Endpoint) bool {
	switch e.BlockedReason {
	case "TLS_ERROR", "ENDPOINT_IDENTITY_MISMATCH", "ENDPOINT_UNTRUSTED":
		return e.Blocked
	case "":
		return e.Verified == syncd.VerifyFailed
	}
	return false
}

// signInRefused tells whether an address refused the account's sign-in
// (AUTH_REQUIRED): not used until the credential is renewed, and not a
// security block.
func signInRefused(e syncd.Endpoint) bool {
	return e.Blocked && e.BlockedReason == "AUTH_REQUIRED"
}

// blockedWords is why an address is not used, in words, or "" when its
// trust steps already say it (a verification under way) or it is not
// blocked.
func blockedWords(e syncd.Endpoint) string {
	if !e.Blocked {
		return ""
	}
	switch e.BlockedReason {
	case "TLS_ERROR":
		return L.BlockedTLS()
	case "ENDPOINT_UNTRUSTED":
		return L.BlockedUntrusted()
	case "AUTH_REQUIRED":
		return L.BlockedSignIn()
	case "NETWORK_UNAVAILABLE":
		return L.BlockedNetwork()
	case "VERIFICATION_PENDING":
		return ""
	}
	if quarantined(e) {
		return L.TrustBlocked()
	}
	return ""
}

// pendingReview is the deletion proposal waiting for a folder, if any.
func pendingReview(s syncd.Snapshot, folderID string) (syncd.Decision, bool) {
	for _, d := range s.Decisions {
		if d.FolderID == folderID && d.Kind == syncd.DecisionBulkDeletions {
			return d, true
		}
	}
	return syncd.Decision{}, false
}

// folderWord is a folder's state in words, its colour, and whether its dot
// is hollow (waiting on something outside the app). Only a supported full
// sync is ever green.
func folderWord(f syncd.Folder, s syncd.Snapshot, p *palette) (string, style.Color, bool) {
	if !s.Daemon.StateAvailable {
		return L.FolderUnknown(), p.muted, true
	}
	if !s.Daemon.Connected {
		return L.FolderOffline(), p.muted, true
	}
	switch f.State {
	case syncd.FolderSyncing:
		return L.FolderSyncing(), p.accentText, false
	case syncd.FolderPaused:
		if f.UserPaused {
			return L.FolderPausedByYou(), p.muted, false
		}
		return L.FolderPaused(), p.muted, false
	case syncd.FolderNeedsReview:
		return L.FolderNeedsReview(), p.warn, false
	case syncd.FolderWaitingSignIn:
		return L.FolderWaitingSignIn(), p.muted, true
	case syncd.FolderOffline:
		return L.FolderOffline(), p.muted, true
	case syncd.FolderError:
		return L.FolderError(), p.danger, false
	case syncd.FolderUpToDate:
		if quotaFull(f) {
			// The cycle finished; its uploads were refused.
			return L.FolderStorageFull(), p.warn, false
		}
		if f.Hydrating {
			return L.FolderHydrating(), p.accentText, false
		}
		if f.Queued {
			return L.FolderQueued(), p.accentText, true
		}
		if !s.Daemon.Capabilities["fullSync"] {
			// Not green while file sync is not a supported capability.
			return L.StateFinished(), p.muted, false
		}
		return L.FolderUpToDate(), p.success, false
	}
	// A state this version does not know (PLAN.md §13.3): never green.
	return L.FolderUnknown(), p.muted, true
}

// folderDetail is the second line under a folder's state, or "".
func folderDetail(f syncd.Folder, s syncd.Snapshot) string {
	if !s.Daemon.Connected {
		return ""
	}
	switch f.State {
	case syncd.FolderSyncing:
		var base string
		switch f.Phase {
		case syncd.PhaseUploading:
			base = L.FolderUploading(f.FilesDone)
		case syncd.PhaseDownloading:
			base = L.FolderDownloading(f.FilesDone)
		default:
			base = L.FolderChecking()
		}
		if rate := rateDetail(f); rate != "" {
			return base + " · " + rate
		}
		return base
	case syncd.FolderNeedsReview:
		if d, ok := pendingReview(s, f.ID); ok {
			return L.FolderDeletions(d.Count)
		}
	case syncd.FolderPaused:
		if f.UserPaused {
			return L.FolderStaysPaused()
		}
	case syncd.FolderUpToDate:
		if quotaFull(f) {
			// Short: the account's notice says what to do.
			return L.FolderQuotaDetail()
		}
		if f.Hydrating {
			return L.FolderHydrating()
		}
		if f.Queued {
			return L.FolderQueuedDetail()
		}
		if !f.LastSync.IsZero() {
			return L.FolderSyncedAgo(ago(f.LastSync, time.Now()))
		}
	}
	return reasonText(f.ReasonCode)
}

// platformText chooses the macOS catalog message on darwin and the default
// message elsewhere.
func platformText(def, mac func() string) string {
	if runtime.GOOS == "darwin" {
		return mac()
	}
	return def()
}

// reasonText puts a stable reason code (PLAN.md §13.8) into words for the
// person using the app, or "" for a code with nothing more to say than
// its state; the code itself is never shown.
func reasonText(code string) string {
	switch code {
	case "AUTH_REQUIRED":
		return L.ReasonAuthRequired()
	case "CREDENTIALS_LOCKED":
		return platformText(L.ReasonCredentialsLocked, L.ReasonCredentialsLockedMac)
	case "NETWORK_UNAVAILABLE":
		return L.ReasonNetwork()
	case "TLS_ERROR":
		return L.ReasonTLS()
	case "ENDPOINT_UNTRUSTED", "ENDPOINT_IDENTITY_MISMATCH":
		return L.ReasonIdentity()
	case "LOCAL_ROOT_UNAVAILABLE":
		return L.ReasonLocalRoot()
	case "REMOTE_ROOT_UNAVAILABLE":
		return L.ReasonRemoteRoot()
	case "FOLDER_ROOT_CHANGED":
		return L.ReasonRootChanged()
	case "FOLDER_OWNED":
		return L.ReasonFolderOwned()
	case "ACCOUNT_EXISTS":
		return L.ReasonAccountExists()
	case "REMOTE_QUOTA_EXCEEDED":
		return L.ReasonQuota()
	case "DECISION_PENDING":
		return L.ReasonDeletions()
	case "VERIFICATION_PENDING":
		return L.TrustPending()
	case "UNSUPPORTED_FOLDER_MODE":
		return L.ReasonFolderMode()
	case "JOURNAL_ERROR":
		return L.ReasonJournal()
	case "DISCOVERY_INCOMPLETE":
		return L.ReasonDiscovery()
	case "DELETION_CONFIRMATION_REQUIRED":
		return L.ReasonDeletions()
	case "SERVER_THROTTLED", "RATE_LIMITED":
		return L.ReasonThrottled()
	case "REMOTE_LOCKED":
		return L.ReasonLocked()
	case "PERMISSION_DENIED":
		return L.ReasonPermission()
	case "QUIESCE_STALLED", "PAUSED":
		return L.ReasonBusy()
	case "STATE_UNAVAILABLE":
		return L.ReasonStateUnavailable()
	case "UNSUPPORTED_CAPABILITY":
		return L.ReasonUnsupported()
	case "REVISION_CONFLICT", "OPERATION_KEY_CONFLICT", "NOT_FOUND":
		return L.ToastStale()
	case "LOGIN_SESSION_EXPIRED":
		return L.ReasonLoginExpired()
	case "LOGIN_CANCELLED", "CANCELLED":
		return L.ReasonCancelled()
	case "APP_PASSWORD_REVOCATION_UNCONFIRMED":
		return L.CredentialCleanupUnconfirmed()
	case "INVALID_SERVER_RESPONSE":
		return L.ReasonServerResponse()
	case "OPERATION_INTERRUPTED":
		return L.ReasonInterrupted()
	case "SYNC_FAILED", "RESUME_CONTEXT_UNSUPPORTED", "RESYNC_REQUIRED", "INTERNAL_ERROR":
		return L.ReasonSyncFailed()
	}
	return ""
}

// switchFailed says that a switch the user asked for did not happen, to
// which address, and why in words.
// Notes: QUIESCE_STALLED has its own words here, since a toast's "try again
// in a moment" does not fit the history; the code is never shown.
func switchFailed(s syncd.Snapshot, e syncd.Activity) string {
	name := e.Name
	if ep, ok := s.Endpoint(e.ToID); ok && name == "" {
		name = ep.Name
	}
	why := reasonText(e.Reason)
	if e.Reason == "QUIESCE_STALLED" {
		why = L.ReasonSafePoint()
	}
	if why == "" {
		return L.ActSwitchFailed(name)
	}
	return L.ActSwitchFailedWhy(name, why)
}

// startupWord is why SyncD runs without its state, in words.
func startupWord(st syncd.StartupState) string {
	switch st {
	case syncd.StartupBackoff:
		return L.StartupBackoff()
	case syncd.StartupDatabaseUnavailable:
		return L.StartupDatabase()
	case syncd.StartupStopped:
		return L.StartupStopped()
	}
	return L.StartupDiagnostic()
}

// reasonSentence ends "Switched … ago: " with why.
func reasonSentence(r syncd.Reason) string {
	switch r {
	case syncd.ReasonJoinedNetwork:
		return L.ReasonSentenceJoined()
	case syncd.ReasonUnreachable:
		return L.ReasonSentenceUnreachable()
	case syncd.ReasonUserChoice:
		return L.ReasonSentenceUser()
	case syncd.ReasonPostponed:
		return L.ReasonSentencePostponed()
	case syncd.ReasonFaster:
		return L.ReasonSentenceFaster()
	}
	return L.ReasonSentenceVerified()
}

// kindIcon is an address's icon.
func kindIcon(k syncd.EndpointKind) *ui.SVG {
	switch k {
	case syncd.KindHome:
		return icHome
	case syncd.KindVPN:
		return icShield
	}
	return icGlobe
}

// activeEndpoint is the address an account uses now.
func activeEndpoint(s syncd.Snapshot, accountID string) (syncd.Endpoint, syncd.Network, bool) {
	n, ok := s.Network(accountID)
	if !ok {
		return syncd.Endpoint{}, n, false
	}
	e, ok := s.Endpoint(n.ActiveID)
	return e, n, ok
}

// lastSwitch is when an account last changed address and why: SyncD's
// own summary when it gives one, else the newest switch in the history.
func lastSwitch(s syncd.Snapshot, n syncd.Network) (time.Time, syncd.Reason) {
	if !n.Switched.IsZero() {
		return n.Switched, n.SwitchReason
	}
	var at time.Time
	var why syncd.Reason
	for _, sw := range s.Switches {
		if sw.AccountID == n.AccountID && sw.At.After(at) {
			at, why = sw.At, sw.Reason
		}
	}
	return at, why
}

// hostOf is a URL without its scheme.
func hostOf(url string) string {
	for _, p := range []string{"https://", "http://"} {
		if len(url) > len(p) && url[:len(p)] == p {
			return url[len(p):]
		}
	}
	return url
}
