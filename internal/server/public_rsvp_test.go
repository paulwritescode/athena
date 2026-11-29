package server

import (
	"context"
	"crypto/rand"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	athenav1 "athena-erp/gen/athena/v1"
	"athena-erp/internal/secrets"
)

type rsvpFixture struct {
	db         *sql.DB
	mux        *http.ServeMux
	ws         *Workspace
	provider   *secrets.FileProvider
	invitation string
	other      string
	rsvp       string
	health     string
	plain      string
}

func newRSVPFixture(t *testing.T) *rsvpFixture {
	t.Helper()
	types, records := newServices(t)
	db := types.db
	ctx := context.Background()
	for _, rt := range []*athenav1.RecordType{
		{Key: "venue", Label: "Venue", Kind: "master", Fields: []*athenav1.RecordTypeField{{Key: "name", Label: "Name", Type: "Text"}}},
		{Key: "event", Label: "Event", Kind: "document", Class: "non_posting", Fields: []*athenav1.RecordTypeField{
			{Key: "name", Label: "Name", Type: "Text"}, {Key: "venue", Label: "Venue", Type: "Link", TargetRecordTypeKey: "venue"}, {Key: "start_date", Label: "Start", Type: "Date"},
		}},
		{Key: "event_schedule_item", Label: "Schedule", Kind: "child", ParentRecordTypeKey: "event", Fields: []*athenav1.RecordTypeField{
			{Key: "start_time", Label: "Time", Type: "Text"}, {Key: "title", Label: "Title", Type: "Text"}, {Key: "details", Label: "Details", Type: "Long text"}, {Key: "location", Label: "Location", Type: "Text"},
		}},
		{Key: "guest", Label: "Guest", Kind: "master", Fields: []*athenav1.RecordTypeField{{Key: "full_name", Label: "Name", Type: "Text"}}},
		{Key: "invitation", Label: "Invitation", Kind: "document", Class: "non_posting", Fields: []*athenav1.RecordTypeField{
			{Key: "guest", Label: "Guest", Type: "Link", TargetRecordTypeKey: "guest"}, {Key: "event", Label: "Event", Type: "Link", TargetRecordTypeKey: "event"}, {Key: "plus_ones_allowed", Label: "Plus", Type: "Number"},
		}},
		{Key: "dietary_requirement", Label: "Diet", Kind: "master", Fields: []*athenav1.RecordTypeField{{Key: "name", Label: "Name", Type: "Text"}, {Key: "needs_consent", Label: "Needs consent", Type: "Checkbox"}}},
		{Key: "rsvp", Label: "RSVP", Kind: "document", Class: "non_posting", Fields: []*athenav1.RecordTypeField{
			{Key: "invitation", Label: "Invitation", Type: "Link", TargetRecordTypeKey: "invitation"},
			{Key: "response", Label: "Response", Type: "Enum", EnumValues: []*athenav1.EnumValue{{Value: "invited", Label: "Invited"}, {Value: "yes", Label: "Yes"}, {Value: "no", Label: "No"}, {Value: "maybe", Label: "Maybe"}}},
			{Key: "plus_ones", Label: "Plus-ones", Type: "Number"}, {Key: "dietary", Label: "Diet", Type: "Link", TargetRecordTypeKey: "dietary_requirement"},
			{Key: "allergies_note", Label: "Allergies", Type: "Long text"}, {Key: "needs_parking", Label: "Parking", Type: "Checkbox"},
			{Key: "vehicle_registration", Label: "Vehicle", Type: "Text"}, {Key: "responded_on", Label: "Responded", Type: "Date"},
			{Key: "consent_given", Label: "Consent", Type: "Checkbox"}, {Key: "consent_on", Label: "Consent on", Type: "Date"},
		}},
	} {
		mustSave(t, types, rt)
	}
	mk := func(key string, values map[string]*athenav1.FieldValue) string {
		rec, err := create(t, records, key, values)
		if err != nil {
			t.Fatalf("create %s: %v", key, err)
		}
		return rec.GetId()
	}
	venue := mk("venue", map[string]*athenav1.FieldValue{"name": text("Karen Hills Gardens")})
	start := time.Now().UTC().AddDate(0, 0, 10).Format(time.DateOnly)
	event := mk("event", map[string]*athenav1.FieldValue{"name": text("Garden Reception"), "venue": text(venue), "start_date": text(start)})
	if _, err := records.CreateRecord(ctx, &athenav1.CreateRecordRequest{RecordTypeKey: "event_schedule_item", ParentId: event, Values: map[string]*athenav1.FieldValue{"start_time": text("13:30"), "title": text("Lunch is served")}}); err != nil {
		t.Fatal(err)
	}
	f := &rsvpFixture{db: db}
	f.health = mk("dietary_requirement", map[string]*athenav1.FieldValue{"name": text("Nut allergy"), "needs_consent": {Kind: &athenav1.FieldValue_BoolValue{BoolValue: true}}})
	f.plain = mk("dietary_requirement", map[string]*athenav1.FieldValue{"name": text("No special requirement")})
	guest := mk("guest", map[string]*athenav1.FieldValue{"full_name": text("Neema Kariuki")})
	other := mk("guest", map[string]*athenav1.FieldValue{"full_name": text("Baraka Owino")})
	f.invitation = mk("invitation", map[string]*athenav1.FieldValue{"guest": text(guest), "event": text(event), "plus_ones_allowed": text("1")})
	f.other = mk("invitation", map[string]*athenav1.FieldValue{"guest": text(other), "event": text(event), "plus_ones_allowed": text("0")})
	f.rsvp = mk("rsvp", map[string]*athenav1.FieldValue{"invitation": text(f.invitation), "response": text("invited")})
	mk("rsvp", map[string]*athenav1.FieldValue{"invitation": text(f.other), "response": text("invited")})

	keyDir := t.TempDir()
	f.provider = secrets.NewFileProvider(keyDir)
	if _, err := secrets.SaveRef(ctx, db, rsvpKeyName, "file", rsvpKeyName); err != nil {
		t.Fatal(err)
	}
	f.rotate(t)
	t.Setenv(secretsDirEnv, keyDir)
	f.ws = &Workspace{ID: "0199aaaa-0000-7000-8000-000000000001", Name: "Circle Space", Slug: "circle_space"}
	f.mux = http.NewServeMux()
	mountPublic(f.mux, f.ws, db)
	return f
}

