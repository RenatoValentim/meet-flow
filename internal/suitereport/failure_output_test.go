package suitereport_test

import (
	"strings"
	"testing"

	"github.com/RenatoValentim/meet-flow/internal/suitereport"
)

func TestFailureOutputShowsWhatAFailedTestPrinted(t *testing.T) {
	report := strings.Join([]string{
		`{"Action":"output","Package":"a","Test":"TestBroken","Output":"    a_test.go:9: want 1\n"}`,
		`{"Action":"fail","Package":"a","Test":"TestBroken"}`,
	}, "\n")

	got, err := suitereport.FailureOutput(strings.NewReader(report))
	if err != nil {
		t.Fatalf("read failures: %v", err)
	}

	if !strings.Contains(got, "TestBroken") || !strings.Contains(got, "a_test.go:9: want 1") {
		t.Fatalf("failure output = %q", got)
	}
}

func TestFailureOutputOmitsTestsThatPassed(t *testing.T) {
	report := strings.Join([]string{
		`{"Action":"output","Package":"a","Test":"TestFine","Output":"noise\n"}`,
		`{"Action":"pass","Package":"a","Test":"TestFine"}`,
	}, "\n")

	got, err := suitereport.FailureOutput(strings.NewReader(report))
	if err != nil {
		t.Fatalf("read failures: %v", err)
	}

	if got != "" {
		t.Fatalf("failure output = %q, want none", got)
	}
}

func TestFailureOutputShowsAPackageThatFailedToBuild(t *testing.T) {
	report := strings.Join([]string{
		`{"Action":"output","Package":"a","Output":"a.go:3:1: syntax error\n"}`,
		`{"Action":"fail","Package":"a"}`,
	}, "\n")

	got, err := suitereport.FailureOutput(strings.NewReader(report))
	if err != nil {
		t.Fatalf("read failures: %v", err)
	}

	if !strings.Contains(got, "a.go:3:1: syntax error") {
		t.Fatalf("failure output = %q", got)
	}
}

func TestFailureOutputRejectsAMalformedReport(t *testing.T) {
	if _, err := suitereport.FailureOutput(strings.NewReader("not json")); err == nil {
		t.Fatal("want an error")
	}
}
