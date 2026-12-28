package permits

import (
	"encoding/json"
	"strings"
	"testing"
)

func day(s string) Date { return MustParseDate(s) }

func TestThePrintedEndDateOfAnFSSAILicenceFollowsTheRuleOfItsDay(t *testing.T) {
	cases := []struct {
		name, issued, expires, asOf string
		want                        Level
	}{
		{"old rule, last day: ran out the day before the change", "2025-03-10", "2026-03-09", "2026-12-22", LevelExpired},
		{"new rule, first day: still running when the rule changed", "2025-03-11", "2026-03-10", "2026-12-22", LevelCheck},
		{"asked about the day before the change", "2024-01-01", "2026-03-01", "2026-03-09", LevelExpired},
		{"ran out in October 2026", "2025-10-02", "2026-10-01", "2026-12-22", LevelCheck},
		{"printed date itself", "2025-12-23", "2026-12-22", "2026-12-22", LevelUrgent},
		{"printed date ahead", "2023-08-15", "2028-08-14", "2026-12-22", LevelOK},
		{"no end date, issued the day before they stopped printing one", "2026-03-31", "", "2026-12-22", LevelUnknown},
		{"no end date, issued the first day without one", "2026-04-01", "", "2026-12-22", LevelNoExpiry},
		{"no dates at all is not a yes", "", "", "2026-12-22", LevelUnknown},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := Permit{Kind: KindFSSAI, Blocks: true, IssuedOn: day2(c.issued), ExpiresOn: day2(c.expires)}
			got := StatusFor(p, day(c.asOf), DefaultTiers())
			if got.Level != c.want {
				t.Errorf("level = %s (%s), want %s", got.Level, got.Label, c.want)
			}
			if c.want == LevelCheck && strings.Contains(got.Label, "expired") {
				t.Errorf("label %q calls it expired", got.Label)
			}
		})
	}
}

func day2(s string) Date {
	if s == "" {
		return Date{}
	}
	return day(s)
}

func TestAConsentPrintedDateFollowsTheRuleOfItsDay(t *testing.T) {
	for expires, want := range map[string]Level{"2026-01-26": LevelExpired, "2026-01-27": LevelCheck} {
		p := Permit{Kind: KindPollutionNOC, ExpiresOn: day(expires)}
		if got := StatusFor(p, day("2026-12-22"), DefaultTiers()); got.Level != want {
			t.Errorf("printed %s: level = %s, want %s", expires, got.Level, want)
		}
	}
	// With no end date typed, the issue date picks the rule.
	for issued, want := range map[string]Level{"2026-01-26": LevelUnknown, "2026-01-27": LevelNoExpiry} {
		p := Permit{Kind: KindPollutionNOC, IssuedOn: day(issued)}
		if got := StatusFor(p, day("2026-12-22"), DefaultTiers()); got.Level != want {
			t.Errorf("issued %s, no end date: level = %s, want %s", issued, got.Level, want)
		}
		if _, ok, _ := ExpiryFor(KindPollutionNOC, 0, day(issued)); ok {
			t.Errorf("issued %s: a consent end date was invented", issued)
		}
	}
	// A consent saved by the old version with no end date and an issue date
	// from the new rule is already read as not expiring, so it is not asked about.
	r := New()
	r.Permits = []Permit{{Kind: KindPollutionNOC, Label: "Consent", IssuedOn: day("2026-02-01")}}
	if n := r.LawNotices(); len(n) != 0 {
		t.Errorf("asked about a consent that already reads as not expiring: %+v", n)
	}
}

func TestAPassedPrintedDateIsNeitherYesNorNo(t *testing.T) {
	r := New()
	r.Permits = []Permit{{Kind: KindFSSAI, Label: "FSSAI licence", Blocks: true, ExpiresOn: day("2026-10-01")}}
	v := r.CanTradeToday(day("2026-12-22"))
	if v.CanTrade || !v.ToCheck || !strings.HasPrefix(v.Headline, "Cannot say yet.") {
		t.Fatalf("verdict = %+v", v)
	}
	r.Permits = append(r.Permits, Permit{Kind: KindTradeLicence, Label: "Trade licence", Blocks: true, ExpiresOn: day("2026-03-31")})
	v = r.CanTradeToday(day("2026-12-22"))
	if v.ToCheck || !strings.HasPrefix(v.Headline, "No. On 2026-12-22, 1 permit is out of order: Trade licence. Also check") {
		t.Fatalf("headline = %q", v.Headline)
	}
	r.Permits = r.Permits[:1]
	r.Permits[0].ExpiresOn = day("2026-03-09")
	if v = r.CanTradeToday(day("2026-12-22")); v.CanTrade || v.ToCheck {
		t.Fatalf("a licence that ran out under the old rule reads %+v", v)
	}
}

