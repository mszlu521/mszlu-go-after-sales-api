package main

import (
	"strings"
	"testing"
)

func TestTicketInputNormalizeAndValidate(t *testing.T) {
	tests := []struct {
		name      string
		subject   string
		body      string
		wantValid bool
	}{
		{name: "trim surrounding spaces", subject: "  问题单  ", body: "  页面下载报错  ", wantValid: true},
		{name: "subject has fewer than three characters", subject: "好 ", body: "页面下载报错", wantValid: false},
		{name: "body has fewer than five characters", subject: "问题单", body: "错了", wantValid: false},
		{name: "subject at upper limit", subject: strings.Repeat("题", 120), body: "页面下载报错", wantValid: true},
		{name: "subject over upper limit", subject: strings.Repeat("题", 121), body: "页面下载报错", wantValid: false},
		{name: "body at upper limit", subject: "问题单", body: strings.Repeat("错", 4000), wantValid: true},
		{name: "body over upper limit", subject: "问题单", body: strings.Repeat("错", 4001), wantValid: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := ticketInput{Subject: tt.subject, Body: tt.body}
			if got := input.normalizeAndValidate(); got != tt.wantValid {
				t.Fatalf("normalizeAndValidate() = %v, want %v", got, tt.wantValid)
			}
			if tt.name == "trim surrounding spaces" && (input.Subject != "问题单" || input.Body != "页面下载报错") {
				t.Fatalf("normalized input = %#v", input)
			}
		})
	}
}
