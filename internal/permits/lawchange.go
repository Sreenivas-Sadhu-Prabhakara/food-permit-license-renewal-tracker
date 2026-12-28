package permits

import (
	"fmt"
	"time"
)

// Rules that changed after rows were saved.
//
// A row keeps what the owner saved. Where a shipped figure or a line of text in
// it is out of date, the tool says so, names the rule and the day it changed,
// and offers one button. Nothing here runs unless the owner presses it.

// The notices, by id. An id answered on a row is kept in Permit.NoticesAnswered.
const (
	noticeFSSAIEndDate     = "fssai-end-date"
	noticeFSSAIRenewal     = "fssai-renewal"
	noticeMetrology        = "metrology-interval"
	noticeConsent          = "consent-end-date"
	noticeDelhiEatingHouse = "delhi-eating-house"
	noticeBarangay         = "barangay-at-city-hall"
	noticeBIRInvoices      = "bir-invoices"
)

const metrologyRule = "The interval is a central rule, the same in every state: rule 27(2) of the Legal Metrology (General) Rules, 2011. It is 24 months for weights, capacity and length measures, tapes, beam scales and counter machines, 60 months for storage tanks, and 12 months for everything else. Electronic scales are not named in the 24-month list, so we read them as 12 months."

// The lines that replaced a shipped line. The old wording stays beside the new
// one only so that a saved copy of it can be recognised.
const (
	newFSSAIAuthority    = "Food Safety and Standards Authority of India — applied for on FoSCoS"
	newFSSAIFeeLine      = "Write down the status and the annual fee due date FoSCoS shows for this licence: there is no renewal to file any more"
	newBarangayAuthority = "The barangay where the business operates, applied for at the city or town hall together with the business permit"
	newBarangayForm      = "The application form of the city or town hall, which covers the barangay clearance and the business permit together"
	newBarangayFee       = "Pay the barangay clearance fee at the city or town hall and keep the receipt"
	newBIRInvoices       = "Keep the books of accounts registered and the authority to print invoices current: an official receipt no longer supports a sale"
)

var replacedText = map[Kind]map[string]string{
	KindFSSAI: {
		"Food Safety and Standards Authority of India — filed and renewed on FoSCoS":                          newFSSAIAuthority,
		"Pay the renewal fee for the number of years you want, and save both the receipt and the new licence": newFSSAIFeeLine,
	},
	KindBarangayClearance: {
		"The barangay where the business operates":                                  newBarangayAuthority,
		"The barangay's own application form, filled in":                            newBarangayForm,
		"Pay the barangay fee and keep the receipt — the city hall will ask for it": newBarangayFee,
	},
	KindBIRRegistration: {
		"Keep the books of accounts registered and the authority to print receipts current": newBIRInvoices,
	},
}

// DoesNotExpire is whether a permit has no end date: the owner said so, or it is
// an FSSAI licence or a consent to operate issued since they stopped carrying one.
func (p Permit) DoesNotExpire() bool {
	return p.NoExpiry || (p.issuedWithoutEndDate() && p.ExpiresOn.Zero())
}

// issuedWithoutEndDate picks the rule by the issue date the owner typed.
func (p Permit) issuedWithoutEndDate() bool {
	if p.IssuedOn.Zero() {
		return false
	}
	switch p.Kind {
	case KindFSSAI:
		return !p.IssuedOn.Before(FSSAINoEndDateFrom)
	case KindPollutionNOC:
		return !p.IssuedOn.Before(ConsentValidUntilCancelledFrom)
	}
	return false
}

// suspendsFSSAI is a duty whose missed due date suspends the FSSAI licence.
func (p Permit) suspendsFSSAI() bool { return p.Kind == KindFSSAIFee || p.Kind == KindFSSAIReturn }

// StatusFor is StatusOf for a row, with the two things a bare date cannot know:
// whether the date is a due date, and whether passing it still ends the permit.
func StatusFor(p Permit, asOf Date, tiers Tiers) Status {
	s := StatusOf(p.ExpiresOn, asOf, p.DoesNotExpire(), tiers)
	if s.Level == LevelNoExpiry || s.Level == LevelUnknown {
		if s.Level == LevelUnknown && p.suspendsFSSAI() {
			s.Label = "no due date recorded"
		}
		return s
	}
	switch p.Kind {
	case KindFSSAIFee, KindFSSAIReturn, KindPollutionFee:
		if s.DaysLeft == 0 {
			s.Label = "due today"
		} else if s.DaysLeft < 0 {
			s.Label = plural(-s.DaysLeft, "day", "days") + " overdue"
		}
	case KindFSSAI, KindPollutionNOC:
		// A printed end date that ran out before the change ended the permit.
		// One that runs out after it does not: nor does it prove the permit is
		// in order, so the answer is to go and check.
		since := FSSAIValidUntilCancelledFrom
		if p.Kind == KindPollutionNOC {
			since = ConsentValidUntilCancelledFrom
		}
		if asOf.Before(since) || p.ExpiresOn.Before(since) {
			return s
		}
		if s.DaysLeft == 0 {
			s.Label = "printed date is today"
		} else if s.DaysLeft < 0 {
			s.Level, s.Colour = LevelCheck, "amber"
			s.Label = "check: printed date passed " + plural(-s.DaysLeft, "day", "days") + " ago"
		}
	}
	return s
}

