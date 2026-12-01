package server

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/secrets"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
)

// Public RSVP pages (F5 slice 5, ADR-0030 amendment). A guest opens a signed
// link for one invitation, answers, and, once the answer is yes, sees the
// event schedule. No session is involved: the link is the capability.
//
// The link is /rsvp/{token} with token v<version>.<invitation id>.<expiry
// unix seconds>.<MAC>. The MAC is HMAC-SHA256 under the key version of the
// rsvpKeyName secrets key over a domain tag, the Workspace id, the
// invitation id and the expiry, so a token is bound to one invitation in
// one Workspace until one instant. Verification recomputes the MAC and
// compares in constant time before anything is read; revoked key versions
// refuse, retired ones keep verifying until their links expire. A replayed
// form post carries the revision the page showed, so it cannot overwrite a
// later answer.
//
// Reads are fixed projections over direct store queries, as on every public
// page. The one write goes through recordService.UpdateRecord in process,
// so validation, Rules, revisions and the Audit Log apply exactly as for a
// Desk save; it writes only the RSVP row the token's invitation owns and
// only the fields the form shows.

// rsvpKeyName is the secrets key the RSVP links are signed with.
const rsvpKeyName = "rsvp_links"

// rsvpMACDomain separates RSVP link MACs from any other use of the key.
const rsvpMACDomain = "athena-rsvp-v1"

// rsvpFormLimit caps the form body a guest may post.
const rsvpFormLimit = 16 << 10

// ErrRSVPLink is returned for any token that does not verify. Callers show
// the same page for every cause, so a probe learns nothing.
var ErrRSVPLink = errors.New("this RSVP link is not valid")

// errRSVPExpired is returned for a token that verifies but has expired.
var errRSVPExpired = errors.New("this RSVP link has expired")

// rsvpToken is a parsed link token.
type rsvpToken struct {
	version    int64
	invitation string
	expires    time.Time
	mac        []byte
}

func rsvpMAC(key []byte, workspaceID, invitation string, expires time.Time) []byte {
	mac := hmac.New(sha256.New, key)
	fmt.Fprintf(mac, "%s\x00%s\x00%s\x00%d", rsvpMACDomain, workspaceID, invitation, expires.Unix())
	return mac.Sum(nil)
}

func (t rsvpToken) String() string {
	return fmt.Sprintf("v%d.%s.%d.%s", t.version, t.invitation, t.expires.Unix(), base64.RawURLEncoding.EncodeToString(t.mac))
}

// parseRSVPToken checks the token's shape only; verifyRSVPToken checks the
// MAC.
func parseRSVPToken(raw string) (rsvpToken, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 4 || !strings.HasPrefix(parts[0], "v") {
		return rsvpToken{}, ErrRSVPLink
	}
	version, err := strconv.ParseInt(parts[0][1:], 10, 64)
	if err != nil || version <= 0 {
		return rsvpToken{}, ErrRSVPLink
	}
	id, err := uuid.Parse(parts[1])
	if err != nil || id.String() != parts[1] {
		return rsvpToken{}, ErrRSVPLink
	}
	unix, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || unix <= 0 {
		return rsvpToken{}, ErrRSVPLink
	}
	mac, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil || len(mac) != sha256.Size {
		return rsvpToken{}, ErrRSVPLink
	}
	return rsvpToken{version: version, invitation: parts[1], expires: time.Unix(unix, 0).UTC(), mac: mac}, nil
}

// rsvpSigner signs and verifies links with keys from the secrets service.
type rsvpSigner struct {
	db          *sql.DB
	provider    secrets.Provider
	workspaceID string
	now         func() time.Time
}

// verify checks a token: shape, key version (not revoked), MAC in constant
// time, then expiry. It returns the invitation id the token is scoped to.
func (s rsvpSigner) verify(ctx context.Context, raw string) (string, error) {
	if s.db == nil || s.provider == nil {
		return "", ErrRSVPLink
	}
	token, err := parseRSVPToken(raw)
	if err != nil {
		return "", err
	}
	key, err := secrets.KeyForVersion(ctx, s.db, s.provider, rsvpKeyName, token.version)
	if err != nil {
		return "", ErrRSVPLink
	}
	if !hmac.Equal(token.mac, rsvpMAC(key, s.workspaceID, token.invitation, token.expires)) {
		return "", ErrRSVPLink
	}
	if !s.now().Before(token.expires) {
		return "", errRSVPExpired
	}
	return token.invitation, nil
}

