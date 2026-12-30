package defs

import "time"

// APIPublishRefusalCode is the reason why a publisher was refused.
type APIPublishRefusalCode string

// refusal codes.
const (
	APIPublishRefusalCodeNotConfigured        APIPublishRefusalCode = "notConfigured"
	APIPublishRefusalCodeAlreadyPublishing    APIPublishRefusalCode = "alreadyPublishing"
	APIPublishRefusalCodeAuthenticationFailed APIPublishRefusalCode = "authenticationFailed"
	APIPublishRefusalCodeRejected             APIPublishRefusalCode = "rejected"
)

// APIPublishRefusal is the last refused publisher of a path.
type APIPublishRefusal struct {
	Path  string                `json:"path"`
	Time  time.Time             `json:"time"`
	Code  APIPublishRefusalCode `json:"code"`
	Error string                `json:"error"`
}
