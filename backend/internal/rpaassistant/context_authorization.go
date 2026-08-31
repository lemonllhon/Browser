package rpaassistant

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
	"sync"
	"time"
)

const screenshotAuthorizationTTL = 10 * time.Minute
const screenshotImageMax = 32

type screenshotImageEntry struct {
	image     ScreenshotImage
	expiresAt time.Time
}

type ScreenshotAuthorizations struct {
	mu        sync.Mutex
	now       func() time.Time
	newID     func() (string, error)
	shutdown  bool
	available map[string]ScreenshotAuthorization
	images    map[string]screenshotImageEntry
}

func NewScreenshotAuthorizations() *ScreenshotAuthorizations {
	return &ScreenshotAuthorizations{
		now: time.Now,
		newID: func() (string, error) {
			value := make([]byte, 24)
			if _, err := rand.Read(value); err != nil {
				return "", err
			}
			return "screenshot-" + hex.EncodeToString(value), nil
		},
		available: map[string]ScreenshotAuthorization{}, images: map[string]screenshotImageEntry{},
	}
}

func (s *ScreenshotAuthorizations) RegisterSnapshot(input ScreenshotImage) (ScreenshotAuthorization, error) {
	input.SnapshotID = strings.TrimSpace(input.SnapshotID)
	input.ProfileID = strings.TrimSpace(input.ProfileID)
	input.TargetID = strings.TrimSpace(input.TargetID)
	input.ImageSHA256 = strings.ToLower(strings.TrimSpace(input.ImageSHA256))
	input.MIME = strings.ToLower(strings.TrimSpace(input.MIME))
	metadata := ScreenshotAuthorization{
		SnapshotID: input.SnapshotID, ImageSHA256: input.ImageSHA256, MIME: input.MIME,
		Width: input.Width, Height: input.Height, SizeBytes: len(input.ImageBytes), ImageBytes: input.ImageBytes,
	}
	if input.SnapshotID == "" || input.ProfileID == "" || input.TargetID == "" {
		return ScreenshotAuthorization{}, NewError(CodeScreenshotUnauthorized, "Screenshot snapshot scope is invalid", false, nil)
	}
	if err := validateScreenshotImage(metadata); err != nil {
		return ScreenshotAuthorization{}, err
	}
	digest := sha256.Sum256(input.ImageBytes)
	if hex.EncodeToString(digest[:]) != input.ImageSHA256 {
		return ScreenshotAuthorization{}, NewError(CodeScreenshotUnauthorized, "Screenshot SHA-256 does not match backend image bytes", false, nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shutdown {
		return ScreenshotAuthorization{}, NewError(CodeScreenshotUnauthorized, "Screenshot authorization is unavailable", false, nil)
	}
	s.expireLocked()
	if current, ok := s.images[input.SnapshotID]; ok {
		zeroBytes(current.image.ImageBytes)
	}
	stored := input
	stored.ImageBytes = append([]byte(nil), input.ImageBytes...)
	s.images[input.SnapshotID] = screenshotImageEntry{image: stored, expiresAt: s.now().UTC().Add(screenshotAuthorizationTTL)}
	s.enforceImageLimitLocked(input.SnapshotID)
	metadata.ImageBytes = nil
	return metadata, nil
}

func (s *ScreenshotAuthorizations) Issue(requestID, snapshotID string) (ScreenshotAuthorization, error) {
	requestID = strings.TrimSpace(requestID)
	snapshotID = strings.TrimSpace(snapshotID)
	if requestID == "" || len(requestID) > 128 || snapshotID == "" || len(snapshotID) > 256 {
		return ScreenshotAuthorization{}, NewError(CodeScreenshotUnauthorized, "Screenshot request and snapshot IDs are required", false, nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shutdown {
		return ScreenshotAuthorization{}, NewError(CodeScreenshotUnauthorized, "Screenshot authorization is unavailable", false, nil)
	}
	s.expireLocked()
	image, ok := s.images[snapshotID]
	if !ok {
		return ScreenshotAuthorization{}, NewError(CodeScreenshotUnauthorized, "Snapshot-bound screenshot is unavailable", false, nil)
	}
	for id, current := range s.available {
		if current.RequestID == requestID {
			s.deleteAuthorizationLocked(id)
		}
	}
	id, err := s.newID()
	if err != nil {
		return ScreenshotAuthorization{}, NewError(CodeScreenshotUnauthorized, "Screenshot authorization could not be created", true, err)
	}
	if _, exists := s.available[id]; strings.TrimSpace(id) == "" || exists {
		return ScreenshotAuthorization{}, NewError(CodeScreenshotUnauthorized, "Screenshot authorization ID is invalid or duplicated", false, nil)
	}
	authorization := ScreenshotAuthorization{
		AuthorizationID: id, RequestID: requestID, SnapshotID: snapshotID,
		ImageSHA256: image.image.ImageSHA256, MIME: image.image.MIME, Width: image.image.Width,
		Height: image.image.Height, SizeBytes: len(image.image.ImageBytes),
		ExpiresAt: s.now().UTC().Add(screenshotAuthorizationTTL), ImageBytes: append([]byte(nil), image.image.ImageBytes...),
	}
	s.available[id] = authorization
	result := authorization
	result.ImageBytes = nil
	return result, nil
}

func (s *ScreenshotAuthorizations) Consume(authorizationID, requestID, snapshotID string) (ScreenshotAuthorization, error) {
	if s == nil || strings.TrimSpace(authorizationID) == "" {
		return ScreenshotAuthorization{}, NewError(CodeScreenshotUnauthorized, "Screenshot authorization is required", false, nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireLocked()
	authorization, ok := s.available[strings.TrimSpace(authorizationID)]
	if !ok {
		return ScreenshotAuthorization{}, NewError(CodeScreenshotConsumed, "Screenshot authorization is missing, expired, revoked, or already used", false, nil)
	}
	delete(s.available, authorization.AuthorizationID)
	if authorization.RequestID != strings.TrimSpace(requestID) || authorization.SnapshotID != strings.TrimSpace(snapshotID) {
		zeroBytes(authorization.ImageBytes)
		return ScreenshotAuthorization{}, NewError(CodeScreenshotUnauthorized, "Screenshot authorization scope does not match this request", false, nil)
	}
	return authorization, nil
}

func (s *ScreenshotAuthorizations) Revoke(authorizationID string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, exists := s.available[strings.TrimSpace(authorizationID)]
	s.deleteAuthorizationLocked(strings.TrimSpace(authorizationID))
	return exists
}

func (s *ScreenshotAuthorizations) RevokeRequest(requestID string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, authorization := range s.available {
		if authorization.RequestID == strings.TrimSpace(requestID) {
			s.deleteAuthorizationLocked(id)
		}
	}
}

func (s *ScreenshotAuthorizations) RevokeSnapshot(snapshotID string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshotID = strings.TrimSpace(snapshotID)
	if image, ok := s.images[snapshotID]; ok {
		zeroBytes(image.image.ImageBytes)
		delete(s.images, snapshotID)
	}
	for id, authorization := range s.available {
		if authorization.SnapshotID == snapshotID {
			s.deleteAuthorizationLocked(id)
		}
	}
}

func (s *ScreenshotAuthorizations) RevokeTarget(profileID, targetID string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	profileID = strings.TrimSpace(profileID)
	targetID = strings.TrimSpace(targetID)
	for snapshotID, entry := range s.images {
		if entry.image.ProfileID == profileID && (targetID == "" || entry.image.TargetID == targetID) {
			zeroBytes(entry.image.ImageBytes)
			delete(s.images, snapshotID)
			for id, authorization := range s.available {
				if authorization.SnapshotID == snapshotID {
					s.deleteAuthorizationLocked(id)
				}
			}
		}
	}
}

func (s *ScreenshotAuthorizations) RevokeAll() {
	if s == nil {
		return
	}
	s.mu.Lock()
	for id := range s.available {
		s.deleteAuthorizationLocked(id)
	}
	for id, image := range s.images {
		zeroBytes(image.image.ImageBytes)
		delete(s.images, id)
	}
	s.mu.Unlock()
}

func (s *ScreenshotAuthorizations) Shutdown() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.shutdown = true
	for id := range s.available {
		s.deleteAuthorizationLocked(id)
	}
	for id, image := range s.images {
		zeroBytes(image.image.ImageBytes)
		delete(s.images, id)
	}
	s.mu.Unlock()
}

func (s *ScreenshotAuthorizations) expireLocked() {
	now := s.now()
	for id, authorization := range s.available {
		if !authorization.ExpiresAt.After(now) {
			s.deleteAuthorizationLocked(id)
		}
	}
	for id, image := range s.images {
		if !image.expiresAt.After(now) {
			zeroBytes(image.image.ImageBytes)
			delete(s.images, id)
		}
	}
}

func validateScreenshotImage(input ScreenshotAuthorization) error {
	input.SnapshotID = strings.TrimSpace(input.SnapshotID)
	input.ImageSHA256 = strings.ToLower(strings.TrimSpace(input.ImageSHA256))
	input.MIME = strings.ToLower(strings.TrimSpace(input.MIME))
	if input.SnapshotID == "" || len(input.SnapshotID) > 256 {
		return NewError(CodeScreenshotUnauthorized, "Screenshot snapshot ID is required", false, nil)
	}
	if len(input.ImageSHA256) != 64 {
		return NewError(CodeScreenshotUnauthorized, "Screenshot SHA-256 is invalid", false, nil)
	}
	if _, err := hex.DecodeString(input.ImageSHA256); err != nil {
		return NewError(CodeScreenshotUnauthorized, "Screenshot SHA-256 is invalid", false, err)
	}
	if input.MIME != "image/png" && input.MIME != "image/jpeg" {
		return NewError(CodeScreenshotUnauthorized, "Screenshot MIME type is not allowed", false, nil)
	}
	if input.Width <= 0 || input.Height <= 0 || input.Width > 2048 || input.Height > 2048 || input.SizeBytes <= 0 || input.SizeBytes > 2*1024*1024 || input.SizeBytes != len(input.ImageBytes) {
		return NewError(CodeScreenshotUnauthorized, "Screenshot dimensions or size exceed the request limit", false, nil)
	}
	return nil
}

func (s *ScreenshotAuthorizations) deleteAuthorizationLocked(id string) {
	if authorization, ok := s.available[id]; ok {
		zeroBytes(authorization.ImageBytes)
		delete(s.available, id)
	}
}

func (s *ScreenshotAuthorizations) enforceImageLimitLocked(keepID string) {
	if len(s.images) <= screenshotImageMax {
		return
	}
	ids := make([]string, 0, len(s.images))
	for id := range s.images {
		if id != keepID {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		left, right := s.images[ids[i]], s.images[ids[j]]
		if !left.expiresAt.Equal(right.expiresAt) {
			return left.expiresAt.Before(right.expiresAt)
		}
		return ids[i] < ids[j]
	})
	for len(s.images) > screenshotImageMax && len(ids) > 0 {
		id := ids[0]
		ids = ids[1:]
		image := s.images[id]
		zeroBytes(image.image.ImageBytes)
		delete(s.images, id)
	}
}

func zeroBytes(value []byte) {
	for index := range value {
		value[index] = 0
	}
}