func TestAMissedFSSAIFeeOrReturnStopsTradingFromTheChange(t *testing.T) {
	for _, kind := range []Kind{KindFSSAIFee, KindFSSAIReturn} {
		r := New()
		r.Permits = []Permit{{Kind: kind, Label: "duty", Blocks: true, ExpiresOn: day("2026-01-31")}}
		if v := r.CanTradeToday(day("2026-03-09")); !v.CanTrade {
			t.Errorf("%s: before 10 March 2026 a missed one did not suspend a licence: %q", kind, v.Headline)
		}
		// Missed before the rule existed: not called suspended, and not a yes.
		for _, due := range []string{"2026-01-31", "2026-03-09"} {
			r.Permits[0].ExpiresOn = day(due)
			v := r.CanTradeToday(day("2026-03-10"))
			if v.CanTrade || !v.ToCheck || v.Blockers[0].Reason != ReasonCheck || strings.Contains(v.Blockers[0].Says, "deemed suspended") {
				t.Errorf("%s due %s, asked on 10 March 2026: %+v", kind, due, v)
			}
		}
		// Due on the day the rule began, and missed: suspended.
		r.Permits[0].ExpiresOn = day("2026-03-10")
		v := r.CanTradeToday(day("2026-03-11"))
		if v.CanTrade || v.ToCheck || v.Blockers[0].Reason != ReasonOverdue || !strings.Contains(v.Blockers[0].Says, "suspended") {
			t.Errorf("%s due 10 March 2026, asked on 11 March: %+v", kind, v)
		}
		r.Permits[0].ExpiresOn = day("2027-05-31")
		if v := r.CanTradeToday(day("2027-05-31")); !v.CanTrade {
			t.Errorf("%s: the due date itself is still in time", kind)
		}
		if v := r.CanTradeToday(day("2027-06-01")); v.CanTrade {
			t.Errorf("%s: the day after the due date is late", kind)
		}
	}
}

func TestExpiryForFollowsTheRules(t *testing.T) {
	cases := []struct {
		kind         Kind
		months       int
		issued, want string
	}{
		{KindFSSAIReturn, 12, "2026-03-31", "2026-05-31"}, // a late one for the year before
		{KindFSSAIReturn, 12, "2026-04-01", "2027-05-31"},
		{KindFSSAIReturn, 12, "2026-05-31", "2027-05-31"},
		{KindFSSAIReturn, 12, "2026-07-10", "2027-05-31"},
		{KindFSSAI, 12, "2026-03-31", "2027-03-30"},
		{KindFSSAI, 12, "2026-04-01", ""},
		{KindLegalMetrology, MetrologyMonths, "2026-06-01", "2027-05-31"},
		{KindLegalMetrology, MetrologyMonthsWeights, "2026-06-01", "2028-05-31"},
		{KindLegalMetrology, MetrologyMonthsStorageTank, "2026-06-01", "2031-05-31"},
	}
	// The return's next due date says which year it took the filing to cover.
	if _, _, note := ExpiryFor(KindFSSAIReturn, 12, day("2026-04-10")); !strings.Contains(note, "year that ended on 31 March 2026") {
		t.Errorf("note = %q", note)
	}
	for _, c := range cases {
		got, ok, note := ExpiryFor(c.kind, c.months, day(c.issued))
		if got.String() != c.want || ok != (c.want != "") {
			t.Errorf("%s, %d months from %s = %q (%s), want %q", c.kind, c.months, c.issued, got, note, c.want)
		}
	}
}