// sign issues a token for one invitation under the key's active version.
func (s rsvpSigner) sign(ctx context.Context, invitation string, expires time.Time) (string, error) {
	if s.provider == nil {
		return "", fmt.Errorf("RSVP links need the secrets key directory")
	}
	if _, err := uuid.Parse(invitation); err != nil {
		return "", fmt.Errorf("invitation id %q is not a record id", invitation)
	}
	if !expires.After(s.now()) {
		return "", fmt.Errorf("the link must expire in the future")
	}
	version, err := secrets.ActiveVersion(ctx, s.db, rsvpKeyName)
	if err != nil {
		return "", err
	}
	key, err := secrets.KeyForVersion(ctx, s.db, s.provider, rsvpKeyName, version)
	if err != nil {
		return "", err
	}
	expires = expires.UTC().Truncate(time.Second)
	return rsvpToken{version: version, invitation: invitation, expires: expires, mac: rsvpMAC(key, s.workspaceID, invitation, expires)}.String(), nil
}

// RSVPLink issues the public RSVP path for one invitation, signed with the
// rsvp_links key read through provider. The link expires at the end of the
// event's start day (UTC) unless expires is earlier; a later expiry is
// refused, because answers after the event mean nothing. The CLI is its
// only caller; there is no RPC.
func (k *Kernel) RSVPLink(ctx context.Context, provider secrets.Provider, invitation string, expires time.Time) (string, time.Time, error) {
	if k.db == nil {
		return "", time.Time{}, connect.NewError(connect.CodeUnavailable, "the database is not configured")
	}
	view, err := loadRSVPView(ctx, k.db, invitation)
	if err != nil {
		return "", time.Time{}, err
	}
	if view == nil {
		return "", time.Time{}, fmt.Errorf("invitation %s has no RSVP for an event with a start date", invitation)
	}
	last := view.startDate.Add(24*time.Hour - time.Second)
	if expires.IsZero() {
		expires = last
	}
	if expires.After(last) {
		return "", time.Time{}, fmt.Errorf("the link must expire by the end of the event's start day, %s", view.startDate.Format(time.DateOnly))
	}
	signer := rsvpSigner{db: k.db, provider: provider, workspaceID: k.workspaceID, now: time.Now}
	token, err := signer.sign(ctx, invitation, expires)
	if err != nil {
		return "", time.Time{}, err
	}
	return "/rsvp/" + token, expires.UTC().Truncate(time.Second), nil
}

// rsvpView is what an RSVP page shows. It is filled from fixed columns of
// the invitation, guest, event, venue, RSVP, dietary and schedule tables.
type rsvpView struct {
	invitation string
	rsvpID     string
	revision   int64
	// Revision is the RSVP revision the form posts back.
	Revision    int64
	GuestName   string
	EventName   string
	EventDate   string
	startDate   time.Time
	VenueName   string
	Response    string
	PlusOnes    string
	PlusAllowed string
	Dietary     string
	Allergies   string
	Parking     bool
	Vehicle     string
	Consent     bool
	eventID     string
}

// rsvpTables resolves the table of each Record Type an RSVP page reads.
// Names come from the saved definitions, never from the request; a missing
// type means the Workspace publishes no RSVP pages.
func rsvpTables(ctx context.Context, db *sql.DB, keys ...string) (map[string]string, error) {
	out := map[string]string{}
	for _, key := range keys {
		def, err := loadRecordTypeFrom(ctx, db, key)
		if err != nil {
			if connect.CodeOf(err) == connect.CodeNotFound {
				return nil, nil
			}
			return nil, err
		}
		out[key] = dialect.QuoteIdent(recordTypeTableName(def.Name))
	}
	return out, nil
}