func (f *rsvpFixture) rotate(t *testing.T) {
	t.Helper()
	material := make([]byte, 32)
	if _, err := rand.Read(material); err != nil {
		t.Fatal(err)
	}
	if _, err := secrets.Rotate(context.Background(), f.db, f.provider, rsvpKeyName, material); err != nil {
		t.Fatal(err)
	}
}

func (f *rsvpFixture) signer(workspaceID string) rsvpSigner {
	return rsvpSigner{db: f.db, provider: f.provider, workspaceID: workspaceID, now: time.Now}
}

func (f *rsvpFixture) token(t *testing.T, invitation string) string {
	t.Helper()
	tok, err := f.signer(f.ws.ID).sign(context.Background(), invitation, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func (f *rsvpFixture) do(method, target string, form url.Values, origin string) *httptest.ResponseRecorder {
	var req *http.Request
	if form != nil {
		req = httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req = httptest.NewRequest(method, target, nil)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	securityHeaders(f.mux).ServeHTTP(rec, req)
	return rec
}

func (f *rsvpFixture) revision(t *testing.T) int64 {
	t.Helper()
	var rev int64
	if err := f.db.QueryRow(`SELECT revision FROM p_workspace__rsvp WHERE id = ?`, f.rsvp).Scan(&rev); err != nil {
		t.Fatal(err)
	}
	return rev
}

func TestRSVPLinkOpensOnlyWithAValidSignature(t *testing.T) {
	f := newRSVPFixture(t)
	tok := f.token(t, f.invitation)
	ok := f.do(http.MethodGet, "/rsvp/"+tok, nil, "")
	if ok.Code != http.StatusOK || !strings.Contains(ok.Body.String(), "Neema Kariuki") || !strings.Contains(ok.Body.String(), `name="robots" content="noindex, nofollow"`) {
		t.Fatalf("valid link: %d %s", ok.Code, ok.Body.String())
	}
	for header, want := range map[string]string{"Cache-Control": "no-store", "Referrer-Policy": "same-origin", "X-Robots-Tag": "noindex, nofollow"} {
		if got := ok.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	if strings.Contains(ok.Body.String(), "Baraka Owino") {
		t.Fatal("one invitation's page shows another guest")
	}
	parts := strings.Split(tok, ".")
	flipped := []byte(parts[3])
	if flipped[0] == 'A' {
		flipped[0] = 'B'
	} else {
		flipped[0] = 'A'
	}
	foreign, err := f.signer("another-workspace").sign(context.Background(), f.invitation, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"other invitation, same MAC": strings.Join([]string{parts[0], f.other, parts[2], parts[3]}, "."),
		"later expiry, same MAC":     strings.Join([]string{parts[0], parts[1], "9999999999", parts[3]}, "."),
		"changed MAC":                strings.Join([]string{parts[0], parts[1], parts[2], string(flipped)}, "."),
		"unknown key version":        strings.Join([]string{"v9", parts[1], parts[2], parts[3]}, "."),
		"another Workspace's link":   foreign,
		"garbage":                    "not-a-token",
	}
	for name, bad := range cases {
		res := f.do(http.MethodGet, "/rsvp/"+bad, nil, "")
		if res.Code != http.StatusNotFound || strings.Contains(res.Body.String(), "Neema") {
			t.Errorf("%s: %d", name, res.Code)
		}
	}
	// Expired: a correct MAC over a past instant.
	key, err := secrets.KeyForVersion(context.Background(), f.db, f.provider, rsvpKeyName, 1)
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Minute).UTC().Truncate(time.Second)
	expired := rsvpToken{version: 1, invitation: f.invitation, expires: past, mac: rsvpMAC(key, f.ws.ID, f.invitation, past)}.String()
	if res := f.do(http.MethodGet, "/rsvp/"+expired, nil, ""); res.Code != http.StatusGone || !strings.Contains(res.Body.String(), "expired") {
		t.Fatalf("expired link: %d", res.Code)
	}
	// Rotation keeps old links working; revocation stops them.
	f.rotate(t)
	if res := f.do(http.MethodGet, "/rsvp/"+tok, nil, ""); res.Code != http.StatusOK {
		t.Fatalf("a retired key version must still verify: %d", res.Code)
	}
	if err := secrets.SetVersionStatus(context.Background(), f.db, rsvpKeyName, 1, secrets.VersionRevoked); err != nil {
		t.Fatal(err)
	}
	if res := f.do(http.MethodGet, "/rsvp/"+tok, nil, ""); res.Code != http.StatusNotFound {
		t.Fatalf("a revoked key version must refuse: %d", res.Code)
	}
}

func TestRSVPAsksConsentAndRefusesReplay(t *testing.T) {
	f := newRSVPFixture(t)
	tok := f.token(t, f.invitation)
	answer := url.Values{"revision": {"1"}, "response": {"yes"}, "plus_ones": {"1"}, "dietary": {f.health}, "allergies_note": {"Carries an auto-injector."}}
	res := f.do(http.MethodPost, "/rsvp/"+tok, answer, "")
	if res.Code != http.StatusUnprocessableEntity || !strings.Contains(res.Body.String(), "consent box") || f.revision(t) != 1 {
		t.Fatalf("no consent: %d, revision %d", res.Code, f.revision(t))
	}
	if res := f.do(http.MethodPost, "/rsvp/"+tok, answer, "http://evil.example"); res.Code != http.StatusForbidden {
		t.Fatalf("cross-origin post: %d", res.Code)
	}
	answer.Set("plus_ones", "2")
	answer.Set("consent", "yes")
	if res := f.do(http.MethodPost, "/rsvp/"+tok, answer, ""); res.Code != http.StatusUnprocessableEntity || !strings.Contains(res.Body.String(), "allows 1") {
		t.Fatalf("too many plus-ones: %d", res.Code)
	}
	answer.Set("plus_ones", "1")
	res = f.do(http.MethodPost, "/rsvp/"+tok, answer, "http://example.com")
	if res.Code != http.StatusSeeOther {
		t.Fatalf("save: %d %s", res.Code, res.Body.String())
	}
	var response, by string
	var consent bool
	var consentOn sql.NullTime
	if err := f.db.QueryRow(`SELECT response, consent_given, consent_on, modified_by FROM p_workspace__rsvp WHERE id = ?`, f.rsvp).Scan(&response, &consent, &consentOn, &by); err != nil {
		t.Fatal(err)
	}
	if response != "yes" || !consent || !consentOn.Valid || by != publicLinkActor {
		t.Fatalf("saved = %s consent %v on %v by %q", response, consent, consentOn, by)
	}
	// The same post again carries the revision the page showed: refused.
	if res := f.do(http.MethodPost, "/rsvp/"+tok, answer, ""); res.Code != http.StatusUnprocessableEntity || !strings.Contains(res.Body.String(), "changed since you opened") {
		t.Fatalf("replay: %d", res.Code)
	}
	if f.revision(t) != 2 {
		t.Fatalf("revision = %d after a replay, want 2", f.revision(t))
	}
	// The other guest's RSVP is untouched.
	var otherResponse string
	if err := f.db.QueryRow(`SELECT r.response FROM p_workspace__rsvp r WHERE r.invitation = ?`, f.other).Scan(&otherResponse); err != nil || otherResponse != "invited" {
		t.Fatalf("other RSVP = %q, %v", otherResponse, err)
	}
	// A plain dietary answer needs no consent.
	plain := url.Values{"revision": {"2"}, "response": {"yes"}, "dietary": {f.plain}}
	if res := f.do(http.MethodPost, "/rsvp/"+tok, plain, ""); res.Code != http.StatusSeeOther {
		t.Fatalf("plain diet: %d %s", res.Code, res.Body.String())
	}
}

func TestRSVPEventPageShowsTheScheduleOnlyAfterYes(t *testing.T) {
	f := newRSVPFixture(t)
	tok := f.token(t, f.invitation)
	before := f.do(http.MethodGet, "/rsvp/"+tok+"/event", nil, "")
	if before.Code != http.StatusOK || strings.Contains(before.Body.String(), "Lunch is served") || !strings.Contains(before.Body.String(), "guests who have said yes") {
		t.Fatalf("before yes: %d %s", before.Code, before.Body.String())
	}
	if res := f.do(http.MethodPost, "/rsvp/"+tok, url.Values{"revision": {"1"}, "response": {"yes"}, "dietary": {f.plain}}, ""); res.Code != http.StatusSeeOther {
		t.Fatalf("answer yes: %d", res.Code)
	}
	after := f.do(http.MethodGet, "/rsvp/"+tok+"/event", nil, "")
	if !strings.Contains(after.Body.String(), "Lunch is served") {
		t.Fatalf("after yes the schedule must show: %s", after.Body.String())
	}
	robots := f.do(http.MethodGet, "/robots.txt", nil, "")
	if !strings.Contains(robots.Body.String(), "Disallow: /rsvp/") {
		t.Fatalf("robots: %s", robots.Body.String())
	}
}

func TestRSVPLinkIssuance(t *testing.T) {
	f := newRSVPFixture(t)
	k := &Kernel{db: f.db, workspaceID: f.ws.ID}
	ctx := context.Background()
	path, until, err := k.RSVPLink(ctx, f.provider, f.invitation, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC().AddDate(0, 0, 10).Format(time.DateOnly)
	if until.Format(time.DateOnly) != start || until.Format("15:04:05") != "23:59:59" {
		t.Fatalf("default expiry %s, want the end of %s", until, start)
	}
	if res := f.do(http.MethodGet, path, nil, ""); res.Code != http.StatusOK {
		t.Fatalf("issued link: %d", res.Code)
	}
	if _, _, err := k.RSVPLink(ctx, f.provider, f.invitation, time.Now().AddDate(0, 0, 30)); err == nil || !strings.Contains(err.Error(), "end of the event's start day") {
		t.Fatalf("an expiry after the event must refuse: %v", err)
	}
	if _, _, err := k.RSVPLink(ctx, f.provider, "01a00000-0000-7000-8000-000000000000", time.Time{}); err == nil {
		t.Fatal("an unknown invitation must refuse")
	}
}
