// Package events stores and applies HomeGallery user-action events.
//
// IDs are always treated as data keys. The Node implementation accidentally
// collides with Object.prototype names; Go accepts those valid string IDs.
// Structurally invalid records remain readable but Apply ignores them instead
// of reproducing Node property-access crashes.
package events
