package server

import (
	"context"
	"testing"

	athenav1 "athena-erp/gen/athena/v1"

	"connectrpc.com/connect/v2"
)

func TestAggregateRecordsCountsAndSumsByBucket(t *testing.T) {
	ctx := context.Background()
	recordTypes, records := newServices(t)
	if err := saveType(t, recordTypes, &athenav1.RecordType{Key: "bill", Label: "Bill", Kind: "master", Fields: []*athenav1.RecordTypeField{
		{Key: "name", Label: "Name", Type: "Text"},
		{Key: "issued", Label: "Issued", Type: "Date"},
		{Key: "total", Label: "Total", Type: "Money", Currency: "USD", Scale: intp(2)},
		{Key: "weight", Label: "Weight", Type: "Number"},
	}}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ name, issued, total, weight string }{
		{"a", "2026-10-03", "10.50", "1.5"},
		{"b", "2026-10-20", "4.25", "2.5"},
		{"c", "2026-12-01", "100.00", "3"},
	} {
		if _, err := records.CreateRecord(ctx, &athenav1.CreateRecordRequest{RecordTypeKey: "bill", Values: map[string]*athenav1.FieldValue{
			"name": text(row.name), "issued": text(row.issued), "total": text(row.total), "weight": text(row.weight),
		}}); err != nil {
			t.Fatal(err)
		}
	}
	points := func(req *athenav1.AggregateRecordsRequest) map[string]string {
		req.RecordTypeKey = "bill"
		res, err := records.AggregateRecords(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, point := range res.GetPoints() {
			out[point.GetBucket()] = point.GetValue()
		}
		return out
	}
	counts := points(&athenav1.AggregateRecordsRequest{GroupField: "issued"})
	if len(counts) != 2 || counts["2026-10-01"] != "2" || counts["2026-12-01"] != "1" {
		t.Fatalf("monthly counts: %v", counts)
	}
	money := points(&athenav1.AggregateRecordsRequest{GroupField: "issued", MeasureField: "total"})
	if money["2026-10-01"] != "14.75" || money["2026-12-01"] != "100" && money["2026-12-01"] != "100.00" {
		t.Fatalf("money sums: %v", money)
	}
	weights := points(&athenav1.AggregateRecordsRequest{GroupField: "issued", MeasureField: "weight"})
	if weights["2026-10-01"] != "4" {
		t.Fatalf("number sums: %v", weights)
	}
	daily := points(&athenav1.AggregateRecordsRequest{GroupField: "issued", Bucket: "day", From: "2026-10-10", To: "2026-10-31"})
	if len(daily) != 1 || daily["2026-10-20"] != "1" {
		t.Fatalf("bounded days: %v", daily)
	}
	byCreated := points(&athenav1.AggregateRecordsRequest{})
	total := 0
	for _, value := range byCreated {
		total += len(value)
	}
	if len(byCreated) != 1 || total == 0 {
		t.Fatalf("created buckets: %v", byCreated)
	}
	for name, bad := range map[string]*athenav1.AggregateRecordsRequest{
		"group by a text field": {RecordTypeKey: "bill", GroupField: "name"},
		"sum a text field":      {RecordTypeKey: "bill", MeasureField: "name"},
		"unknown bucket":        {RecordTypeKey: "bill", Bucket: "year"},
		"bad date":              {RecordTypeKey: "bill", From: "soon"},
	} {
		if _, err := records.AggregateRecords(ctx, bad); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s: err = %v, want InvalidArgument", name, err)
		}
	}
}