// loadRSVPView reads one invitation's page data, or nil when the Workspace
// has no such invitation or RSVP. The column list is fixed here.
func loadRSVPView(ctx context.Context, db *sql.DB, invitation string) (*rsvpView, error) {
	t, err := rsvpTables(ctx, db, "invitation", "rsvp", "guest", "event", "venue")
	if err != nil || t == nil {
		return nil, err
	}
	var v rsvpView
	var plusOnes, plusAllowed, dietary, allergies, vehicle, venue sql.NullString
	var parking, consent sql.NullBool
	var start sql.NullTime
	query := `SELECT i.id, r.id, r.revision, g.full_name, e.id, e.name, e.start_date, vn.name, r.response,
		r.plus_ones, i.plus_ones_allowed, r.dietary, r.allergies_note, r.needs_parking, r.vehicle_registration, r.consent_given
		FROM ` + t["invitation"] + ` i
		JOIN ` + t["rsvp"] + ` r ON r.invitation = i.id
		JOIN ` + t["guest"] + ` g ON g.id = i.guest
		JOIN ` + t["event"] + ` e ON e.id = i.event
		LEFT JOIN ` + t["venue"] + ` vn ON vn.id = e.venue AND vn.deleted_at IS NULL
		WHERE i.id = ? AND g.deleted_at IS NULL
		ORDER BY r.id LIMIT 1`
	err = db.QueryRowContext(ctx, query, invitation).Scan(&v.invitation, &v.rsvpID, &v.revision, &v.GuestName, &v.eventID, &v.EventName, &start, &venue, &v.Response,
		&plusOnes, &plusAllowed, &dietary, &allergies, &parking, &vehicle, &consent)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, internalError("read RSVP page", err)
	}
	if !start.Valid {
		return nil, nil
	}
	v.Revision = v.revision
	v.startDate = start.Time.UTC()
	v.EventDate = v.startDate.Format("Monday 2 January 2006")
	v.VenueName = venue.String
	v.PlusOnes = trimDecimal(plusOnes.String)
	v.PlusAllowed = trimDecimal(plusAllowed.String)
	v.Dietary, v.Allergies, v.Vehicle = dietary.String, allergies.String, vehicle.String
	v.Parking, v.Consent = parking.Bool, consent.Bool
	return &v, nil
}

// rsvpDiet is one dietary option on the form.
type rsvpDiet struct {
	ID           string
	Name         string
	NeedsConsent bool
	Selected     bool
}

func loadRSVPDiets(ctx context.Context, db *sql.DB, selected string) ([]rsvpDiet, error) {
	t, err := rsvpTables(ctx, db, "dietary_requirement")
	if err != nil || t == nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT id, name, needs_consent FROM `+t["dietary_requirement"]+` WHERE deleted_at IS NULL ORDER BY needs_consent, name LIMIT `+strconv.Itoa(publicListLimit))
	if err != nil {
		return nil, internalError("read dietary options", err)
	}
	defer rows.Close()
	var out []rsvpDiet
	for rows.Next() {
		var d rsvpDiet
		var needs sql.NullBool
		if err := rows.Scan(&d.ID, &d.Name, &needs); err != nil {
			return nil, internalError("read dietary options", err)
		}
		d.NeedsConsent, d.Selected = needs.Bool, d.ID == selected
		out = append(out, d)
	}
	return out, rows.Err()
}

// rsvpScheduleItem is one schedule line on the event page.
type rsvpScheduleItem struct {
	Time, Title, Details, Location string
}

func loadRSVPSchedule(ctx context.Context, db *sql.DB, eventID string) ([]rsvpScheduleItem, error) {
	t, err := rsvpTables(ctx, db, "event_schedule_item")
	if err != nil || t == nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT start_time, title, details, location FROM `+t["event_schedule_item"]+` WHERE parent_id = ? ORDER BY idx LIMIT `+strconv.Itoa(publicListLimit), eventID)
	if err != nil {
		return nil, internalError("read schedule", err)
	}
	defer rows.Close()
	var out []rsvpScheduleItem
	for rows.Next() {
		var at, title, details, location sql.NullString
		if err := rows.Scan(&at, &title, &details, &location); err != nil {
			return nil, internalError("read schedule", err)
		}
		out = append(out, rsvpScheduleItem{Time: at.String, Title: title.String, Details: details.String, Location: location.String})
	}
	return out, rows.Err()
}

// rsvpPage is the data the RSVP templates receive.
type rsvpPage struct {
	publicPage
	View      *rsvpView
	Diets     []rsvpDiet
	Schedule  []rsvpScheduleItem
	Token     string
	Saved     bool
	Error     string
	EventURL  string
	FormURL   string
	ShowsPlan bool
}

// rsvpHeaders keeps RSVP pages out of indexes and caches: the URL is the
// capability. The server-wide Referrer-Policy same-origin already keeps the
// URL from other sites; no-referrer would make browsers send Origin: null on
// the form post, which the same-origin guard in securityHeaders refuses.
func rsvpHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Set("Cache-Control", "no-store")
}

