// Package protocol holds Go types for the Paseo daemon WebSocket protocol,
// generated from the Zod schemas in @getpaseo/protocol. schema/protocol.json is
// the exported snapshot; regenerate both with `mise run schema` followed by
// `mise run generate` after changing the Paseo version or the exporter.
package protocol

//go:generate go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.6.0 -config oapi-codegen.yaml schema/protocol.json
//go:generate go run genversion.go
