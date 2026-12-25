// Package telemetry is what the platform knows about device readings: which
// values of a report are kept and in what form, the latest values, threshold
// alarms and reading it all back. The telemetry capability feeds it from
// device sessions; operator commands, and later the admin API, read and manage
// it. It imports neither a capability nor the gateway.
//
//	values.go  the thing model: which values are kept, and in what form
//	report.go  a report turned into samples and candidates for the latest
//	latest.go  DeviceShadow.reported and when its values were measured
//	alarm.go   the rules and their evaluation
//	manage.go  latest values and history, rules and alarms
//
// The functions run with the tenant of ctx.
package telemetry