func (h publicHandler) rsvpBase(r *http.Request, token string, title string) rsvpPage {
	page := rsvpPage{publicPage: h.base(r, "")}
	page.Canonical = ""
	page.NoIndex = true
	// The Workspace name, logo and favicon, as on every public page; a read
	// failure falls back to the server's name.
	doc, err := h.publicIdentity(r.Context())
	if err != nil {
		log.Printf("public: RSVP identity read failed")
	}
	applyBrand(&page.publicPage, h.name, doc)
	page.Title = title + " — " + page.Name
	page.Description = "Answer your invitation."
	page.JSONLD = publicJSONLD(map[string]any{"@context": "https://schema.org", "@type": "WebPage", "name": page.Title})
	page.Token = token
	page.FormURL = "/rsvp/" + token
	page.EventURL = "/rsvp/" + token + "/event"
	return page
}

// rsvpOpen verifies the token and loads the page data. It writes the
// not-valid or expired page itself and returns nil when the caller should
// stop.
func (h publicHandler) rsvpOpen(w http.ResponseWriter, r *http.Request) (string, *rsvpView) {
	rsvpHeaders(w)
	token := r.PathValue("token")
	invitation, err := h.rsvp.verify(r.Context(), token)
	if err != nil {
		page := h.rsvpBase(r, "", "Link not valid")
		page.Error = ErrRSVPLink.Error() + ". Ask the host for a new one."
		status := http.StatusNotFound
		if errors.Is(err, errRSVPExpired) {
			page.Title = "Link expired — " + page.Name
			page.Error = errRSVPExpired.Error() + ". Ask the host for a new one."
			status = http.StatusGone
		}
		renderPublicStatus(w, "rsvpinvalid", page, status)
		return "", nil
	}
	view, err := loadRSVPView(r.Context(), h.db, invitation)
	if err != nil {
		log.Printf("public: RSVP read failed")
		publicError(w)
		return "", nil
	}
	if view == nil {
		page := h.rsvpBase(r, "", "Link not valid")
		page.Error = ErrRSVPLink.Error() + ". Ask the host for a new one."
		renderPublicStatus(w, "rsvpinvalid", page, http.StatusNotFound)
		return "", nil
	}
	return token, view
}

func (h publicHandler) rsvpForm(w http.ResponseWriter, r *http.Request) {
	token, view := h.rsvpOpen(w, r)
	if view == nil {
		return
	}
	h.renderRSVP(w, r, token, view, r.URL.Query().Get("saved") == "1", "", http.StatusOK)
}

func (h publicHandler) renderRSVP(w http.ResponseWriter, r *http.Request, token string, view *rsvpView, saved bool, message string, status int) {
	diets, err := loadRSVPDiets(r.Context(), h.db, view.Dietary)
	if err != nil {
		log.Printf("public: RSVP dietary read failed")
		publicError(w)
		return
	}
	page := h.rsvpBase(r, token, "Your invitation to "+view.EventName)
	page.View, page.Diets, page.Saved, page.Error = view, diets, saved, message
	renderPublicStatus(w, "rsvp", page, status)
}

