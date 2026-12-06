// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

// SniffContentType exposes sniffContentType to files_test.go.
func SniffContentType(data []byte) string { return sniffContentType(data) }

// CleanFilename exposes cleanFilename to files_test.go.
func CleanFilename(name string) string { return cleanFilename(name) }

// AttachmentDisposition exposes attachmentDisposition to files_test.go.
func AttachmentDisposition(stored, contentType string) string {
	return attachmentDisposition(stored, contentType)
}

// ReadStoredObject exposes readStoredObject to files_test.go.
var ReadStoredObject = readStoredObject

// VerifiedChunkSize exposes verifiedChunkSize to files_test.go.
const VerifiedChunkSize = verifiedChunkSize