// What the version published before December 2026 wrote, shortened.
const savedBefore = `{"permits":[
 {"kind":"fssai-licence","jurisdiction":"IN","label":"FSSAI licence or registration","authority":"Food Safety and Standards Authority of India — filed and renewed on FoSCoS","number":"100","issuedOn":"2025-10-02","expiresOn":"2026-10-01","blocks":true,"validityMonths":12,"leadDays":30,"notes":"mine",
  "checklist":[{"text":"Water analysis","done":true},{"text":"Pay the renewal fee for the number of years you want, and save both the receipt and the new licence","done":true}]},
 {"kind":"fssai-licence","site":"New","jurisdiction":"IN","label":"FSSAI licence or registration","issuedOn":"2026-05-01","expiresOn":"2027-04-30","blocks":true,"validityMonths":12,"leadDays":30,"notes":"mine","checklist":[]},
 {"kind":"legal-metrology","jurisdiction":"IN","label":"Scales","issuedOn":"2026-02-01","expiresOn":"2027-01-31","validityMonths":12},
 {"kind":"pollution-consent","jurisdiction":"IN","label":"Consent","expiresOn":"2030-06-30","leadDays":60},
 {"kind":"eating-house-licence","jurisdiction":"IN","label":"Police licence","expiresOn":"2026-12-31","validityMonths":12},
 {"kind":"barangay-clearance","jurisdiction":"PH","label":"Barangay","authority":"The barangay where the business operates","expiresOn":"2026-12-31","validityMonths":12,
  "checklist":[{"text":"Last year's barangay clearance","done":true},{"text":"The barangay's own application form, filled in","done":false},{"text":"Pay the barangay fee and keep the receipt — the city hall will ask for it","done":false}]},
 {"kind":"bir-registration","jurisdiction":"PH","label":"BIR","noExpiry":true,"checklist":[{"text":"Keep the books of accounts registered and the authority to print receipts current","done":true}]},
 {"kind":"gst-registration","jurisdiction":"IN","label":"GST","noExpiry":true}]}`

func loadBefore(t *testing.T) *Register {
	t.Helper()
	r := New()
	if err := json.Unmarshal([]byte(savedBefore), r); err != nil {
		t.Fatal(err)
	}
	r.Normalise()
	return r
}

func TestSavedRowsAreNamedAndNotChangedUntilTheOwnerAnswers(t *testing.T) {
	r := loadBefore(t)
	before, _ := json.Marshal(r)
	notices := r.LawNotices()
	if len(notices) != 7 {
		t.Fatalf("%d notices, want 7 (every row but GST): %+v", len(notices), notices)
	}
	for _, n := range notices {
		if n.Says == "" || n.Source == "" || n.Take == "" || n.Keep == "" || (n.Since.Zero() && n.ID != noticeMetrology) {
			t.Errorf("incomplete notice: %+v", n)
		}
	}
	if after, _ := json.Marshal(r); string(after) != string(before) {
		t.Error("listing the notices changed the register")
	}
	for _, n := range notices {
		if err := r.AnswerLawNotice(n.ID, n.Kind, n.Site, false); err != nil {
			t.Fatal(err)
		}
	}
	if left := r.LawNotices(); len(left) != 0 {
		t.Errorf("still asked after keeping: %+v", left)
	}
	for i := range r.Permits {
		r.Permits[i].NoticesAnswered = nil
	}
	if after, _ := json.Marshal(r); string(after) != string(before) {
		t.Error("keeping a row changed it")
	}
}