// rsvpSubmit saves the guest's answer. A dietary need marked as health data,
// or an allergy note, is saved only with consent; without it nothing is
// saved and the page asks again.
func (h publicHandler) rsvpSubmit(w http.ResponseWriter, r *http.Request) {
	// Cross-origin posts are refused by securityHeaders before this runs.
	token, view := h.rsvpOpen(w, r)
	if view == nil {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, rsvpFormLimit)
	if err := r.ParseForm(); err != nil {
		h.renderRSVP(w, r, token, view, false, "The form could not be read. Try again.", http.StatusBadRequest)
		return
	}
	form := r.PostForm
	revision, err := strconv.ParseInt(form.Get("revision"), 10, 64)
	if err != nil || revision <= 0 {
		h.renderRSVP(w, r, token, view, false, "The form could not be read. Reload the page and try again.", http.StatusBadRequest)
		return
	}
	response := form.Get("response")
	if response != "yes" && response != "no" && response != "maybe" {
		h.renderRSVP(w, r, token, view, false, "Choose yes, no or maybe.", http.StatusUnprocessableEntity)
		return
	}
	diets, err := loadRSVPDiets(r.Context(), h.db, "")
	if err != nil {
		publicError(w)
		return
	}
	dietary, needsConsent := strings.TrimSpace(form.Get("dietary")), false
	if dietary != "" {
		known := false
		for _, d := range diets {
			if d.ID == dietary {
				known, needsConsent = true, d.NeedsConsent
			}
		}
		if !known {
			h.renderRSVP(w, r, token, view, false, "Choose a dietary need from the list.", http.StatusUnprocessableEntity)
			return
		}
	}
	allergies := strings.TrimSpace(form.Get("allergies_note"))
	consent := form.Get("consent") == "yes"
	if (needsConsent || allergies != "") && !consent {
		h.renderRSVP(w, r, token, view, false, "Tick the consent box to share dietary or health details, or leave them out.", http.StatusUnprocessableEntity)
		return
	}
	plusOnes := strings.TrimSpace(form.Get("plus_ones"))
	if plusOnes == "" {
		plusOnes = "0"
	}
	if n, err := strconv.Atoi(plusOnes); err != nil || n < 0 {
		h.renderRSVP(w, r, token, view, false, "Plus-ones must be a whole number.", http.StatusUnprocessableEntity)
		return
	} else if allowed, err := strconv.Atoi(view.PlusAllowed); err == nil && n > allowed {
		h.renderRSVP(w, r, token, view, false, fmt.Sprintf("This invitation allows %d plus-one(s).", allowed), http.StatusUnprocessableEntity)
		return
	}
	text := func(s string) *athenav1.FieldValue {
		if s == "" {
			return &athenav1.FieldValue{Kind: &athenav1.FieldValue_NullValue{NullValue: true}}
		}
		return &athenav1.FieldValue{Kind: &athenav1.FieldValue_StringValue{StringValue: s}}
	}
	flag := func(b bool) *athenav1.FieldValue {
		return &athenav1.FieldValue{Kind: &athenav1.FieldValue_BoolValue{BoolValue: b}}
	}
	today := time.Now().UTC().Format(time.DateOnly)
	parking := form.Get("needs_parking") == "yes"
	values := map[string]*athenav1.FieldValue{
		"response": text(response), "plus_ones": text(plusOnes), "dietary": text(dietary),
		"allergies_note": text(allergies), "needs_parking": flag(parking), "vehicle_registration": text(strings.TrimSpace(form.Get("vehicle_registration"))),
		"responded_on": text(today), "consent_given": flag(consent),
	}
	if consent {
		values["consent_on"] = text(today)
	} else {
		values["consent_on"] = text("")
	}
	ctx := context.WithValue(r.Context(), requestKey{}, requestInfo{id: newRequestID(), source: sourcePublic})
	_, err = h.records.UpdateRecord(ctx, &athenav1.UpdateRecordRequest{RecordTypeKey: "rsvp", Id: view.rsvpID, ExpectedRevision: revision, Values: values})
	if err != nil {
		message := "Your answer could not be saved. Try again."
		switch connect.CodeOf(err) {
		case connect.CodeAborted:
			message = "This answer changed since you opened the page. Reload it and answer again."
		case connect.CodeFailedPrecondition, connect.CodeInvalidArgument:
			message = connectMessage(err)
		default:
			log.Printf("public: RSVP save failed (%s)", connect.CodeOf(err))
		}
		fresh, readErr := loadRSVPView(r.Context(), h.db, view.invitation)
		if readErr != nil || fresh == nil {
			publicError(w)
			return
		}
		// Keep what the guest typed, against the current revision only
		// when nothing changed underneath.
		if fresh.revision == view.revision {
			fresh.Response, fresh.PlusOnes, fresh.Dietary, fresh.Allergies, fresh.Parking, fresh.Vehicle, fresh.Consent =
				response, plusOnes, dietary, allergies, parking, form.Get("vehicle_registration"), consent
		}
		h.renderRSVP(w, r, token, fresh, false, message, http.StatusUnprocessableEntity)
		return
	}
	http.Redirect(w, r, "/rsvp/"+token+"?saved=1", http.StatusSeeOther)
}

// rsvpEvent shows the event; the schedule only when the answer is yes.
func (h publicHandler) rsvpEvent(w http.ResponseWriter, r *http.Request) {
	token, view := h.rsvpOpen(w, r)
	if view == nil {
		return
	}
	page := h.rsvpBase(r, token, view.EventName)
	page.View = view
	if view.Response == "yes" {
		schedule, err := loadRSVPSchedule(r.Context(), h.db, view.eventID)
		if err != nil {
			log.Printf("public: RSVP schedule read failed")
			publicError(w)
			return
		}
		page.Schedule, page.ShowsPlan = schedule, true
	}
	renderPublicStatus(w, "rsvpevent", page, http.StatusOK)
}

// renderPublicStatus is renderPublic with a status code.
func renderPublicStatus(w http.ResponseWriter, page string, data any, status int) {
	t, ok := publicPageTemplates[page]
	if !ok {
		publicError(w)
		return
	}
	var body strings.Builder
	if err := t.ExecuteTemplate(&body, "layout", data); err != nil {
		log.Printf("public: render %s failed", page)
		publicError(w)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body.String()))
}
