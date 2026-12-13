package main

import (
	"strings"
	"unicode/utf8"
)

type ticketInput struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

func (input *ticketInput) normalizeAndValidate() bool {
	input.Subject = strings.TrimSpace(input.Subject)
	input.Body = strings.TrimSpace(input.Body)
	subjectLength := utf8.RuneCountInString(input.Subject)
	bodyLength := utf8.RuneCountInString(input.Body)
	return subjectLength >= 3 && subjectLength <= 120 && bodyLength >= 5 && bodyLength <= 4000
}