func TestTakingTheNewRule(t *testing.T) {
	r := loadBefore(t)
	for _, n := range r.LawNotices() {
		if err := r.AnswerLawNotice(n.ID, n.Kind, n.Site, true); err != nil {
			t.Fatal(err)
		}
		if err := r.AnswerLawNotice(n.ID, n.Kind, n.Site, true); err == nil {
			t.Errorf("%s was applied twice", n.ID)
		}
	}
	if left := r.LawNotices(); len(left) != 0 {
		t.Errorf("still asked after taking: %+v", left)
	}
	get := func(kind Kind, site string) Permit {
		p, ok := r.Find(kind, site)
		if !ok {
			t.Fatalf("no %s at %q", kind, site)
		}
		return p
	}
	old := get(KindFSSAI, "")
	if old.ExpiresOn != day("2026-10-01") || old.NoExpiry || old.ValidityMonths != 0 || old.Notes != "mine" {
		t.Errorf("the older licence lost a date it prints: %+v", old)
	}
	if old.Authority != newFSSAIAuthority {
		t.Errorf("the taken row still reads %q", old.Authority)
	}
	if !old.Checklist[0].Done || old.Checklist[1] != (ChecklistItem{Text: newFSSAIFeeLine}) {
		t.Errorf("checklist = %+v", old.Checklist)
	}
	recent := get(KindFSSAI, "New")
	if !recent.NoExpiry || !recent.ExpiresOn.Zero() || !strings.Contains(recent.Notes, "2027-04-30") || !strings.Contains(recent.Notes, "mine") {
		t.Errorf("the new licence = %+v", recent)
	}
	get(KindFSSAIFee, "")
	get(KindFSSAIFee, "New")
	if p := get(KindLegalMetrology, ""); p.ValidityMonths != 24 || p.ExpiresOn != day("2028-01-31") {
		t.Errorf("weights = %+v", p)
	}
	if p := get(KindPollutionNOC, ""); !p.NoExpiry || !strings.Contains(p.Notes, "2030-06-30") {
		t.Errorf("consent = %+v", p)
	}
	if _, ok := r.Find(KindEatingHouse, ""); ok {
		t.Error("the Delhi row is still there")
	}
	b := get(KindBarangayClearance, "")
	if !strings.Contains(b.Authority, "city or town hall") || !b.Checklist[0].Done || b.Checklist[1].Text != newBarangayForm || b.Checklist[2].Text != newBarangayFee {
		t.Errorf("barangay = %+v", b)
	}
	if p := get(KindBIRRegistration, ""); p.Checklist[0].Text != newBIRInvoices {
		t.Errorf("BIR = %+v", p.Checklist)
	}
}

func TestADateFromTheCertificateIsNotRedated(t *testing.T) {
	r := New()
	r.Permits = []Permit{{Kind: KindLegalMetrology, Label: "Scales", IssuedOn: day("2026-02-01"), ExpiresOn: day("2027-03-15"), ValidityMonths: 12}}
	if err := r.AnswerLawNotice(noticeMetrology, KindLegalMetrology, "", true); err != nil {
		t.Fatal(err)
	}
	if got := r.Permits[0].ExpiresOn; got != day("2027-03-15") {
		t.Errorf("the date became %s", got)
	}
}

func TestARowAddedTodayRaisesNoNotice(t *testing.T) {
	r := New()
	for _, j := range []Jurisdiction{India, Philippines} {
		if _, err := r.AddJurisdictionPreset(j, ""); err != nil {
			t.Fatal(err)
		}
	}
	if n := r.LawNotices(); len(n) != 0 {
		t.Errorf("fresh presets raise %+v", n)
	}
}

func TestAnEditKeepsTheAnswer(t *testing.T) {
	r := loadBefore(t)
	if err := r.AnswerLawNotice(noticeMetrology, KindLegalMetrology, "", false); err != nil {
		t.Fatal(err)
	}
	p, _ := r.Find(KindLegalMetrology, "")
	p.NoticesAnswered, p.Number = nil, "S-1" // what the form sends
	if _, err := r.Put(p); err != nil {
		t.Fatal(err)
	}
	for _, n := range r.LawNotices() {
		if n.Kind == KindLegalMetrology {
			t.Error("the answer was lost in an edit")
		}
	}
}

func TestAnFSSAILicenceWithOnlyAnIssueDateIsAskedForItsEndDate(t *testing.T) {
	r := New()
	r.Permits = []Permit{{Kind: KindFSSAI, Label: "FSSAI licence", Blocks: true, IssuedOn: day("2026-03-31")}}
	v := r.CanTradeToday(day("2026-12-29"))
	if v.CanTrade || len(v.Blockers) != 1 || strings.Contains(v.Blockers[0].Says, "no dates") || !strings.Contains(v.Blockers[0].Says, "printed end date") {
		t.Errorf("verdict = %+v", v)
	}
}