// ExpiryFor works the date out from an issue date and a number of months, or
// says why it cannot. For the FSSAI annual return the issue date is the day the
// last one was filed.
func ExpiryFor(kind Kind, months int, issuedOn Date) (Date, bool, string) {
	if issuedOn.Zero() {
		return Date{}, false, "enter the issue date first"
	}
	if kind == KindFSSAIReturn {
		// Filed on or after 1 April, it covered the year that ended the day
		// before; the next one falls due in May of the following year.
		year := issuedOn.Year
		if issuedOn.Month >= time.April {
			year++
		}
		return NewDate(year, FSSAIReturnDueMonth, FSSAIReturnDueDay), true, fmt.Sprintf("taking the return filed on %s to be for the year that ended on 31 March %d (if it was for an earlier year, type the due date yourself)", issuedOn, year-1)
	}
	if (Permit{Kind: kind, IssuedOn: issuedOn}).issuedWithoutEndDate() {
		if kind == KindPollutionNOC {
			return Date{}, false, "a consent to operate granted on or after 27 January 2026 stays valid until cancelled — leave the date empty"
		}
		return Date{}, false, "an FSSAI licence or registration issued on or after 1 April 2026 has no expiry date — leave the date empty"
	}
	if months <= 0 {
		return Date{}, false, "this tool ships no validity period for this permit, because the period is set locally and varies — enter the date printed on the paper"
	}
	return ExpiryFrom(issuedOn, months), true, ""
}

// LawNotice is one saved row that still carries an old rule.
type LawNotice struct {
	ID    string `json:"id"`
	Kind  Kind   `json:"kind"`
	Site  string `json:"site"`
	Label string `json:"label"`
	// Since is the first day of the new rule, zero where the figure this tool
	// shipped was wrong from the start.
	Since  Date   `json:"since"`
	Says   string `json:"says"`
	Source string `json:"source"`
	Take   string `json:"take"`
	Keep   string `json:"keep"`
}

// LawNotices lists every saved row that a changed rule has overtaken and the
// owner has not answered about yet.
func (r *Register) LawNotices() []LawNotice {
	out := []LawNotice{}
	for _, p := range r.Permits {
		if n, ok := p.lawNotice(); ok {
			n.Kind, n.Site, n.Label = p.Kind, p.Site, p.Label
			out = append(out, n)
		}
	}
	return out
}

func (p Permit) lawNotice() (LawNotice, bool) {
	answered := func(id string) bool {
		for _, a := range p.NoticesAnswered {
			if a == id {
				return true
			}
		}
		return false
	}
	var n LawNotice
	switch p.Kind {
	case KindFSSAI:
		if p.issuedWithoutEndDate() && !p.ExpiresOn.Zero() && !answered(noticeFSSAIEndDate) {
			n = LawNotice{ID: noticeFSSAIEndDate, Since: FSSAINoEndDateFrom, Source: SourceFSSAIFAQ,
				Says: fmt.Sprintf("You saved %s as the end date of a licence issued on %s. A licence or registration issued on or after 1 April 2026 has no expiry date. What recurs is the annual fee.", p.ExpiresOn, p.IssuedOn),
				Take: "Mark it as not expiring and add a row for the annual fee",
				Keep: "Keep the date I saved"}
		} else if (p.ValidityMonths > 0 || p.hasReplacedText()) && !answered(noticeFSSAIRenewal) && !answered(noticeFSSAIEndDate) {
			n = LawNotice{ID: noticeFSSAIRenewal, Since: FSSAIValidUntilCancelledFrom, Source: SourceFSSAIRegulation,
				Says: "This row was saved when an FSSAI licence ran for a set number of months and was then renewed. Since 10 March 2026 it stays valid until it is suspended, cancelled or surrendered. What recurs is the annual fee, and for manufacturers, repackers, relabellers and importers the annual return: missing either suspends the licence. " +
					"Taking the new rule clears the validity in months, replaces the renewal line in the checklist and adds a row for the annual fee, which needs the due date FoSCoS shows. Every date you typed stays.",
				Take: "Take the new rule and add a row for the annual fee",
				Keep: "Keep it as it is"}
		}
	case KindLegalMetrology:
		if p.ValidityMonths == MetrologyMonths && !answered(noticeMetrology) {
			says := "You have 12 months saved. This tool used to give that for every instrument and said that states set it. " + metrologyRule
			if to, ok := p.metrologyRedated(); ok {
				says += fmt.Sprintf(" The date saved here, %s, is 12 months from the issue date; with 24 months it becomes %s. Check it against the certificate.", p.ExpiresOn, to)
			}
			n = LawNotice{ID: noticeMetrology, Source: SourceMetrology, Says: says,
				Take: "These are weights, measures or a beam scale: use 24 months",
				Keep: "Keep 12 months: electronic or other scale"}
		}
	case KindPollutionNOC:
		if !p.DoesNotExpire() && !answered(noticeConsent) {
			says := "This row is saved as a consent that runs out. Since 27 January 2026 a consent to operate stays valid until the Board cancels it. An order issued earlier may still print an end date."
			if !p.ExpiresOn.Zero() {
				says += fmt.Sprintf(" If you mark it as not expiring, the date you saved, %s, moves into the notes.", p.ExpiresOn)
			}
			n = LawNotice{ID: noticeConsent, Since: ConsentValidUntilCancelledFrom, Source: SourceConsent, Says: says,
				Take: "My order prints no end date: mark it as not expiring",
				Keep: "My order prints an end date: keep it"}
		}
	case KindEatingHouse:
		if !answered(noticeDelhiEatingHouse) {
			n = LawNotice{ID: noticeDelhiEatingHouse, Since: DelhiPoliceLicenceEnded, Source: SourceDelhiPolice,
				Says: "This tool named Delhi as a place where the police license eating houses. Since 28 June 2025 the Delhi Police no longer do: the local body (MCD, NDMC or the Cantonment Board) handles it. We did not check the other states, so ask your police commissionerate.",
				Take: "This premises is in Delhi: remove the row",
				Keep: "It is not in Delhi: keep the row"}
		}
	case KindBarangayClearance:
		if p.hasReplacedText() && !answered(noticeBarangay) {
			n = LawNotice{ID: noticeBarangay, Since: BarangayAtCityHallFrom, Source: SourceRA11032,
				Says: "This row sends you to the barangay to apply and pay. Under the Ease of Doing Business Act (Republic Act No. 11032, section 11(f)) the barangay clearance for a business is applied for, issued and paid for at the city or town hall, together with the business permit. The clearance itself is still needed.",
				Take: "Correct the office and the checklist",
				Keep: "Keep it as it is"}
		}
	case KindBIRRegistration:
		if p.hasReplacedText() && !answered(noticeBIRInvoices) {
			n = LawNotice{ID: noticeBIRInvoices, Since: BIRInvoicesFrom, Source: SourceRA11976,
				Says: "The checklist on this row speaks of the authority to print receipts. Under the Ease of Paying Taxes Act (Republic Act No. 11976) the invoice is the document for a sale of goods or services, and an official receipt no longer supports one.",
				Take: "Correct the checklist",
				Keep: "Keep it as it is"}
		}
	}
	return n, n.ID != ""
}

