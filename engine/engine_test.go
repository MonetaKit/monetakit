package engine

import (
	"errors"
	"testing"

	"github.com/monetakit/monetakit/adapterkit"
	"github.com/monetakit/monetakit/planfile"
	"github.com/monetakit/monetakit/rating"
)

type fakeGW struct {
	token  string
	money  adapterkit.Money
	opts   adapterkit.ChargeOpts
	calls  int
	result adapterkit.ChargeResult
	err    error
}

func (f *fakeGW) Charge(token string, m adapterkit.Money, o adapterkit.ChargeOpts) (adapterkit.ChargeResult, error) {
	f.token, f.money, f.opts, f.calls = token, m, o, f.calls+1
	if f.err != nil {
		return adapterkit.ChargeResult{}, f.err
	}
	return f.result, nil
}

func seatsLine() Line {
	return Line{Key: "product:pro:price:seats", Price: planfile.PriceVersion{Amount: 800}, Quantity: 10}
}

// metered overage price: 5 free, then 800/unit (the shape overageTiers builds)
func meteredLine(usage ...int64) Line {
	pts := make([]rating.UsagePoint, len(usage))
	for i, q := range usage {
		pts[i] = rating.UsagePoint{Quantity: q, At: int64(i)}
	}
	return Line{
		Key:     "product:pro:price:apiCalls",
		Metered: true,
		Formula: "sum",
		Usage:   pts,
		Price: planfile.PriceVersion{TiersMode: "graduated", Tiers: []planfile.PriceTier{
			{UpTo: 5, AmountDecimal: "0"}, {UpTo: "inf", AmountDecimal: "800"},
		}},
	}
}

func TestProcessPeriod_licensedAndMetered(t *testing.T) {
	gw := &fakeGW{result: adapterkit.ChargeResult{Status: "succeeded", ProviderRef: "pi_1"}}
	res, err := ProcessPeriod(gw, Period{
		Subscription: "sub_1", PeriodStart: 1700000000, Customer: "cus_1:pm_1", Currency: "usd",
		Lines: []Line{seatsLine(), meteredLine(3, 4)}, // 10*800 = 8000 ; 7 usage -> 2*800 = 1600
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Amount != 9600 { // 8000 + 1600
		t.Errorf("total = %d, want 9600", res.Amount)
	}
	if res.Charge.Status != "succeeded" || res.Charge.ProviderRef != "pi_1" {
		t.Errorf("charge result: %+v", res.Charge)
	}
	// the gateway got the right money + a period-scoped idempotency key
	if gw.money.Amount != 9600 || gw.money.Currency != "usd" || gw.token != "cus_1:pm_1" {
		t.Errorf("charge args: token=%q money=%+v", gw.token, gw.money)
	}
	if gw.opts.IdempotencyKey != "sub_1:1700000000:0" {
		t.Errorf("idempotency key = %q, want sub_1:1700000000:0", gw.opts.IdempotencyKey)
	}
	if len(res.Lines) != 2 || res.Lines[0].Amount != 8000 || res.Lines[1].Amount != 1600 {
		t.Errorf("line breakdown: %+v", res.Lines)
	}
}

func TestProcessPeriod_zeroSkipsCharge(t *testing.T) {
	gw := &fakeGW{}
	// usage 4, all within the included 5 -> 0 -> no charge attempted
	res, err := ProcessPeriod(gw, Period{
		Subscription: "sub_2", PeriodStart: 1, Customer: "cus_2", Currency: "usd",
		Lines: []Line{meteredLine(4)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Skipped || res.Amount != 0 {
		t.Errorf("expected skipped/zero, got %+v", res)
	}
	if gw.calls != 0 {
		t.Errorf("zero total should not call the gateway, got %d calls", gw.calls)
	}
}

func TestProcessPeriod_declineReportedNotError(t *testing.T) {
	gw := &fakeGW{result: adapterkit.ChargeResult{Status: "failed", ProviderRef: "pi_dead"}}
	res, err := ProcessPeriod(gw, Period{
		Subscription: "sub_3", PeriodStart: 1, Customer: "cus_3", Currency: "usd",
		Lines: []Line{seatsLine()},
	})
	if err != nil {
		t.Fatalf("a decline should not be a processor error: %v", err)
	}
	if res.Charge.Status != "failed" {
		t.Errorf("charge should be failed, got %+v", res.Charge)
	}
}

func TestProcessPeriod_gatewayError(t *testing.T) {
	gw := &fakeGW{err: errors.New("network down")}
	if _, err := ProcessPeriod(gw, Period{
		Subscription: "sub_4", PeriodStart: 1, Customer: "cus_4", Currency: "usd",
		Lines: []Line{seatsLine()},
	}); err == nil {
		t.Error("a transport error should propagate")
	}
}

func TestProcessPeriod_ratingError(t *testing.T) {
	gw := &fakeGW{}
	bad := Line{Key: "x", Price: planfile.PriceVersion{Tiers: []planfile.PriceTier{{UpTo: 1}}, TiersMode: "bogus"}, Quantity: 1}
	if _, err := ProcessPeriod(gw, Period{Currency: "usd", Lines: []Line{bad}}); err == nil {
		t.Error("a rating error should propagate")
	}
}