// AnswerLawNotice applies the new rule to one row, or records that the owner
// keeps what they have. It refuses an id that the row is not being asked about,
// so a page left open cannot apply one twice.
func (r *Register) AnswerLawNotice(id string, kind Kind, site string, take bool) error {
	target := Permit{Kind: kind, Site: site}
	target.canonicalise()
	for i := range r.Permits {
		p := &r.Permits[i]
		if p.key() != target.key() {
			continue
		}
		n, ok := p.lawNotice()
		if !ok || n.ID != id {
			break
		}
		p.NoticesAnswered = append(p.NoticesAnswered, id)
		if !take {
			return nil
		}
		p.replaceText()
		switch id {
		case noticeFSSAIEndDate, noticeFSSAIRenewal:
			p.ValidityMonths = 0
			if id == noticeFSSAIEndDate {
				p.dropEndDate()
			}
			_, err := r.AddPreset(KindFSSAIFee, p.Site)
			return err
		case noticeMetrology:
			if to, ok := p.metrologyRedated(); ok {
				p.ExpiresOn = to
			}
			p.ValidityMonths = MetrologyMonthsWeights
		case noticeConsent:
			p.dropEndDate()
		case noticeDelhiEatingHouse:
			r.Remove(kind, site)
		}
		return nil
	}
	return fmt.Errorf("that notice is no longer open — reload the page")
}

// metrologyRedated is the date the longer interval gives, where the saved one is
// exactly what twelve months gave.
func (p Permit) metrologyRedated() (Date, bool) {
	if p.ExpiresOn.Zero() || p.ExpiresOn != ExpiryFrom(p.IssuedOn, MetrologyMonths) {
		return Date{}, false
	}
	return ExpiryFrom(p.IssuedOn, MetrologyMonthsWeights), true
}

// dropEndDate marks a row as not expiring and keeps the date it had in the notes.
func (p *Permit) dropEndDate() {
	if !p.ExpiresOn.Zero() {
		p.Notes = clip("End date saved before the rule changed: " + p.ExpiresOn.String() + ". " + p.Notes)
	}
	p.NoExpiry, p.ExpiresOn = true, Date{}
}

func (p Permit) hasReplacedText() bool {
	replaced := replacedText[p.Kind]
	if _, old := replaced[p.Authority]; old {
		return true
	}
	for _, item := range p.Checklist {
		if _, old := replaced[item.Text]; old {
			return true
		}
	}
	return false
}

// replaceText swaps the overtaken lines and leaves every other line and tick.
func (p *Permit) replaceText() {
	replaced := replacedText[p.Kind]
	if text, old := replaced[p.Authority]; old {
		p.Authority = text
	}
	for i, item := range p.Checklist {
		if text, old := replaced[item.Text]; old {
			p.Checklist[i] = ChecklistItem{Text: text}
		}
	}
}
